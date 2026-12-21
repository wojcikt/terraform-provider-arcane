package git_repository

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

var (
	_ resource.Resource                = &gitRepositoryResource{}
	_ resource.ResourceWithConfigure   = &gitRepositoryResource{}
	_ resource.ResourceWithImportState = &gitRepositoryResource{}
)

type gitRepositoryResource struct {
	client *client.ClientWithResponses
}

type gitRepositoryModel struct {
	ID                     types.String `tfsdk:"id"`
	Name                   types.String `tfsdk:"name"`
	URL                    types.String `tfsdk:"url"`
	Description            types.String `tfsdk:"description"`
	GitProvider            types.String `tfsdk:"git_provider"`
	Enabled                types.Bool   `tfsdk:"enabled"`
	CredentialID           types.String `tfsdk:"credential_id"`
	AuthType               types.String `tfsdk:"auth_type"`
	Username               types.String `tfsdk:"username"`
	TokenWo                types.String `tfsdk:"token_wo"`
	SSHKeyWo               types.String `tfsdk:"ssh_key_wo"`
	SSHHostKeyVerification types.String `tfsdk:"ssh_host_key_verification"`
	CommitAuthorName       types.String `tfsdk:"commit_author_name"`
	CommitAuthorEmail      types.String `tfsdk:"commit_author_email"`
	SecretWoVersion        types.Int64  `tfsdk:"secret_wo_version"`
	HasToken               types.Bool   `tfsdk:"has_token"`
	HasSSHKey              types.Bool   `tfsdk:"has_ssh_key"`
}

func NewGitRepositoryResource() resource.Resource {
	return &gitRepositoryResource{}
}

func (r *gitRepositoryResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_git_repository"
}

func (r *gitRepositoryResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an Arcane Git repository registration. Use a saved credential or supply inline authentication. Write-only inputs require Terraform 1.11 or later.\n\nChange `secret_wo_version` to rotate an inline token or key. Use a saved credential for SSH keys that require a passphrase.",
		Attributes: map[string]schema.Attribute{
			"id":                        schema.StringAttribute{MarkdownDescription: "Arcane repository ID.", Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"name":                      schema.StringAttribute{MarkdownDescription: "Repository display name.", Required: true},
			"url":                       schema.StringAttribute{MarkdownDescription: "Git repository URL. Do not include passwords or tokens in the URL.", Required: true},
			"description":               schema.StringAttribute{MarkdownDescription: "Repository description.", Optional: true},
			"git_provider":              schema.StringAttribute{MarkdownDescription: "Forge for web links. Accepts `github`, `gitlab`, `gitea`, or `bitbucket`. An empty value detects the forge from the URL.", Optional: true, Computed: true, Default: stringdefault.StaticString("")},
			"enabled":                   schema.BoolAttribute{MarkdownDescription: "Whether the repository is enabled.", Optional: true, Computed: true, Default: booldefault.StaticBool(true)},
			"credential_id":             schema.StringAttribute{MarkdownDescription: "ID of a saved Git credential. Its host and protocol must match the repository URL.", Optional: true},
			"auth_type":                 schema.StringAttribute{MarkdownDescription: "Authentication type, `none`, `http`, or `ssh`. Defaults to `none` for public repositories and is inferred from a saved credential when omitted.", Optional: true, Computed: true},
			"username":                  schema.StringAttribute{MarkdownDescription: "Username for inline HTTP authentication.", Optional: true, Computed: true, Default: stringdefault.StaticString("")},
			"token_wo":                  schema.StringAttribute{MarkdownDescription: "Inline HTTP token or password. Change `secret_wo_version` to rotate it.", Optional: true, Sensitive: true, WriteOnly: true},
			"ssh_key_wo":                schema.StringAttribute{MarkdownDescription: "Inline SSH private key. Use a saved credential for a passphrase-protected key. Change `secret_wo_version` to rotate it.", Optional: true, Sensitive: true, WriteOnly: true},
			"ssh_host_key_verification": schema.StringAttribute{MarkdownDescription: "SSH host key verification mode, `strict`, `accept_new`, or `skip`. Saved SSH credentials require verification.", Optional: true, Computed: true, Default: stringdefault.StaticString("accept_new")},
			"commit_author_name":        schema.StringAttribute{MarkdownDescription: "Author name for commits pushed by Arcane. An empty value uses Arcane's default.", Optional: true, Computed: true, Default: stringdefault.StaticString("")},
			"commit_author_email":       schema.StringAttribute{MarkdownDescription: "Author email for commits pushed by Arcane. An empty value uses Arcane's default.", Optional: true, Computed: true, Default: stringdefault.StaticString("")},
			"secret_wo_version":         schema.Int64Attribute{MarkdownDescription: "Version of inline write-only inputs. Change this value to rotate an inline token or key.", Optional: true, Computed: true, Default: int64default.StaticInt64(1)},
			"has_token":                 schema.BoolAttribute{MarkdownDescription: "Whether Arcane has an inline token stored.", Computed: true},
			"has_ssh_key":               schema.BoolAttribute{MarkdownDescription: "Whether Arcane has an inline SSH key stored.", Computed: true},
		},
	}
}

