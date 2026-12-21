package acctest

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

func ProviderFactories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"arcane": providerserver.NewProtocol6WithError(provider.New("test")()),
	}
}

type Settings struct {
	Name              string
	URL               string
	Host              string
	AuthType          string
	CanLinkCredential bool
	api               *client.ClientWithResponses
	endpoint          string
	apiKey            string
}

func Transports() []string {
	return []string{"http", "ssh"}
}

func Setup(t *testing.T, transport string, keys gitSSHKeys) Settings {
	t.Helper()
	if os.Getenv("TF_ACC") != "1" {
		t.Skip("set TF_ACC=1 to run against Arcane")
	}
	for _, key := range []string{"ARCANE_ENDPOINT", "ARCANE_API_KEY"} {
		if os.Getenv(key) == "" {
			t.Fatalf("%s is required for Git acceptance tests", key)
		}
	}
	localURLs := map[string]string{
		"http": "http://git:3000/arcane-test/terraform-acceptance.git",
		"ssh":  "ssh://git@git:22/arcane-test/terraform-acceptance.git",
	}
	repositoryURL := localURLs[transport]
	parsed, err := url.Parse(repositoryURL)
	if err != nil || parsed.Host == "" {
		t.Fatalf("invalid Git transport %q", transport)
	}
	authType := "http"
	username, secret, savedSecret, passphrase := localGitUsername, localGitPassword, localGitPassword, ""
	if parsed.Scheme == "ssh" {
		authType = "ssh"
		username = ""
		secret, savedSecret, passphrase = keys.privateKey, keys.encryptedKey, localSSHPassphrase
	}
	t.Setenv("TF_VAR_git_url", repositoryURL)
	t.Setenv("TF_VAR_git_host", parsed.Host)
	t.Setenv("TF_VAR_git_username", username)
	t.Setenv("TF_VAR_git_auth_type", authType)
	t.Setenv("TF_VAR_git_secret", secret)
	t.Setenv("TF_VAR_git_saved_secret", savedSecret)
	t.Setenv("TF_VAR_git_passphrase", passphrase)

	endpoint, apiKey := os.Getenv("ARCANE_ENDPOINT"), os.Getenv("ARCANE_API_KEY")
	api, err := client.New(endpoint, apiKey, "acceptance")
	if err != nil {
		t.Fatal(err)
	}
	return Settings{
		Name: "tf-acc-" + strings.ToLower(rand.Text())[:12],
		URL:  repositoryURL, Host: parsed.Host, AuthType: authType,
		CanLinkCredential: parsed.Scheme != "http",
		api:               api, endpoint: strings.TrimRight(endpoint, "/"), apiKey: apiKey,
	}
}

func (s Settings) CheckConnection(address string) func(*terraform.State) error {
	return func(state *terraform.State) error {
		rs := state.RootModule().Resources[address]
		if rs == nil || rs.Primary == nil || rs.Primary.ID == "" {
			return fmt.Errorf("repository %s has no ID", address)
		}
		endpoint := s.endpoint + "/gitops/repositories/" + url.PathEscape(rs.Primary.ID) + "?action=test"
		req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, endpoint, nil)
		if err != nil {
			return err
		}
		req.Header.Set("X-Api-Key", s.apiKey)
		response, err := (&http.Client{Timeout: 45 * time.Second}).Do(req)
		if err != nil {
			return fmt.Errorf("test repository connection: %w", err)
		}
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != http.StatusOK {
			return fmt.Errorf("test repository connection returned HTTP %d", response.StatusCode)
		}
		var result struct {
			Success bool `json:"success"`
		}
		if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result); err != nil {
			return fmt.Errorf("decode repository connection test: %w", err)
		}
		if !result.Success {
			return fmt.Errorf("repository connection test failed")
		}
		return nil
	}
}

func (s Settings) CheckDestroy(state *terraform.State) error {
	ctx := context.Background()
	for _, rs := range state.RootModule().Resources {
		if rs.Primary == nil {
			continue
		}
		switch rs.Type {
		case "arcane_gitops_sync":
			result, err := s.api.GetGitOpsSyncWithResponse(ctx, rs.Primary.Attributes["environment_id"], rs.Primary.ID)
			if err != nil {
				return err
			}
			if result.StatusCode() != http.StatusNotFound {
				return fmt.Errorf("GitOps sync %s still exists or returned HTTP %d", rs.Primary.ID, result.StatusCode())
			}
		case "arcane_backup_s3_destination":
			result, err := s.api.GetS3DestinationWithResponse(ctx, rs.Primary.ID)
			if err != nil {
				return err
			}
			if result.StatusCode() != http.StatusNotFound {
				return fmt.Errorf("S3 destination %s still exists or returned HTTP %d", rs.Primary.ID, result.StatusCode())
			}
		case "arcane_git_repository":
			result, err := s.api.GetGitRepositoryWithResponse(ctx, rs.Primary.ID)
			if err != nil {
				return err
			}
			if result.StatusCode() != http.StatusNotFound {
				return fmt.Errorf("repository %s still exists or returned HTTP %d", rs.Primary.ID, result.StatusCode())
			}
		case "arcane_git_credential":
			result, err := s.api.ListGitCredentialsWithResponse(ctx)
			if err = shared.CheckAPIResponse("list credentials", result, err); err != nil {
				return err
			}
			if result.JSON200 == nil || !result.JSON200.Success {
				return fmt.Errorf("arcane did not return a successful credential list")
			}
			for _, credential := range result.JSON200.Data.GetOrEmpty() {
				if credential.Id == rs.Primary.ID {
					return fmt.Errorf("credential %s still exists", rs.Primary.ID)
				}
			}
		}
	}
	return nil
}

const Variables = `
variable "git_url" {
  type = string
}
variable "git_host" {
  type = string
}
variable "git_username" {
  type = string
}
variable "git_auth_type" {
  type = string
}
variable "git_secret" {
  type      = string
  sensitive = true
  ephemeral = true
}
variable "git_saved_secret" {
  type      = string
  sensitive = true
  ephemeral = true
}
variable "git_passphrase" {
  type      = string
  sensitive = true
  ephemeral = true
}
provider "arcane" {}
`

func CredentialConfig(name string, version int) string {
	return Variables + fmt.Sprintf(`
resource "arcane_git_credential" "test" {
  name                  = %q
  host                  = var.git_host
  auth_type             = var.git_auth_type
  username_wo           = var.git_auth_type == "http" ? var.git_username : null
  token_wo              = var.git_auth_type == "http" ? var.git_saved_secret : null
  ssh_key_wo            = var.git_auth_type == "ssh" ? var.git_saved_secret : null
  ssh_key_passphrase_wo = var.git_auth_type == "ssh" && var.git_passphrase != "" ? var.git_passphrase : null
  secret_wo_version     = %d
}
`, name, version)
}
