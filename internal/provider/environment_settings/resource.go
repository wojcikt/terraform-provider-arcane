// Package environment_settings manages Arcane's environment automation settings.
package environment_settings

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

type setting struct {
	name, key, kind, description string
}

// Arcane accepts setting values as strings, including booleans and numbers.
var settings = []setting{
	{"scheduled_prune_enabled", "scheduledPruneEnabled", "bool", "Enable scheduled pruning of unused Docker resources. Pruning can delete data."},
	{"scheduled_prune_interval", "scheduledPruneInterval", "string", "Cron expression for scheduled pruning."},
	{"prune_container_mode", "pruneContainerMode", "string", "Container prune mode: `none`, `stopped`, or `olderThan`."},
	{"prune_container_until", "pruneContainerUntil", "string", "Age threshold for container pruning in `olderThan` mode."},
	{"prune_image_mode", "pruneImageMode", "string", "Image prune mode: `none`, `dangling`, `all`, or `olderThan`."},
	{"prune_image_until", "pruneImageUntil", "string", "Age threshold for image pruning in `olderThan` mode."},
	{"prune_volume_mode", "pruneVolumeMode", "string", "Volume prune mode: `none`, `anonymous`, or `all`. Removing volumes can permanently delete data."},
	{"prune_network_mode", "pruneNetworkMode", "string", "Network prune mode: `none`, `unused`, or `olderThan`."},
	{"prune_network_until", "pruneNetworkUntil", "string", "Age threshold for network pruning in `olderThan` mode."},
	{"prune_build_cache_mode", "pruneBuildCacheMode", "string", "Build cache prune mode: `none`, `unused`, `all`, or `olderThan`."},
	{"prune_build_cache_until", "pruneBuildCacheUntil", "string", "Age threshold for build cache pruning in `olderThan` mode."},
	{"vulnerability_scan_enabled", "vulnerabilityScanEnabled", "bool", "Enable scheduled vulnerability scans of Docker images."},
	{"vulnerability_scan_interval", "vulnerabilityScanInterval", "string", "Cron expression for scheduled vulnerability scans."},
	{"vulnerability_update_gate_enabled", "vulnerabilityUpdateGateEnabled", "bool", "Scan images before updates and block updates that exceed the vulnerability limits."},
	{"vulnerability_update_gate_max_critical", "vulnerabilityUpdateGateMaxCritical", "int64", "Maximum critical vulnerabilities allowed before an update is blocked."},
	{"vulnerability_update_gate_max_high", "vulnerabilityUpdateGateMaxHigh", "int64", "Maximum high vulnerabilities allowed before an update is blocked. -1 disables this limit."},
	{"vulnerability_update_gate_max_medium", "vulnerabilityUpdateGateMaxMedium", "int64", "Maximum medium vulnerabilities allowed before an update is blocked. -1 disables this limit."},
	{"vulnerability_update_gate_max_low", "vulnerabilityUpdateGateMaxLow", "int64", "Maximum low vulnerabilities allowed before an update is blocked. -1 disables this limit."},
	{"polling_enabled", "pollingEnabled", "bool", "Enable automatic checks for image updates."},
	{"polling_interval", "pollingInterval", "string", "Cron expression for image update checks."},
	{"auto_update", "autoUpdate", "bool", "Automatically update containers when new images are available."},
	{"auto_update_interval", "autoUpdateInterval", "string", "Cron expression for automatic container updates."},
	{"auto_update_delay", "autoUpdateDelay", "int64", "Hours to wait before applying an available image update."},
	{"auto_update_mode", "autoUpdateMode", "string", "Container selection mode for automatic updates: `include` or `exclude`."},
	{"auto_update_excluded_containers", "autoUpdateExcludedContainers", "string", "Comma-separated container list used by the automatic update mode."},
	{"auto_heal_enabled", "autoHealEnabled", "bool", "Automatically restart unhealthy containers."},
	{"auto_heal_interval", "autoHealInterval", "string", "Cron expression for container health checks."},
	{"auto_heal_max_restarts", "autoHealMaxRestarts", "int64", "Maximum automatic restarts per container within the restart window."},
	{"auto_heal_restart_window", "autoHealRestartWindow", "int64", "Window in minutes for counting automatic restarts."},
	{"image_auto_patch_enabled", "imageAutoPatchEnabled", "bool", "Enable scheduled image patching."},
	{"image_auto_patch_interval", "imageAutoPatchInterval", "string", "Cron expression for scheduled image patching."},
}

