package git_credential

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
)

func TestPrepareRequest(t *testing.T) {
	t.Parallel()

	t.Run("HTTP requires a token", func(t *testing.T) {
		t.Parallel()
		plan := gitCredentialModel{AuthType: types.StringValue("http")}
		if _, err := prepareRequest(gitCredentialModel{}, plan, gitCredentialModel{}, true, &client.GitCredentialInput{}); err == nil {
			t.Fatal("expected a missing token error")
		}
	})

	t.Run("SSH rotation clears the old passphrase", func(t *testing.T) {
		t.Parallel()
		config := gitCredentialModel{SSHKeyWo: types.StringValue("new-key")}
		plan := gitCredentialModel{AuthType: types.StringValue("ssh"), SecretWoVersion: types.Int64Value(2)}
		state := gitCredentialModel{SecretWoVersion: types.Int64Value(1)}
		var body client.GitCredentialInput
		changed, err := prepareRequest(config, plan, state, false, &body)
		if err != nil || !changed || body.SshKey == nil || *body.SshKey != "new-key" || body.SshKeyPassphrase == nil || *body.SshKeyPassphrase != "" {
			t.Fatalf("got %#v, %t, %v", body, changed, err)
		}
	})

	t.Run("reject mixed authentication", func(t *testing.T) {
		t.Parallel()
		config := gitCredentialModel{TokenWo: types.StringValue("token"), SSHKeyWo: types.StringValue("key")}
		plan := gitCredentialModel{AuthType: types.StringValue("http")}
		if _, err := prepareRequest(config, plan, gitCredentialModel{}, true, &client.GitCredentialInput{}); err == nil {
			t.Fatal("expected an authentication conflict")
		}
	})
}
