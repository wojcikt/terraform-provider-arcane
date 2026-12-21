package git_repository

import (
	"fmt"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

func prepareRequest(config, plan, state gitRepositoryModel, creating bool, body *client.GitRepository) (bool, error) {
	if !config.CredentialID.IsNull() && !config.CredentialID.IsUnknown() && config.CredentialID.ValueString() == "" {
		return false, fmt.Errorf("credential_id must be a saved credential ID or omitted")
	}
	changed := false
	setString := func(field **string, value string) {
		shared.SetString(field, value)
		changed = true
	}
	setAuthType := func(value string) {
		shared.SetString(&body.AuthType, value)
		changed = true
	}
	linked := !plan.CredentialID.IsNull() && !plan.CredentialID.IsUnknown() && plan.CredentialID.ValueString() != ""
	previousLinked := !state.CredentialID.IsNull() && state.CredentialID.ValueString() != ""
	authType := "none"
	if !config.AuthType.IsNull() && !config.AuthType.IsUnknown() {
		authType = config.AuthType.ValueString()
	}
	if linked {
		if !config.Token.IsNull() || !config.SSHKey.IsNull() || config.Username.ValueString() != "" {
			return false, fmt.Errorf("a saved credential cannot be combined with inline authentication")
		}
		if creating || !plan.CredentialID.Equal(state.CredentialID) {
			body.CredentialId.Set(plan.CredentialID.ValueString())
			changed = true
		}
		if !config.AuthType.IsNull() && !config.AuthType.IsUnknown() {
			setAuthType(config.AuthType.ValueString())
		}
		return changed, nil
	}
	if authType != "none" && authType != "http" && authType != "ssh" {
		return false, fmt.Errorf("auth_type must be none, http, or ssh")
	}
	if previousLinked {
		body.CredentialId.SetNull()
		changed = true
	}
	authChanged := creating || previousLinked || authType != state.AuthType.ValueString()
	if authChanged {
		setAuthType(authType)
	}
	if authType != "http" && (!config.Token.IsNull() || config.Username.ValueString() != "") {
		return false, fmt.Errorf("token and username require HTTP authentication")
	}
	if authType != "ssh" && !config.SSHKey.IsNull() {
		return false, fmt.Errorf("ssh_key requires SSH authentication")
	}
	if authType == "http" && (creating || authChanged || !plan.SecretVersion.Equal(state.SecretVersion) || !plan.URL.Equal(state.URL)) {
		if config.Token.IsNull() || config.Token.IsUnknown() || config.Token.ValueString() == "" {
			return false, fmt.Errorf("a nonempty token is required when creating, rotating, or changing the URL of an inline HTTP credential")
		}
		setString(&body.Token, config.Token.ValueString())
	}
	if authType == "ssh" && (creating || authChanged || !plan.SecretVersion.Equal(state.SecretVersion) || !plan.URL.Equal(state.URL)) {
		if config.SSHKey.IsNull() || config.SSHKey.IsUnknown() || config.SSHKey.ValueString() == "" {
			return false, fmt.Errorf("a nonempty ssh_key is required when creating, rotating, or changing the URL of an inline SSH credential")
		}
		setString(&body.SshKey, config.SSHKey.ValueString())
	}
	if !creating && !previousLinked && authChanged {
		if state.AuthType.ValueString() == "http" && authType != "http" {
			setString(&body.Token, "")
		}
		if state.AuthType.ValueString() == "ssh" && authType != "ssh" {
			setString(&body.SshKey, "")
		}
	}
	if authType == "http" && (creating || authChanged || !plan.Username.Equal(state.Username)) {
		setString(&body.Username, plan.Username.ValueString())
	} else if !creating && !previousLinked && state.Username.ValueString() != "" && authType != "http" {
		setString(&body.Username, "")
	}
	return changed, nil
}
