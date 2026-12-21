package backup_s3_destination

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

var (
	_ datasource.DataSource                   = &backupS3DestinationDataSource{}
	_ datasource.DataSourceWithConfigure      = &backupS3DestinationDataSource{}
	_ datasource.DataSourceWithValidateConfig = &backupS3DestinationDataSource{}
)

type backupS3DestinationDataSource struct {
	client *client.ClientWithResponses
}

type backupS3DestinationDataSourceModel struct {
	ID               types.String `tfsdk:"id"`
	Name             types.String `tfsdk:"name"`
	Endpoint         types.String `tfsdk:"endpoint"`
	Bucket           types.String `tfsdk:"bucket"`
	Region           types.String `tfsdk:"region"`
	AccessKeyID      types.String `tfsdk:"access_key_id"`
	Prefix           types.String `tfsdk:"prefix"`
	UseSsl           types.Bool   `tfsdk:"use_ssl"`
	ForcePathStyle   types.Bool   `tfsdk:"force_path_style"`
	SecretConfigured types.Bool   `tfsdk:"secret_configured"`
}

func NewBackupS3DestinationDataSource() datasource.DataSource {
	return &backupS3DestinationDataSource{}
}

func (d *backupS3DestinationDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_backup_s3_destination"
}

func (d *backupS3DestinationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up an Arcane S3 backup destination by ID or exact name. Specify exactly one of `id` or `name`. The secret access key is not returned.",
		Attributes: map[string]schema.Attribute{
			"id":                schema.StringAttribute{MarkdownDescription: "Arcane S3 destination ID. Specify either `id` or `name`.", Optional: true, Computed: true},
			"name":              schema.StringAttribute{MarkdownDescription: "Unique destination name. Specify either `id` or `name`.", Optional: true, Computed: true},
			"endpoint":          schema.StringAttribute{MarkdownDescription: "S3-compatible host and optional port, or empty for AWS S3.", Computed: true},
			"bucket":            schema.StringAttribute{MarkdownDescription: "Bucket used for backups.", Computed: true},
			"region":            schema.StringAttribute{MarkdownDescription: "Bucket region.", Computed: true},
			"access_key_id":     schema.StringAttribute{MarkdownDescription: "S3 access key ID.", Computed: true},
			"prefix":            schema.StringAttribute{MarkdownDescription: "Key prefix for backups.", Computed: true},
			"use_ssl":           schema.BoolAttribute{MarkdownDescription: "Whether HTTPS is used for a custom endpoint.", Computed: true},
			"force_path_style":  schema.BoolAttribute{MarkdownDescription: "Whether the bucket is placed in the URL path.", Computed: true},
			"secret_configured": schema.BoolAttribute{MarkdownDescription: "Whether Arcane has a secret access key stored.", Computed: true},
		},
	}
}

func (d *backupS3DestinationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = shared.ConfigureDataSourceClient(req, resp)
}

func (d *backupS3DestinationDataSource) ValidateConfig(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	var data backupS3DestinationDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() || data.ID.IsUnknown() || data.Name.IsUnknown() {
		return
	}
	if _, _, err := shared.DataSourceSelector(data.ID, data.Name); err != nil {
		resp.Diagnostics.AddError("Invalid Backup S3 Destination Lookup", err.Error())
	}
}

func (m *backupS3DestinationDataSourceModel) setRemote(remote client.S3Destination) {
	m.ID = shared.StringFromPointer(remote.Id)
	m.Name = shared.StringFromPointer(remote.Name)
	m.Endpoint = shared.StringFromPointer(remote.Endpoint)
	m.Bucket = shared.StringFromPointer(remote.Bucket)
	m.Region = shared.StringFromPointer(remote.Region)
	m.AccessKeyID = shared.StringFromPointer(remote.AccessKeyId)
	m.Prefix = shared.StringFromPointer(remote.Prefix)
	m.UseSsl = shared.BoolFromPointer(remote.UseSsl)
	m.ForcePathStyle = shared.BoolFromPointer(remote.ForcePathStyle)
	m.SecretConfigured = shared.BoolFromPointer(remote.SecretConfigured)

}

func (d *backupS3DestinationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data backupS3DestinationDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	selector, value, err := shared.DataSourceSelector(data.ID, data.Name)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Backup S3 Destination Lookup", err.Error())
		return
	}
	if selector == "name" {
		remote, err := findByName(ctx, d.client, value)
		if err != nil {
			resp.Diagnostics.AddError("Read Backup S3 Destination", err.Error())
			return
		}
		data.setRemote(remote)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	result, err := d.client.GetS3DestinationWithResponse(ctx, data.ID.ValueString())
	if err = shared.CheckAPIResponse("read Backup S3 Destination", result, err); err != nil {
		resp.Diagnostics.AddError("Read Backup S3 Destination", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success || result.JSON200.Data.Id == nil || *result.JSON200.Data.Id != data.ID.ValueString() {
		resp.Diagnostics.AddError("Read Backup S3 Destination", "Arcane did not return a successful response.")
		return
	}
	data.setRemote(result.JSON200.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)

}
