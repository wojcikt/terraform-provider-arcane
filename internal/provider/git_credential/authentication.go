package git_credential

import (
	"fmt"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

func prepareRequest(config, plan, state gitCredentialModel, creating bool, body *client.GitCredentialInput) (bool, error) {
	if !creating && plan.SecretWoVersion.Equal(state.SecretWoVersion) {
		return false, nil
	}
	switch plan.AuthType.ValueString() {
	case "http":
		if config.TokenWo.IsNull() || config.TokenWo.IsUnknown() || config.TokenWo.ValueString() == "" {
			return false, fmt.Errorf("a nonempty token_wo is required when creating or rotating an HTTP credential")
		}
		if !config.SSHKeyWo.IsNull() || !config.SSHKeyPassphraseWo.IsNull() {
			return false, fmt.Errorf("SSH inputs cannot be used with HTTP authentication")
		}
		shared.SetString(&body.Token, config.TokenWo.ValueString())
		if !config.UsernameWo.IsNull() && !config.UsernameWo.IsUnknown() {
			shared.SetString(&body.Username, config.UsernameWo.ValueString())
		}
	case "ssh":
		if config.SSHKeyWo.IsNull() || config.SSHKeyWo.IsUnknown() || config.SSHKeyWo.ValueString() == "" {
			return false, fmt.Errorf("a nonempty ssh_key_wo is required when creating or rotating an SSH credential")
		}
		if !config.TokenWo.IsNull() || !config.UsernameWo.IsNull() {
			return false, fmt.Errorf("HTTP inputs cannot be used with SSH authentication")
		}
		shared.SetString(&body.SshKey, config.SSHKeyWo.ValueString())
		shared.SetString(&body.SshKeyPassphrase, config.SSHKeyPassphraseWo.ValueString())
	default:
		return false, fmt.Errorf("auth_type must be http or ssh")
	}
	return true, nil
}