func (r *gitRepositoryResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = shared.ConfigureAPIClient(req, resp)
}

func (m *gitRepositoryModel) setRemote(remote client.GitRepository) {
	m.ID = shared.StringFromPointer(remote.Id)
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
	m.TokenWo = types.StringNull()
	m.SSHKeyWo = types.StringNull()
	m.SSHHostKeyVerification = shared.StringFromPointer(remote.SshHostKeyVerification)
	m.CommitAuthorName = shared.StringFromPointer(remote.CommitAuthorName)
	m.CommitAuthorEmail = shared.StringFromPointer(remote.CommitAuthorEmail)
	if m.SecretWoVersion.IsNull() || m.SecretWoVersion.IsUnknown() {
		m.SecretWoVersion = types.Int64Value(1)
	}
	m.HasToken = shared.BoolFromPointer(remote.HasToken)
	m.HasSSHKey = shared.BoolFromPointer(remote.HasSshKey)
}

func (r *gitRepositoryResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config gitRepositoryModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var body client.CreateGitRepositoryJSONRequestBody

	shared.SetStringIfKnown(&body.Name, plan.Name)

	shared.SetStringIfKnown(&body.Url, plan.URL)

	shared.SetStringIfKnown(&body.Description, plan.Description)

	shared.SetStringIfKnown(&body.Provider, plan.GitProvider)

	shared.SetBoolIfKnown(&body.Enabled, plan.Enabled)

	shared.SetStringIfKnown(&body.SshHostKeyVerification, plan.SSHHostKeyVerification)

	shared.SetStringIfKnown(&body.CommitAuthorName, plan.CommitAuthorName)
	shared.SetStringIfKnown(&body.CommitAuthorEmail, plan.CommitAuthorEmail)

	if _, err := prepareRequest(config, plan, gitRepositoryModel{}, true, &body); err != nil {
		resp.Diagnostics.AddError("Prepare Git Repository Request", err.Error())
		return
	}
	result, err := r.client.CreateGitRepositoryWithResponse(ctx, body)
	if err = shared.CheckAPIResponse("create Git Repository", result, err); err != nil {
		resp.Diagnostics.AddError("Create Git Repository", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success || result.JSON200.Data.Id == nil || *result.JSON200.Data.Id == "" {
		resp.Diagnostics.AddError("Create Git Repository", "Arcane did not return a successful response.")
		return
	}
	plan.setRemote(result.JSON200.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *gitRepositoryResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state gitRepositoryModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.client.GetGitRepositoryWithResponse(ctx, state.ID.ValueString())
	if err == nil && result.StatusCode() == http.StatusNotFound {
		resp.State.RemoveResource(ctx)
		return
	}
	if err = shared.CheckAPIResponse("read Git Repository", result, err); err != nil {
		resp.Diagnostics.AddError("Read Git Repository", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success || result.JSON200.Data.Id == nil || *result.JSON200.Data.Id == "" {
		resp.Diagnostics.AddError("Read Git Repository", "Arcane did not return a successful response.")
		return
	}
	state.setRemote(result.JSON200.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *gitRepositoryResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config gitRepositoryModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var body client.UpdateGitRepositoryJSONRequestBody
	changed := false
	// Non-nullable API fields use their zero value when a Terraform attribute is cleared.

	changed = shared.SetStringIfChanged(&body.Name, plan.Name, state.Name) || changed

	if !plan.URL.Equal(state.URL) && !plan.URL.IsUnknown() {
		changed = true
		shared.SetString(&body.Url, plan.URL.ValueString())
	}

	changed = shared.SetStringIfChanged(&body.Description, plan.Description, state.Description) || changed

	if !plan.GitProvider.Equal(state.GitProvider) && !plan.GitProvider.IsUnknown() {
		changed = true
		shared.SetString(&body.Provider, plan.GitProvider.ValueString())
	}

	changed = shared.SetBoolIfChanged(&body.Enabled, plan.Enabled, state.Enabled) || changed

	if !plan.SSHHostKeyVerification.Equal(state.SSHHostKeyVerification) && !plan.SSHHostKeyVerification.IsUnknown() {
		changed = true
		shared.SetString(&body.SshHostKeyVerification, plan.SSHHostKeyVerification.ValueString())
	}

	changed = shared.SetStringIfChanged(&body.CommitAuthorName, plan.CommitAuthorName, state.CommitAuthorName) || changed

	changed = shared.SetStringIfChanged(&body.CommitAuthorEmail, plan.CommitAuthorEmail, state.CommitAuthorEmail) || changed

	requestChanged, err := prepareRequest(config, plan, state, false, &body)
	if err != nil {
		resp.Diagnostics.AddError("Prepare Git Repository Request", err.Error())
		return
	}
	changed = changed || requestChanged

	if !changed {
		plan.ID = shared.UsePriorIfUnknown(plan.ID, state.ID)
		plan.Name = shared.UsePriorIfUnknown(plan.Name, state.Name)
		plan.URL = shared.UsePriorIfUnknown(plan.URL, state.URL)
		plan.Description = shared.UsePriorIfUnknown(plan.Description, state.Description)
		plan.GitProvider = shared.UsePriorIfUnknown(plan.GitProvider, state.GitProvider)
		plan.Enabled = shared.UsePriorIfUnknown(plan.Enabled, state.Enabled)
		plan.CredentialID = shared.UsePriorIfUnknown(plan.CredentialID, state.CredentialID)
		plan.AuthType = shared.UsePriorIfUnknown(plan.AuthType, state.AuthType)
		plan.Username = shared.UsePriorIfUnknown(plan.Username, state.Username)
		plan.TokenWo = shared.UsePriorIfUnknown(plan.TokenWo, state.TokenWo)
		plan.SSHKeyWo = shared.UsePriorIfUnknown(plan.SSHKeyWo, state.SSHKeyWo)
		plan.SSHHostKeyVerification = shared.UsePriorIfUnknown(plan.SSHHostKeyVerification, state.SSHHostKeyVerification)
		plan.CommitAuthorName = shared.UsePriorIfUnknown(plan.CommitAuthorName, state.CommitAuthorName)
		plan.CommitAuthorEmail = shared.UsePriorIfUnknown(plan.CommitAuthorEmail, state.CommitAuthorEmail)
		plan.SecretWoVersion = shared.UsePriorIfUnknown(plan.SecretWoVersion, state.SecretWoVersion)
		plan.HasToken = shared.UsePriorIfUnknown(plan.HasToken, state.HasToken)
		plan.HasSSHKey = shared.UsePriorIfUnknown(plan.HasSSHKey, state.HasSSHKey)

		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}
	result, err := r.client.UpdateGitRepositoryWithResponse(ctx, state.ID.ValueString(), body)
	if err = shared.CheckAPIResponse("update Git Repository", result, err); err != nil {
		resp.Diagnostics.AddError("Update Git Repository", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success || result.JSON200.Data.Id == nil || *result.JSON200.Data.Id == "" {
		resp.Diagnostics.AddError("Update Git Repository", "Arcane did not return a successful response.")
		return
	}
	plan.setRemote(result.JSON200.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *gitRepositoryResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state gitRepositoryModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	result, err := r.client.DeleteGitRepositoryWithResponse(ctx, state.ID.ValueString())
	if err == nil && result.StatusCode() == http.StatusNotFound {
		return
	}
	if err = shared.CheckAPIResponse("delete Git Repository", result, err); err != nil {
		resp.Diagnostics.AddError("Delete Git Repository", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success {
		resp.Diagnostics.AddError("Delete Git Repository", "Arcane did not confirm deletion.")
	}
}

func (r *gitRepositoryResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
