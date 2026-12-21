package git_repository

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

var (
	_ datasource.DataSource              = &gitRepositoryDataSource{}
	_ datasource.DataSourceWithConfigure = &gitRepositoryDataSource{}
)

type gitRepositoryDataSource struct {
	client *client.ClientWithResponses
}

type gitRepositoryDataSourceModel struct {
	ID                     types.String `tfsdk:"id"`
	Name                   types.String `tfsdk:"name"`
	URL                    types.String `tfsdk:"url"`
	Description            types.String `tfsdk:"description"`
	GitProvider            types.String `tfsdk:"git_provider"`
	Enabled                types.Bool   `tfsdk:"enabled"`
	CredentialID           types.String `tfsdk:"credential_id"`
	AuthType               types.String `tfsdk:"auth_type"`
	Username               types.String `tfsdk:"username"`
	SSHHostKeyVerification types.String `tfsdk:"ssh_host_key_verification"`
	CommitAuthorName       types.String `tfsdk:"commit_author_name"`
	CommitAuthorEmail      types.String `tfsdk:"commit_author_email"`
	HasToken               types.Bool   `tfsdk:"has_token"`
	HasSSHKey              types.Bool   `tfsdk:"has_ssh_key"`
}

func NewGitRepositoryDataSource() datasource.DataSource {
	return &gitRepositoryDataSource{}
}

func (d *gitRepositoryDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_git_repository"
}

func (d *gitRepositoryDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up an Arcane Git repository by ID.",
		Attributes: map[string]schema.Attribute{
			"id":                        schema.StringAttribute{MarkdownDescription: "Arcane repository ID.", Required: true},
			"name":                      schema.StringAttribute{MarkdownDescription: "Repository display name.", Computed: true},
			"url":                       schema.StringAttribute{MarkdownDescription: "Git repository URL.", Computed: true},
			"description":               schema.StringAttribute{MarkdownDescription: "Repository description.", Computed: true},
			"git_provider":              schema.StringAttribute{MarkdownDescription: "Forge used for repository web links.", Computed: true},
			"enabled":                   schema.BoolAttribute{MarkdownDescription: "Whether the repository is enabled.", Computed: true},
			"credential_id":             schema.StringAttribute{MarkdownDescription: "ID of the saved Git credential, if linked.", Computed: true},
			"auth_type":                 schema.StringAttribute{MarkdownDescription: "Authentication type.", Computed: true},
			"username":                  schema.StringAttribute{MarkdownDescription: "Username for inline HTTP authentication.", Computed: true},
			"ssh_host_key_verification": schema.StringAttribute{MarkdownDescription: "SSH host key verification mode.", Computed: true},
			"commit_author_name":        schema.StringAttribute{MarkdownDescription: "Author name for commits pushed by Arcane.", Computed: true},
			"commit_author_email":       schema.StringAttribute{MarkdownDescription: "Author email for commits pushed by Arcane.", Computed: true},
			"has_token":                 schema.BoolAttribute{MarkdownDescription: "Whether Arcane has an inline token stored.", Computed: true},
			"has_ssh_key":               schema.BoolAttribute{MarkdownDescription: "Whether Arcane has an inline SSH key stored.", Computed: true},
		},
	}
}

func (d *gitRepositoryDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = shared.ConfigureDataSourceClient(req, resp)
}

func (m *gitRepositoryDataSourceModel) setRemote(remote client.GitRepository) {
	m.Name = shared.StringFromPointer(remote.Name)
	m.URL = shared.StringFromPointer(remote.Url)
	m.Description = shared.NullStringFromPointer(remote.Description)
	m.GitProvider = shared.StringFromPointer(remote.Provider)
	m.Enabled = shared.BoolFromPointer(remote.Enabled)
	m.CredentialID = types.StringNull()
	if value := remote.CredentialId.GetOrEmpty(); value != "" {
		m.CredentialID = types.StringValue(value)
	}
	m.AuthType = shared.StringFromPointer(remote.AuthType)
	m.Username = shared.StringFromPointer(remote.Username)
	m.SSHHostKeyVerification = shared.StringFromPointer(remote.SshHostKeyVerification)
	m.CommitAuthorName = shared.StringFromPointer(remote.CommitAuthorName)
	m.CommitAuthorEmail = shared.StringFromPointer(remote.CommitAuthorEmail)
	m.HasToken = shared.BoolFromPointer(remote.HasToken)
	m.HasSSHKey = shared.BoolFromPointer(remote.HasSshKey)

}

func (d *gitRepositoryDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data gitRepositoryDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if data.ID.IsNull() || data.ID.IsUnknown() || data.ID.ValueString() == "" {
		resp.Diagnostics.AddError("Read Git Repository", "A non-empty id is required.")
		return
	}

	result, err := d.client.GetGitRepositoryWithResponse(ctx, data.ID.ValueString())
	if err = shared.CheckAPIResponse("read Git Repository", result, err); err != nil {
		resp.Diagnostics.AddError("Read Git Repository", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success || result.JSON200.Data.Id == nil || *result.JSON200.Data.Id != data.ID.ValueString() {
		resp.Diagnostics.AddError("Read Git Repository", "Arcane did not return a successful response.")
		return
	}
	data.setRemote(result.JSON200.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)

}
