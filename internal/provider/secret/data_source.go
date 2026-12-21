package secret

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
)

type secretDataSource struct {
	client *client.ClientWithResponses
}

type dataSourceModel struct {
	ID                   types.String `tfsdk:"id"`
	Key                  types.String `tfsdk:"key"`
	EnvironmentIDs       types.Set    `tfsdk:"environment_ids"`
	AllEnvironments      types.Bool   `tfsdk:"all_environments"`
	InjectIntoContainers types.Bool   `tfsdk:"inject_into_containers"`
}

var _ datasource.DataSourceWithValidateConfig = &secretDataSource{}

// NewDataSource constructs a manual secret lookup.
func NewDataSource() datasource.DataSource { return &secretDataSource{} }

func (d *secretDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_secret"
}

func (d *secretDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up metadata for a manual global secret by ID or exact key. Specify exactly one of `id` or `key`. Keys may occur in multiple environment scopes; use the ID when a key is ambiguous. Secret values are never returned. The API key needs variable list permission.",
		Attributes: map[string]schema.Attribute{
			"id":                     schema.StringAttribute{Optional: true, Computed: true, MarkdownDescription: "Arcane secret ID. Specify either `id` or `key`."},
			"key":                    schema.StringAttribute{Optional: true, Computed: true, MarkdownDescription: "Exact environment variable key. Specify either `id` or `key`."},
			"environment_ids":        schema.SetAttribute{Computed: true, ElementType: types.StringType, MarkdownDescription: "Environment IDs to which the secret applies."},
			"all_environments":       schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the secret applies to all environments."},
			"inject_into_containers": schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether Arcane injects the secret into all containers in the selected environments."},
		},
	}
}

func (d *secretDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	api, ok := req.ProviderData.(*client.ClientWithResponses)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Provider Data", fmt.Sprintf("Expected an Arcane API client, got %T.", req.ProviderData))
		return
	}
	d.client = api
}

func (m dataSourceModel) selector() (string, string, error) {
	if m.ID.IsUnknown() || m.Key.IsUnknown() {
		return "", "", fmt.Errorf("id or key must be known")
	}
	if m.ID.IsNull() == m.Key.IsNull() {
		return "", "", fmt.Errorf("specify exactly one of id or key")
	}
	if !m.ID.IsNull() {
		if m.ID.ValueString() == "" {
			return "", "", fmt.Errorf("a non-empty id is required")
		}
		return "id", m.ID.ValueString(), nil
	}
	if m.Key.ValueString() == "" {
		return "", "", fmt.Errorf("a non-empty key is required")
	}
	return "key", m.Key.ValueString(), nil
}

func (d *secretDataSource) ValidateConfig(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	var data dataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() || data.ID.IsUnknown() || data.Key.IsUnknown() {
		return
	}
	if _, _, err := data.selector(); err != nil {
		resp.Diagnostics.AddError("Invalid secret lookup", err.Error())
	}
}

func (d *secretDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data dataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	selector, value, err := data.selector()
	if err != nil {
		resp.Diagnostics.AddError("Invalid secret lookup", err.Error())
		return
	}
	remote, found, err := lookupSecret(ctx, d.client, selector, value)
	if err != nil {
		resp.Diagnostics.AddError("Read secret", err.Error())
		return
	}
	if !found {
		resp.Diagnostics.AddError("Read secret", fmt.Sprintf("No manual secret found with %s %q.", selector, value))
		return
	}
	ids, diags := remote.environmentSet(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.ID = types.StringValue(remote.id)
	data.Key = types.StringValue(remote.key)
	data.EnvironmentIDs = ids
	data.AllEnvironments = types.BoolValue(remote.all)
	data.InjectIntoContainers = types.BoolValue(remote.inject)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
