package git_credential

import (
	"context"
	"fmt"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

func findByName(ctx context.Context, api *client.ClientWithResponses, name string) (client.GitCredential, error) {
	var match client.GitCredential
	result, err := api.ListGitCredentialsWithResponse(ctx)
	if err = shared.CheckAPIResponse("list Git credentials", result, err); err != nil {
		return match, err
	}
	if result.JSON200 == nil || !result.JSON200.Success {
		return match, fmt.Errorf("the Arcane API did not return a successful credential list")
	}
	for _, item := range result.JSON200.Data.GetOrEmpty() {
		if item.Name != name {
			continue
		}
		if item.Id == "" {
			return match, fmt.Errorf("the Arcane API returned a credential without an ID")
		}
		if match.Id != "" {
			return match, fmt.Errorf("multiple Git credentials match name %q", name)
		}
		match = item
	}
	if match.Id == "" {
		return match, fmt.Errorf("no Git credential found with name %q", name)
	}
	return match, nil
}
