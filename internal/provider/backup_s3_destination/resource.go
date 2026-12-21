package backup_s3_destination

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

var (
	_ resource.Resource                = &backupS3DestinationResource{}
	_ resource.ResourceWithConfigure   = &backupS3DestinationResource{}
	_ resource.ResourceWithImportState = &backupS3DestinationResource{}
)

type backupS3DestinationResource struct {
	client *client.ClientWithResponses
}

type backupS3DestinationModel struct {
	ID                       types.String `tfsdk:"id"`
	Name                     types.String `tfsdk:"name"`
	Endpoint                 types.String `tfsdk:"endpoint"`
	Bucket                   types.String `tfsdk:"bucket"`
	Region                   types.String `tfsdk:"region"`
	AccessKeyID              types.String `tfsdk:"access_key_id"`
	SecretAccessKeyWo        types.String `tfsdk:"secret_access_key_wo"`
	Prefix                   types.String `tfsdk:"prefix"`
	UseSsl                   types.Bool   `tfsdk:"use_ssl"`
	ForcePathStyle           types.Bool   `tfsdk:"force_path_style"`
	SecretAccessKeyWoVersion types.Int64  `tfsdk:"secret_access_key_wo_version"`
	SecretConfigured         types.Bool   `tfsdk:"secret_configured"`
}

func NewBackupS3DestinationResource() resource.Resource {
	return &backupS3DestinationResource{}
}

func (r *backupS3DestinationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_backup_s3_destination"
}

func (r *backupS3DestinationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an S3 backup destination in Arcane. Arcane tests the connection when creating or updating the destination. Write-only secrets require Terraform 1.11 or later.\n\nSupply `secret_access_key_wo` when changing connection settings. Change `secret_access_key_wo_version` to rotate the secret.",
		Attributes: map[string]schema.Attribute{
			"id":                           schema.StringAttribute{MarkdownDescription: "Arcane S3 destination ID.", Computed: true},
			"name":                         schema.StringAttribute{MarkdownDescription: "Display name of the destination.", Required: true},
			"endpoint":                     schema.StringAttribute{MarkdownDescription: "S3-compatible host and optional port. Leave empty for AWS S3.", Optional: true, Computed: true, Default: stringdefault.StaticString("")},
			"bucket":                       schema.StringAttribute{MarkdownDescription: "Existing bucket for backups.", Required: true},
			"region":                       schema.StringAttribute{MarkdownDescription: "Bucket region. Required for AWS S3. An empty value uses `us-east-1` for custom endpoints.", Optional: true, Computed: true, Default: stringdefault.StaticString("")},
			"access_key_id":                schema.StringAttribute{MarkdownDescription: "S3 access key ID.", Required: true},
			"secret_access_key_wo":         schema.StringAttribute{MarkdownDescription: "S3 secret access key. Required when creating, rotating, or changing connection settings.", Optional: true, Sensitive: true, WriteOnly: true},
			"prefix":                       schema.StringAttribute{MarkdownDescription: "Key prefix for backups, without leading or trailing slashes.", Optional: true, Computed: true, Default: stringdefault.StaticString("")},
			"use_ssl":                      schema.BoolAttribute{MarkdownDescription: "Use HTTPS for a custom endpoint. AWS S3 always uses HTTPS.", Optional: true, Computed: true, Default: booldefault.StaticBool(true)},
			"force_path_style":             schema.BoolAttribute{MarkdownDescription: "Place the bucket in the URL path. Often required for S3-compatible services.", Optional: true, Computed: true, Default: booldefault.StaticBool(false)},
			"secret_access_key_wo_version": schema.Int64Attribute{MarkdownDescription: "Version of the write-only secret. Change this value to rotate the secret.", Optional: true, Computed: true, Default: int64default.StaticInt64(1)},
			"secret_configured":            schema.BoolAttribute{MarkdownDescription: "Whether Arcane has a secret access key stored.", Computed: true},
		},
	}
}

func (r *backupS3DestinationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = shared.ConfigureAPIClient(req, resp)
}

func (m *backupS3DestinationModel) setRemote(remote client.S3Destination) {
	m.ID = shared.StringFromPointer(remote.Id)
	m.Name = shared.StringFromPointer(remote.Name)
	m.Endpoint = shared.StringFromPointer(remote.Endpoint)
	m.Bucket = shared.StringFromPointer(remote.Bucket)
	m.Region = shared.StringFromPointer(remote.Region)
	m.AccessKeyID = shared.StringFromPointer(remote.AccessKeyId)
	m.SecretAccessKeyWo = types.StringNull()
	m.Prefix = shared.StringFromPointer(remote.Prefix)
	m.UseSsl = shared.BoolFromPointer(remote.UseSsl)
	m.ForcePathStyle = shared.BoolFromPointer(remote.ForcePathStyle)
	if m.SecretAccessKeyWoVersion.IsNull() || m.SecretAccessKeyWoVersion.IsUnknown() {
		m.SecretAccessKeyWoVersion = types.Int64Value(1)
	}
	m.SecretConfigured = shared.BoolFromPointer(remote.SecretConfigured)
}

