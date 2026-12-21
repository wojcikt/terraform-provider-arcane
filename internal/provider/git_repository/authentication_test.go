package git_repository

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
)

func TestRepositoryAuthentication(t *testing.T) {
	t.Parallel()

	inline := gitRepositoryModel{
		AuthType:        types.StringValue("http"),
		Username:        types.StringValue("git"),
		URL:             types.StringValue("https://git.example.com/repo"),
		SecretWoVersion: types.Int64Value(1),
	}
	config := inline
	config.TokenWo = types.StringValue("new-token")

	t.Run("defaults to public when authentication is omitted", func(t *testing.T) {
		t.Parallel()
		plan := gitRepositoryModel{AuthType: types.StringUnknown()}
		var body client.GitRepository
		changed, err := prepareRequest(gitRepositoryModel{}, plan, gitRepositoryModel{}, true, &body)
		if err != nil || !changed || body.AuthType == nil || *body.AuthType != "none" {
			t.Fatalf("got %#v, %t, %v, want public authentication", body, changed, err)
		}
	})

	t.Run("lets Arcane infer a saved credential's type", func(t *testing.T) {
		t.Parallel()
		config := gitRepositoryModel{CredentialID: types.StringValue("credential-id")}
		plan := config
		plan.AuthType = types.StringUnknown()
		var body client.GitRepository
		changed, err := prepareRequest(config, plan, gitRepositoryModel{}, true, &body)
		if err != nil || !changed || body.AuthType != nil || body.CredentialId.GetOrEmpty() != "credential-id" {
			t.Fatalf("got %#v, %t, %v, want an inferred authentication type", body, changed, err)
		}
	})

	t.Run("rejects an empty credential ID", func(t *testing.T) {
		t.Parallel()
		config := gitRepositoryModel{CredentialID: types.StringValue("")}
		if _, err := prepareRequest(config, config, gitRepositoryModel{}, true, &client.GitRepository{}); err == nil {
			t.Fatal("expected an invalid credential ID error")
		}
	})

	t.Run("metadata updates omit secrets and credential ID", func(t *testing.T) {
		t.Parallel()
		var body client.GitRepository
		changed, err := prepareRequest(config, inline, inline, false, &body)
		if err != nil || changed || body.Token != nil || body.CredentialId.IsSpecified() {
			t.Fatalf("got %#v, %t, %v, want no authentication fields", body, changed, err)
		}
	})

	t.Run("rotation sends the new token", func(t *testing.T) {
		t.Parallel()
		plan := inline
		plan.SecretWoVersion = types.Int64Value(2)
		var body client.GitRepository
		changed, err := prepareRequest(config, plan, inline, false, &body)
		if err != nil || !changed || body.Token == nil || *body.Token != "new-token" {
			t.Fatalf("got %#v, %t, %v, want a token rotation", body, changed, err)
		}
	})

	t.Run("URL changes require the inline secret", func(t *testing.T) {
		t.Parallel()
		plan := inline
		plan.URL = types.StringValue("https://git.example.com/other")
		if _, err := prepareRequest(inline, plan, inline, false, &client.GitRepository{}); err == nil {
			t.Fatal("expected a missing token error")
		}
	})

	t.Run("switching to public clears inline credentials", func(t *testing.T) {
		t.Parallel()
		plan := inline
		plan.AuthType = types.StringValue("none")
		plan.Username = types.StringValue("")
		var body client.GitRepository
		changed, err := prepareRequest(plan, plan, inline, false, &body)
		if err != nil || !changed || body.AuthType == nil || *body.AuthType != "none" || body.Token == nil || *body.Token != "" || body.Username == nil || *body.Username != "" {
			t.Fatalf("got %#v, %t, %v, want explicit credential clears", body, changed, err)
		}
	})

	t.Run("switching from a saved credential detaches it", func(t *testing.T) {
		t.Parallel()
		state := inline
		state.CredentialID = types.StringValue("credential-id")
		var body client.GitRepository
		changed, err := prepareRequest(config, inline, state, false, &body)
		if err != nil || !changed || !body.CredentialId.IsNull() || body.Token == nil || *body.Token != "new-token" {
			t.Fatalf("got %#v, %t, %v, want a detached inline credential", body, changed, err)
		}
	})
}
