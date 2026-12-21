package git_repository

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestRepositoryIDPlanModifier(t *testing.T) {
	t.Parallel()

	var resp resource.SchemaResponse
	NewGitRepositoryResource().Schema(context.Background(), resource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	id, ok := resp.Schema.Attributes["id"].(schema.StringAttribute)
	if !ok || !id.Computed || len(id.PlanModifiers) != 1 {
		t.Fatalf("expected a computed string ID with one plan modifier, got %#v", resp.Schema.Attributes["id"])
	}

	objectType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"id": tftypes.String}}
	existing := tftypes.NewValue(objectType, map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, "repository-id")})
	for _, test := range []struct {
		name       string
		state      tftypes.Value
		stateValue types.String
		want       types.String
	}{
		{name: "update preserves ID", state: existing, stateValue: types.StringValue("repository-id"), want: types.StringValue("repository-id")},
		{name: "create keeps ID unknown", state: tftypes.NewValue(objectType, nil), stateValue: types.StringNull(), want: types.StringUnknown()},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			req := planmodifier.StringRequest{
				State:       tfsdk.State{Raw: test.state},
				StateValue:  test.stateValue,
				ConfigValue: types.StringNull(),
				PlanValue:   types.StringUnknown(),
			}
			result := planmodifier.StringResponse{PlanValue: req.PlanValue}
			id.PlanModifiers[0].PlanModifyString(context.Background(), req, &result)
			if result.Diagnostics.HasError() || !result.PlanValue.Equal(test.want) {
				t.Fatalf("got %v with diagnostics %v, want %v", result.PlanValue, result.Diagnostics, test.want)
			}
		})
	}
}