func (r *backupS3DestinationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config backupS3DestinationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var body client.CreateS3DestinationJSONRequestBody

	shared.SetStringIfKnown(&body.Name, plan.Name)
	shared.SetStringIfKnown(&body.Endpoint, plan.Endpoint)
	shared.SetStringIfKnown(&body.Bucket, plan.Bucket)
	shared.SetStringIfKnown(&body.Region, plan.Region)

	shared.SetStringIfKnown(&body.AccessKeyId, plan.AccessKeyID)

	shared.SetStringIfKnown(&body.Prefix, plan.Prefix)
	shared.SetBoolIfKnown(&body.UseSsl, plan.UseSsl)
	shared.SetBoolIfKnown(&body.ForcePathStyle, plan.ForcePathStyle)

	if _, err := prepareRequest(config, plan, backupS3DestinationModel{}, true, &body); err != nil {
		resp.Diagnostics.AddError("Prepare Backup S3 Destination Request", err.Error())
		return
	}
	result, err := r.client.CreateS3DestinationWithResponse(ctx, body)
	if err = shared.CheckAPIResponse("create Backup S3 Destination", result, err); err != nil {
		resp.Diagnostics.AddError("Create Backup S3 Destination", err.Error())
		return
	}
	if result.JSON200 == nil || (*result.JSON200).Id == nil || *(*result.JSON200).Id == "" {
		resp.Diagnostics.AddError("Create Backup S3 Destination", "Arcane did not return a successful response.")
		return
	}
	plan.setRemote((*result.JSON200))
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *backupS3DestinationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state backupS3DestinationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.client.GetS3DestinationWithResponse(ctx, state.ID.ValueString())
	if err == nil && result.StatusCode() == http.StatusNotFound {
		resp.State.RemoveResource(ctx)
		return
	}
	if err = shared.CheckAPIResponse("read Backup S3 Destination", result, err); err != nil {
		resp.Diagnostics.AddError("Read Backup S3 Destination", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success || result.JSON200.Data.Id == nil || *result.JSON200.Data.Id == "" {
		resp.Diagnostics.AddError("Read Backup S3 Destination", "Arcane did not return a successful response.")
		return
	}
	state.setRemote(result.JSON200.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *backupS3DestinationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config backupS3DestinationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var body client.UpdateS3DestinationJSONRequestBody
	changed := false
	// Non-nullable API fields use their zero value when a Terraform attribute is cleared.

	changed = shared.SetStringIfChanged(&body.Name, plan.Name, state.Name) || changed

	changed = shared.SetStringIfChanged(&body.Endpoint, plan.Endpoint, state.Endpoint) || changed

	changed = shared.SetStringIfChanged(&body.Bucket, plan.Bucket, state.Bucket) || changed

	changed = shared.SetStringIfChanged(&body.Region, plan.Region, state.Region) || changed

	if !plan.AccessKeyID.Equal(state.AccessKeyID) && !plan.AccessKeyID.IsUnknown() {
		changed = true
		shared.SetString(&body.AccessKeyId, plan.AccessKeyID.ValueString())
	}

	changed = shared.SetStringIfChanged(&body.Prefix, plan.Prefix, state.Prefix) || changed

	changed = shared.SetBoolIfChanged(&body.UseSsl, plan.UseSsl, state.UseSsl) || changed

	changed = shared.SetBoolIfChanged(&body.ForcePathStyle, plan.ForcePathStyle, state.ForcePathStyle) || changed

	requestChanged, err := prepareRequest(config, plan, state, false, &body)
	if err != nil {
		resp.Diagnostics.AddError("Prepare Backup S3 Destination Request", err.Error())
		return
	}
	changed = changed || requestChanged

	if !changed {
		plan.ID = shared.UsePriorIfUnknown(plan.ID, state.ID)
		plan.Name = shared.UsePriorIfUnknown(plan.Name, state.Name)
		plan.Endpoint = shared.UsePriorIfUnknown(plan.Endpoint, state.Endpoint)
		plan.Bucket = shared.UsePriorIfUnknown(plan.Bucket, state.Bucket)
		plan.Region = shared.UsePriorIfUnknown(plan.Region, state.Region)
		plan.AccessKeyID = shared.UsePriorIfUnknown(plan.AccessKeyID, state.AccessKeyID)
		plan.SecretAccessKeyWo = shared.UsePriorIfUnknown(plan.SecretAccessKeyWo, state.SecretAccessKeyWo)
		plan.Prefix = shared.UsePriorIfUnknown(plan.Prefix, state.Prefix)
		plan.UseSsl = shared.UsePriorIfUnknown(plan.UseSsl, state.UseSsl)
		plan.ForcePathStyle = shared.UsePriorIfUnknown(plan.ForcePathStyle, state.ForcePathStyle)
		plan.SecretAccessKeyWoVersion = shared.UsePriorIfUnknown(plan.SecretAccessKeyWoVersion, state.SecretAccessKeyWoVersion)
		plan.SecretConfigured = shared.UsePriorIfUnknown(plan.SecretConfigured, state.SecretConfigured)

		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}
	result, err := r.client.UpdateS3DestinationWithResponse(ctx, state.ID.ValueString(), body)
	if err = shared.CheckAPIResponse("update Backup S3 Destination", result, err); err != nil {
		resp.Diagnostics.AddError("Update Backup S3 Destination", err.Error())
		return
	}
	if result.JSON200 == nil || (*result.JSON200).Id == nil || *(*result.JSON200).Id == "" {
		resp.Diagnostics.AddError("Update Backup S3 Destination", "Arcane did not return a successful response.")
		return
	}
	plan.setRemote((*result.JSON200))
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *backupS3DestinationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state backupS3DestinationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	result, err := r.client.DeleteS3DestinationWithResponse(ctx, state.ID.ValueString(), nil)
	if err == nil && result.StatusCode() == http.StatusNotFound {
		return
	}
	if err = shared.CheckAPIResponse("delete Backup S3 Destination", result, err); err != nil {
		resp.Diagnostics.AddError("Delete Backup S3 Destination", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success {
		resp.Diagnostics.AddError("Delete Backup S3 Destination", "Arcane did not confirm deletion.")
	}
}

func (r *backupS3DestinationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
