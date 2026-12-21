package acctest

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/forgejo"
	"github.com/testcontainers/testcontainers-go/modules/garage"
	tcnetwork "github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
	"golang.org/x/crypto/ssh"
)

const (
	localGitUsername   = "arcane-test"
	localGitPassword   = "arcane-test-password"
	localSSHPassphrase = "arcane-test-passphrase"
)

type gitSSHKeys struct {
	privateKey    string
	encryptedKey  string
	authorizedKey []byte
}

func startStack(t *testing.T) gitSSHKeys {
	t.Helper()
	keys := generateGitSSHKeys(t)
	net := startArcane(t)
	startForgejo(t, net, keys.authorizedKey)
	startGarage(t, net)
	return keys
}

func startGarage(t *testing.T, net *testcontainers.DockerNetwork) {
	t.Helper()
	store, err := garage.Run(context.Background(), "dxflrs/garage:v2.4.1",
		testcontainers.WithReuseByName("arcane-acc-garage"),
		garage.WithBucket("arcane-backups"),
		garage.WithRegion("us-east-1"),
		tcnetwork.WithNetwork([]string{"garage"}, net),
		testcontainers.WithHostConfigModifier(func(c *container.HostConfig) {
			c.PortBindings = loopbackBindings("3900/tcp")
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TF_VAR_s3_access_key_id", store.AccessKey())
	t.Setenv("TF_VAR_s3_secret_access_key", store.SecretKey())
	t.Setenv("TF_VAR_s3_bucket", store.Bucket())
	t.Setenv("TF_VAR_s3_region", store.Region())
}

func generateGitSSHKeys(t *testing.T) gitSSHKeys {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	publicKey, err := ssh.NewPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := ssh.MarshalPrivateKey(private, "arcane acceptance")
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := ssh.MarshalPrivateKeyWithPassphrase(private, "arcane acceptance", []byte(localSSHPassphrase))
	if err != nil {
		t.Fatal(err)
	}
	return gitSSHKeys{
		privateKey:    string(pem.EncodeToMemory(plain)),
		encryptedKey:  string(pem.EncodeToMemory(encrypted)),
		authorizedKey: ssh.MarshalAuthorizedKey(publicKey),
	}
}

func startArcane(t *testing.T) *testcontainers.DockerNetwork {
	t.Helper()
	image := os.Getenv("ARCANE_IMAGE")
	if image == "" {
		t.Fatal("set ARCANE_IMAGE or run mise run test:acc")
	}
	ctx := context.Background()
	net, err := tcnetwork.New(ctx)
	if err != nil {
		t.Fatal(err)
	}

	socketVolume := "arcane-acc-socket"
	socketMount := testcontainers.VolumeMount(socketVolume, "/run/arcane-dind")

	_, err = testcontainers.Run(ctx, "docker:29.10.2-dind",
		testcontainers.WithReuseByName("arcane-acc-dind"),
		tcnetwork.WithNetwork(nil, net),
		testcontainers.WithEnv(map[string]string{"DOCKER_TLS_CERTDIR": ""}),
		testcontainers.WithCmd("dockerd", "--host=unix:///run/arcane-dind/docker.sock"),
		testcontainers.WithMounts(socketMount),
		testcontainers.WithHostConfigModifier(func(c *container.HostConfig) {
			c.Privileged = true
			c.PortBindings = loopbackBindings("2375/tcp", "2376/tcp")
		}),
		testcontainers.WithWaitStrategy(wait.ForExec([]string{"docker", "-H", "unix:///run/arcane-dind/docker.sock", "info"}).WithPollInterval(time.Second).WithStartupTimeout(3*time.Minute)),
	)
	if err != nil {
		t.Fatal(err)
	}

	const apiKey = "arc_test_local_git_0123456789abcdef0123456789abcdef"
	socketMount.ReadOnly = true
	arcane, err := testcontainers.Run(ctx, image,
		testcontainers.WithReuseByName("arcane-acc-arcane"),
		tcnetwork.WithNetwork(nil, net),
		testcontainers.WithMounts(socketMount),
		testcontainers.WithEnv(map[string]string{
			"ARCANE_APP_URL": "http://127.0.0.1:3552", "ARCANE_ENVIRONMENT": "development",
			"ARCANE_ADMIN_STATIC_API_KEY": apiKey, "DOCKER_HOST": "unix:///run/arcane-dind/docker.sock",
		}),
		testcontainers.WithExposedPorts("3552/tcp"),
		testcontainers.WithHostConfigModifier(func(c *container.HostConfig) {
			c.PortBindings = loopbackBindings("3552/tcp")
		}),
		testcontainers.WithWaitStrategy(wait.ForExec([]string{"./arcane", "health", "--timeout", "2s"}).WithPollInterval(time.Second).WithStartupTimeout(2*time.Minute)),
	)
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := arcane.PortEndpoint(ctx, "3552/tcp", "http")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ARCANE_ENDPOINT", endpoint+"/api")
	t.Setenv("ARCANE_API_KEY", apiKey)
	return net
}

func startForgejo(t *testing.T, net *testcontainers.DockerNetwork, authorizedKey []byte) {
	t.Helper()
	ctx := context.Background()
	git, err := forgejo.Run(ctx, "codeberg.org/forgejo/forgejo:17.0.4",
		testcontainers.WithReuseByName("arcane-acc-git"),
		forgejo.WithAdminCredentials(localGitUsername, localGitPassword, "arcane-test@example.invalid"),
		forgejo.WithConfig("server", "DOMAIN", "git"),
		forgejo.WithConfig("server", "ROOT_URL", "http://git:3000/"),
		forgejo.WithConfig("server", "SSH_DOMAIN", "git"),
		tcnetwork.WithNetwork([]string{"git"}, net),
		testcontainers.WithHostConfigModifier(func(c *container.HostConfig) {
			c.PortBindings = loopbackBindings("3000/tcp", "22/tcp")
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := git.ConnectionString(ctx)
	if err != nil {
		t.Fatal(err)
	}
	forgejoPost(t, endpoint, "/api/v1/user/keys", map[string]any{
		"title": "arcane-acceptance", "key": strings.TrimSpace(string(authorizedKey)),
	})
	forgejoPost(t, endpoint, "/api/v1/user/repos", map[string]any{
		"name": "terraform-acceptance", "private": true, "auto_init": true, "default_branch": "main",
	})
	forgejoPost(t, endpoint, "/api/v1/repos/"+localGitUsername+"/terraform-acceptance/contents/compose.yaml", map[string]any{
		"message": "Add acceptance compose file",
		"content": base64.StdEncoding.EncodeToString([]byte("services:\n  app:\n    image: nginx:alpine\n")),
	})
}

func forgejoPost(t *testing.T, endpoint, path string, body any) {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, endpoint+path, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.SetBasicAuth(localGitUsername, localGitPassword)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated {
		message, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if err != nil {
			t.Fatal(err)
		}
		t.Fatalf("Forgejo POST %s returned HTTP %d: %s", path, resp.StatusCode, message)
	}
}

func loopbackBindings(ports ...string) network.PortMap {
	bindings := make(network.PortMap, len(ports))
	for _, port := range ports {
		bindings[network.MustParsePort(port)] = []network.PortBinding{{HostIP: netip.MustParseAddr("127.0.0.1")}}
	}
	return bindings
}