type environmentSettingsResource struct {
	client *client.ClientWithResponses
}

var (
	_ resource.Resource                = &environmentSettingsResource{}
	_ resource.ResourceWithConfigure   = &environmentSettingsResource{}
	_ resource.ResourceWithImportState = &environmentSettingsResource{}
)

// NewResource constructs the environment settings resource.
func NewResource() resource.Resource { return &environmentSettingsResource{} }

func (r *environmentSettingsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_environment_settings"
}

func (r *environmentSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := map[string]schema.Attribute{
		"id": schema.StringAttribute{
			Computed: true, MarkdownDescription: "Environment ID.",
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"environment_id": schema.StringAttribute{
			Required: true, MarkdownDescription: "Arcane environment ID. Use `0` for the local environment. Changing it replaces this resource.",
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
		},
	}
	for _, s := range settings {
		switch s.kind {
		case "bool":
			attrs[s.name] = schema.BoolAttribute{Optional: true, MarkdownDescription: s.description}
		case "int64":
			attrs[s.name] = schema.Int64Attribute{Optional: true, MarkdownDescription: s.description}
		case "string":
			attrs[s.name] = schema.StringAttribute{Optional: true, MarkdownDescription: s.description}
		}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages selected automation settings for an Arcane environment. Only configured attributes are managed. Removing an attribute or destroying the resource leaves its Arcane value unchanged. Use one resource per environment to avoid conflicting ownership. Import using the environment ID.",
		Attributes:          attrs,
	}
}

func (r *environmentSettingsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = shared.ConfigureAPIClient(req, resp)
}

type attributeReader interface {
	GetAttribute(context.Context, path.Path, any) diag.Diagnostics
}

// settingValues returns only configured values. Null attributes relinquish ownership.
func settingValues(ctx context.Context, reader attributeReader) (map[string]string, diag.Diagnostics) {
	values := make(map[string]string)
	var diags diag.Diagnostics
	for _, s := range settings {
		var value attr.Value
		switch s.kind {
		case "bool":
			var v types.Bool
			diags.Append(reader.GetAttribute(ctx, path.Root(s.name), &v)...)
			value = v
			if !v.IsNull() && !v.IsUnknown() {
				values[s.key] = strconv.FormatBool(v.ValueBool())
			}
		case "int64":
			var v types.Int64
			diags.Append(reader.GetAttribute(ctx, path.Root(s.name), &v)...)
			value = v
			if !v.IsNull() && !v.IsUnknown() {
				values[s.key] = strconv.FormatInt(v.ValueInt64(), 10)
			}
		case "string":
			var v types.String
			diags.Append(reader.GetAttribute(ctx, path.Root(s.name), &v)...)
			value = v
			if !v.IsNull() && !v.IsUnknown() {
				values[s.key] = v.ValueString()
			}
		}
		if value != nil && value.IsUnknown() {
			diags.AddAttributeError(path.Root(s.name), "Unknown setting", "The setting must be known when applying changes.")
		}
	}
	return values, diags
}

func environmentID(ctx context.Context, reader attributeReader) (string, diag.Diagnostics) {
	var id types.String
	diags := reader.GetAttribute(ctx, path.Root("environment_id"), &id)
	if !diags.HasError() && (id.IsNull() || id.IsUnknown() || id.ValueString() == "") {
		diags.AddAttributeError(path.Root("environment_id"), "Invalid environment ID", "A non-empty environment ID is required.")
	}
	return id.ValueString(), diags
}

// applySnapshot writes only the selected settings, keeping unconfigured attributes null.
func applySnapshot(ctx context.Context, state *tfsdk.State, snapshot *client.SettingsSnapshot, selected map[string]string, importing bool) diag.Diagnostics {
	var diags diag.Diagnostics
	remote := make(map[string]string)
	for _, s := range snapshot.Settings.GetOrEmpty() {
		remote[s.Key] = s.Value
	}
	for _, s := range settings {
		if _, ok := selected[s.key]; !ok && !importing {
			continue
		}
		raw, ok := remote[s.key]
		if !ok {
			if !importing {
				diags.AddAttributeError(path.Root(s.name), "Missing Arcane setting", fmt.Sprintf("Arcane did not return %q for this environment.", s.key))
			}
			continue
		}
		var value any
		switch s.kind {
		case "bool":
			if raw != "true" && raw != "false" {
				diags.AddAttributeError(path.Root(s.name), "Invalid Arcane setting", "Expected a boolean value.")
				continue
			}
			value = types.BoolValue(raw == "true")
		case "int64":
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				diags.AddAttributeError(path.Root(s.name), "Invalid Arcane setting", "Expected an integer value.")
				continue
			}
			value = types.Int64Value(n)
		case "string":
			value = types.StringValue(raw)
		}
		diags.Append(state.SetAttribute(ctx, path.Root(s.name), value)...)
	}
	return diags
}

