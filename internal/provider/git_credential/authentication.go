package git_credential

import (
	"fmt"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

func prepareRequest(config, plan, state gitCredentialModel, creating bool, body *client.GitCredentialInput) (bool, error) {
	if !creating && plan.SecretVersion.Equal(state.SecretVersion) {
		return false, nil
	}
	switch plan.AuthType.ValueString() {
	case "http":
		if config.Token.IsNull() || config.Token.IsUnknown() || config.Token.ValueString() == "" {
			return false, fmt.Errorf("a nonempty token is required when creating or rotating an HTTP credential")
		}
		if !config.SSHKey.IsNull() || !config.SSHKeyPassphrase.IsNull() {
			return false, fmt.Errorf("SSH inputs cannot be used with HTTP authentication")
		}
		shared.SetString(&body.Token, config.Token.ValueString())
		if !config.Username.IsNull() && !config.Username.IsUnknown() {
			shared.SetString(&body.Username, config.Username.ValueString())
		}
	case "ssh":
		if config.SSHKey.IsNull() || config.SSHKey.IsUnknown() || config.SSHKey.ValueString() == "" {
			return false, fmt.Errorf("a nonempty ssh_key is required when creating or rotating an SSH credential")
		}
		if !config.Token.IsNull() || !config.Username.IsNull() {
			return false, fmt.Errorf("HTTP inputs cannot be used with SSH authentication")
		}
		shared.SetString(&body.SshKey, config.SSHKey.ValueString())
		shared.SetString(&body.SshKeyPassphrase, config.SSHKeyPassphrase.ValueString())
	default:
		return false, fmt.Errorf("auth_type must be http or ssh")
	}
	return true, nil
}
