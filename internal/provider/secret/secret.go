// Package secret manages Arcane's manual global secrets.
package secret

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

type metadata struct {
	id, key      string
	environments []string
	all, inject  bool
}

// Only metadata is copied from Arcane. A list can also contain readable variables.
func decodeMetadata(v client.GlobalVariable) (metadata, error) {
	if v.Id == nil || *v.Id == "" || v.Key == nil || *v.Key == "" ||
		v.IsSecret == nil || !*v.IsSecret || v.AllEnvironments == nil || v.InjectIntoContainers == nil {
		return metadata{}, fmt.Errorf("the Arcane API returned incomplete secret metadata")
	}
	return metadata{
		id: *v.Id, key: *v.Key, environments: v.EnvironmentIds.GetOrEmpty(),
		all: *v.AllEnvironments, inject: *v.InjectIntoContainers,
	}, nil
}

func (m metadata) environmentSet(ctx context.Context) (types.Set, diag.Diagnostics) {
	ids := m.environments
	if ids == nil {
		ids = []string{}
	}
	return types.SetValueFrom(ctx, types.StringType, ids)
}

func emptyEnvironmentSet() types.Set {
	return types.SetValueMust(types.StringType, []attr.Value{})
}

// lookupSecret returns found=false only after a successful, complete list response.
// A matching readable variable is never treated as a managed secret.
func lookupSecret(ctx context.Context, api *client.ClientWithResponses, selector, value string) (metadata, bool, error) {
	result, err := api.ListVariablesWithResponse(ctx)
	if err = shared.CheckAPIResponse("list variables", result, err); err != nil {
		return metadata{}, false, err
	}
	if result.JSON200 == nil || !result.JSON200.Success || !result.JSON200.Data.IsSpecified() {
		return metadata{}, false, fmt.Errorf("the Arcane API did not return a successful variable list")
	}
	var match metadata
	found := false
	for _, v := range result.JSON200.Data.GetOrEmpty() {
		if selector == "id" {
			if v.Id == nil || *v.Id != value {
				continue
			}
			if v.IsSecret == nil || !*v.IsSecret {
				return metadata{}, false, fmt.Errorf("the selected variable is not a manual secret")
			}
		} else if v.IsSecret == nil || !*v.IsSecret || v.Key == nil || *v.Key != value {
			continue
		}
		if found {
			return metadata{}, false, fmt.Errorf("multiple manual secrets match %s %q; use the ID", selector, value)
		}
		match, err = decodeMetadata(v)
		if err != nil {
			return metadata{}, false, err
		}
		found = true
	}
	return match, found, nil
}

func requireSecret(ctx context.Context, api *client.ClientWithResponses, id string) (metadata, error) {
	m, found, err := lookupSecret(ctx, api, "id", id)
	if err != nil {
		return metadata{}, err
	}
	if !found {
		return metadata{}, fmt.Errorf("no manual secret found with ID %q", id)
	}
	return m, nil
}