func (r *environmentSettingsResource) get(ctx context.Context, id string) (*client.SettingsSnapshot, error) {
	result, err := r.client.GetEnvironmentSettingsWithResponse(ctx, id)
	if err = shared.CheckAPIResponse("read environment settings", result, err); err != nil {
		return nil, err
	}
	if result.JSON200 == nil {
		return nil, errors.New("missing settings snapshot in Arcane response")
	}
	return result.JSON200, nil
}

func (r *environmentSettingsResource) patch(ctx context.Context, id string, values map[string]string) (*client.SettingsSnapshot, error) {
	result, err := r.client.UpdateEnvironmentSettingsWithResponse(ctx, id, client.UpdateEnvironmentSettingsJSONRequestBody(values))
	if err = shared.CheckAPIResponse("update environment settings", result, err); err != nil {
		return nil, err
	}
	if result.JSON200 == nil {
		return nil, errors.New("missing settings snapshot in Arcane response")
	}
	return result.JSON200, nil
}

func (r *environmentSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	id, diags := environmentID(ctx, req.Plan)
	resp.Diagnostics.Append(diags...)
	values, diags := settingValues(ctx, req.Plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	var snapshot *client.SettingsSnapshot
	var err error
	if len(values) == 0 {
		snapshot, err = r.get(ctx, id)
	} else {
		snapshot, err = r.patch(ctx, id, values)
	}
	if err != nil {
		resp.Diagnostics.AddError("Create Environment Settings", err.Error())
		return
	}
	resp.State.Raw = req.Plan.Raw
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), types.StringValue(id))...)
	resp.Diagnostics.Append(applySnapshot(ctx, &resp.State, snapshot, values, false)...)
}

func (r *environmentSettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	id, diags := environmentID(ctx, req.State)
	resp.Diagnostics.Append(diags...)
	values, diags := settingValues(ctx, req.State)
	resp.Diagnostics.Append(diags...)
	var resourceID types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &resourceID)...)
	if resp.Diagnostics.HasError() {
		return
	}
	snapshot, err := r.get(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Read Environment Settings", err.Error())
		return
	}
	resp.State = req.State
	// Import starts with only environment_id, so populate the available settings.
	importing := resourceID.IsNull()
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), types.StringValue(id))...)
	resp.Diagnostics.Append(applySnapshot(ctx, &resp.State, snapshot, values, importing)...)
}

func (r *environmentSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	id, diags := environmentID(ctx, req.Plan)
	resp.Diagnostics.Append(diags...)
	values, diags := settingValues(ctx, req.Plan)
	resp.Diagnostics.Append(diags...)
	previous, diags := settingValues(ctx, req.State)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	changes := make(map[string]string)
	for key, value := range values {
		if old, ok := previous[key]; !ok || old != value {
			changes[key] = value
		}
	}
	var snapshot *client.SettingsSnapshot
	if len(changes) != 0 {
		var err error
		snapshot, err = r.patch(ctx, id, changes)
		if err != nil {
			resp.Diagnostics.AddError("Update Environment Settings", err.Error())
			return
		}
	}
	resp.State.Raw = req.Plan.Raw
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), types.StringValue(id))...)
	if snapshot != nil {
		resp.Diagnostics.Append(applySnapshot(ctx, &resp.State, snapshot, values, false)...)
	}
}

// Delete releases ownership without changing the environment's settings.
func (r *environmentSettingsResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
}

func (r *environmentSettingsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("environment_id"), req, resp)
}
