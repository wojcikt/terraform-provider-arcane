package git_credential

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

var (
	_ datasource.DataSource                   = &gitCredentialDataSource{}
	_ datasource.DataSourceWithConfigure      = &gitCredentialDataSource{}
	_ datasource.DataSourceWithValidateConfig = &gitCredentialDataSource{}
)

type gitCredentialDataSource struct {
	client *client.ClientWithResponses
}

type gitCredentialDataSourceModel struct {
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	Host            types.String `tfsdk:"host"`
	AuthType        types.String `tfsdk:"auth_type"`
	RepositoryCount types.Int64  `tfsdk:"repository_count"`
}

func NewGitCredentialDataSource() datasource.DataSource {
	return &gitCredentialDataSource{}
}

func (d *gitCredentialDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_git_credential"
}

func (d *gitCredentialDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up a Git credential by ID or exact name. Specify exactly one of `id` or `name`. Arcane returns credential metadata without the write-only secrets.",
		Attributes: map[string]schema.Attribute{
			"id":               schema.StringAttribute{MarkdownDescription: "Arcane credential ID. Specify either `id` or `name`.", Optional: true, Computed: true},
			"name":             schema.StringAttribute{MarkdownDescription: "Unique credential name. Specify either `id` or `name`.", Optional: true, Computed: true},
			"host":             schema.StringAttribute{MarkdownDescription: "Git host, including the port when configured.", Computed: true},
			"auth_type":        schema.StringAttribute{MarkdownDescription: "Authentication type, `http` or `ssh`.", Computed: true},
			"repository_count": schema.Int64Attribute{MarkdownDescription: "Number of repositories using the credential.", Computed: true},
		},
	}
}

func (d *gitCredentialDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = shared.ConfigureDataSourceClient(req, resp)
}

func (d *gitCredentialDataSource) ValidateConfig(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	var data gitCredentialDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() || data.ID.IsUnknown() || data.Name.IsUnknown() {
		return
	}
	if _, _, err := shared.DataSourceSelector(data.ID, data.Name); err != nil {
		resp.Diagnostics.AddError("Invalid Git Credential Lookup", err.Error())
	}
}

func (m *gitCredentialDataSourceModel) setRemote(remote client.GitCredential) {
	m.ID = types.StringValue(string(remote.Id))
	m.Name = types.StringValue(string(remote.Name))
	m.Host = types.StringValue(string(remote.Host))
	m.AuthType = types.StringValue(string(remote.AuthType))
	m.RepositoryCount = types.Int64Value(remote.RepositoryCount)

}

func (d *gitCredentialDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data gitCredentialDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	selector, value, err := shared.DataSourceSelector(data.ID, data.Name)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Git Credential Lookup", err.Error())
		return
	}
	if selector == "name" {
		remote, err := findByName(ctx, d.client, value)
		if err != nil {
			resp.Diagnostics.AddError("Read Git Credential", err.Error())
			return
		}
		data.setRemote(remote)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	result, err := d.client.ListGitCredentialsWithResponse(ctx)
	if err = shared.CheckAPIResponse("list Git Credential", result, err); err != nil {
		resp.Diagnostics.AddError("Read Git Credential", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success {
		resp.Diagnostics.AddError("Read Git Credential", "Arcane did not return a successful list response.")
		return
	}
	for _, item := range result.JSON200.Data.GetOrEmpty() {
		if item.Id == data.ID.ValueString() {
			data.setRemote(item)
			resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
			return
		}
	}
	resp.Diagnostics.AddError("Read Git Credential", fmt.Sprintf("No Git Credential found with ID %q.", data.ID.ValueString()))

}
