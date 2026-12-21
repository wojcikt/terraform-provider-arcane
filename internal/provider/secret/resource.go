package secret

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

type secretResource struct {
	client *client.ClientWithResponses
}

type resourceModel struct {
	ID                   types.String `tfsdk:"id"`
	Key                  types.String `tfsdk:"key"`
	EnvironmentIDs       types.Set    `tfsdk:"environment_ids"`
	AllEnvironments      types.Bool   `tfsdk:"all_environments"`
	InjectIntoContainers types.Bool   `tfsdk:"inject_into_containers"`
	ValueWo              types.String `tfsdk:"value_wo"`
	ValueWoVersion       types.Int64  `tfsdk:"value_wo_version"`
}

var (
	_          resource.ResourceWithConfigure   = &secretResource{}
	_          resource.ResourceWithImportState = &secretResource{}
	keyPattern                                  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// NewResource constructs a manual secret resource.
func NewResource() resource.Resource { return &secretResource{} }

func (r *secretResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_secret"
}

func (r *secretResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a manual global secret in Arcane. Arcane syncs changes to the selected environments in the background. The value is write-only and requires Terraform 1.11 or later. Change `value_wo_version` to rotate it. Import using the secret ID. The API key needs variable list permission for refresh, updates, and deletion.",
		Attributes: map[string]schema.Attribute{
			"id":  schema.StringAttribute{Computed: true, MarkdownDescription: "Arcane secret ID.", PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"key": schema.StringAttribute{Required: true, MarkdownDescription: "Environment variable key. Use letters, digits and underscores, and do not start with a digit."},
			"environment_ids": schema.SetAttribute{
				Optional: true, Computed: true, ElementType: types.StringType,
				Default:             setdefault.StaticValue(emptyEnvironmentSet()),
				MarkdownDescription: "Environment IDs to scope the secret to. An empty set targets all environments.",
			},
			"all_environments": schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the secret applies to all environments."},
			"inject_into_containers": schema.BoolAttribute{
				Optional: true, Computed: true, Default: booldefault.StaticBool(false),
				MarkdownDescription: "Inject the secret into all containers in the selected environments.",
			},
			"value_wo": schema.StringAttribute{
				Optional: true, Sensitive: true, WriteOnly: true,
				MarkdownDescription: "Secret value. Required when creating or rotating the secret. Never stored in Terraform state.",
			},
			"value_wo_version": schema.Int64Attribute{
				Optional: true, Computed: true, Default: int64default.StaticInt64(1),
				MarkdownDescription: "Version of the write-only value. Change it to rotate the secret.",
			},
		},
	}
}

func (r *secretResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = shared.ConfigureAPIClient(req, resp)
}

func (m *resourceModel) setMetadata(remote metadata) {
	m.ID = types.StringValue(remote.id)
	m.Key = types.StringValue(remote.key)
	m.AllEnvironments = types.BoolValue(remote.all)
	m.InjectIntoContainers = types.BoolValue(remote.inject)
	m.ValueWo = types.StringNull()
	if m.ValueWoVersion.IsNull() || m.ValueWoVersion.IsUnknown() {
		m.ValueWoVersion = types.Int64Value(1)
	}
}

func (m *resourceModel) setState(ctx context.Context, remote metadata) error {
	ids, diags := remote.environmentSet(ctx)
	if diags.HasError() {
		return fmt.Errorf("unable to convert Arcane environment IDs")
	}
	m.setMetadata(remote)
	m.EnvironmentIDs = ids
	return nil
}

func requestScope(ctx context.Context, ids types.Set, body *client.GlobalVariable) error {
	var values []string
	if ids.IsNull() || ids.IsUnknown() {
		return fmt.Errorf("environment_ids must be known")
	}
	if diags := ids.ElementsAs(ctx, &values, false); diags.HasError() {
		return fmt.Errorf("environment_ids must contain known strings")
	}
	if slices.Contains(values, "") {
		return fmt.Errorf("environment_ids cannot contain an empty ID")
	}
	body.EnvironmentIds.Set(values)
	all := len(values) == 0
	body.AllEnvironments = &all
	return nil
}

func setValue(config resourceModel, body *client.GlobalVariable) error {
	if config.ValueWo.IsNull() || config.ValueWo.IsUnknown() {
		return fmt.Errorf("value_wo is required when creating or rotating a secret")
	}
	shared.SetString(&body.Value, config.ValueWo.ValueString())
	return nil
}

func mutationMetadata(v *client.GlobalVariable) (metadata, error) {
	if v == nil {
		return metadata{}, fmt.Errorf("the Arcane API did not return secret metadata")
	}
	return decodeMetadata(*v)
}

func (r *secretResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !keyPattern.MatchString(plan.Key.ValueString()) {
		resp.Diagnostics.AddError("Invalid secret key", "Use letters, digits and underscores, and do not start with a digit.")
		return
	}
	yes := true
	body := client.CreateVariableJSONRequestBody{IsSecret: &yes}
	shared.SetString(&body.Key, plan.Key.ValueString())
	inject := plan.InjectIntoContainers.ValueBool()
	body.InjectIntoContainers = &inject
	if err := requestScope(ctx, plan.EnvironmentIDs, &body); err != nil {
		resp.Diagnostics.AddError("Prepare secret", err.Error())
		return
	}
	if err := setValue(config, &body); err != nil {
		resp.Diagnostics.AddError("Prepare secret", err.Error())
		return
	}
	result, err := r.client.CreateVariableWithResponse(ctx, body)
	if err = shared.CheckAPIResponse("create secret", result, err); err != nil {
		resp.Diagnostics.AddError("Create secret", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success {
		resp.Diagnostics.AddError("Create secret", "Arcane did not confirm creation.")
		return
	}
	remote, err := mutationMetadata(result.JSON200.Data.Variable)
	if err == nil {
		err = plan.setState(ctx, remote)
	}
	if err != nil {
		resp.Diagnostics.AddError("Create secret", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *secretResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	remote, found, err := lookupSecret(ctx, r.client, "id", state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Read secret", err.Error())
		return
	}
	if !found {
		resp.State.RemoveResource(ctx)
		return
	}
	if err := state.setState(ctx, remote); err != nil {
		resp.Diagnostics.AddError("Read secret", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *secretResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if _, err := requireSecret(ctx, r.client, state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Update secret", err.Error())
		return
	}
	var body client.UpdateVariableJSONRequestBody
	changed := false
	if !plan.Key.Equal(state.Key) {
		if !keyPattern.MatchString(plan.Key.ValueString()) {
			resp.Diagnostics.AddError("Invalid secret key", "Use letters, digits and underscores, and do not start with a digit.")
			return
		}
		shared.SetString(&body.Key, plan.Key.ValueString())
		changed = true
	}
	if !plan.EnvironmentIDs.Equal(state.EnvironmentIDs) {
		if err := requestScope(ctx, plan.EnvironmentIDs, &body); err != nil {
			resp.Diagnostics.AddError("Prepare secret", err.Error())
			return
		}
		changed = true
	}
	if !plan.InjectIntoContainers.Equal(state.InjectIntoContainers) {
		inject := plan.InjectIntoContainers.ValueBool()
		body.InjectIntoContainers = &inject
		changed = true
	}
	if !plan.ValueWoVersion.Equal(state.ValueWoVersion) {
		if err := setValue(config, &body); err != nil {
			resp.Diagnostics.AddError("Prepare secret", err.Error())
			return
		}
		changed = true
	}
	if !changed {
		plan.AllEnvironments = state.AllEnvironments
		plan.ValueWo = types.StringNull()
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}
	result, err := r.client.UpdateVariableWithResponse(ctx, state.ID.ValueString(), body)
	if err = shared.CheckAPIResponse("update secret", result, err); err != nil {
		resp.Diagnostics.AddError("Update secret", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success {
		resp.Diagnostics.AddError("Update secret", "Arcane did not confirm the update.")
		return
	}
	remote, err := mutationMetadata(result.JSON200.Data.Variable)
	if err == nil && remote.id != state.ID.ValueString() {
		err = fmt.Errorf("the Arcane API returned a different secret ID")
	}
	if err == nil {
		err = plan.setState(ctx, remote)
	}
	if err != nil {
		resp.Diagnostics.AddError("Update secret", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *secretResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, found, err := lookupSecret(ctx, r.client, "id", state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Delete secret", err.Error())
		return
	}
	if !found {
		return
	}
	result, err := r.client.DeleteVariableWithResponse(ctx, state.ID.ValueString())
	if err == nil && result.StatusCode() == http.StatusNotFound {
		return
	}
	if err = shared.CheckAPIResponse("delete secret", result, err); err != nil {
		resp.Diagnostics.AddError("Delete secret", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success {
		resp.Diagnostics.AddError("Delete secret", "Arcane did not confirm deletion.")
	}
}

func (r *secretResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
