package git_credential

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

var (
	_ resource.Resource                = &gitCredentialResource{}
	_ resource.ResourceWithConfigure   = &gitCredentialResource{}
	_ resource.ResourceWithImportState = &gitCredentialResource{}
)

type gitCredentialResource struct {
	client *client.ClientWithResponses
}

type gitCredentialModel struct {
	ID                 types.String `tfsdk:"id"`
	Name               types.String `tfsdk:"name"`
	Host               types.String `tfsdk:"host"`
	AuthType           types.String `tfsdk:"auth_type"`
	UsernameWo         types.String `tfsdk:"username_wo"`
	TokenWo            types.String `tfsdk:"token_wo"`
	SSHKeyWo           types.String `tfsdk:"ssh_key_wo"`
	SSHKeyPassphraseWo types.String `tfsdk:"ssh_key_passphrase_wo"`
	SecretWoVersion    types.Int64  `tfsdk:"secret_wo_version"`
}

func NewGitCredentialResource() resource.Resource {
	return &gitCredentialResource{}
}

func (r *gitCredentialResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_git_credential"
}

func (r *gitCredentialResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Git credential shared by repositories on the same host. Requires Terraform 1.11 or later for write-only inputs.\n\nChange `secret_wo_version` to rotate the secret or HTTP username. To change the host or authentication type of a credential in use, create a credential with a different name, relink its repositories, then remove the old credential.",
		Attributes: map[string]schema.Attribute{
			"id":                    schema.StringAttribute{MarkdownDescription: "Arcane credential ID.", Computed: true},
			"name":                  schema.StringAttribute{MarkdownDescription: "Unique credential name.", Required: true},
			"host":                  schema.StringAttribute{MarkdownDescription: "Exact Git host, optionally including a port, without a scheme or path. Changing it replaces the credential.", Required: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
			"auth_type":             schema.StringAttribute{MarkdownDescription: "Authentication type, either `http` or `ssh`. Changing it replaces the credential.", Required: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
			"username_wo":           schema.StringAttribute{MarkdownDescription: "HTTP username. Change `secret_wo_version` to update it.", Optional: true, Sensitive: true, WriteOnly: true},
			"token_wo":              schema.StringAttribute{MarkdownDescription: "HTTP token or password. Write-only. Required when creating or rotating HTTP credentials.", Optional: true, Sensitive: true, WriteOnly: true},
			"ssh_key_wo":            schema.StringAttribute{MarkdownDescription: "SSH private key. Write-only. Required when creating or rotating SSH credentials.", Optional: true, Sensitive: true, WriteOnly: true},
			"ssh_key_passphrase_wo": schema.StringAttribute{MarkdownDescription: "Optional SSH private key passphrase. Change `secret_wo_version` to update it.", Optional: true, Sensitive: true, WriteOnly: true},
			"secret_wo_version":     schema.Int64Attribute{MarkdownDescription: "Version of the write-only inputs. Change this value to rotate the credential.", Optional: true, Computed: true, Default: int64default.StaticInt64(1)},
		},
	}
}

func (r *gitCredentialResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = shared.ConfigureAPIClient(req, resp)
}

func (m *gitCredentialModel) setRemote(remote client.GitCredential) {
	m.ID = types.StringValue(string(remote.Id))
	m.Name = types.StringValue(string(remote.Name))
	m.Host = types.StringValue(string(remote.Host))
	m.AuthType = types.StringValue(string(remote.AuthType))
	m.UsernameWo = types.StringNull()
	m.TokenWo = types.StringNull()
	m.SSHKeyWo = types.StringNull()
	m.SSHKeyPassphraseWo = types.StringNull()
	if m.SecretWoVersion.IsNull() || m.SecretWoVersion.IsUnknown() {
		m.SecretWoVersion = types.Int64Value(1)
	}
}

func (r *gitCredentialResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config gitCredentialModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var body client.CreateGitCredentialJSONRequestBody

	shared.SetStringIfKnown(&body.Name, plan.Name)
	shared.SetStringIfKnown(&body.Host, plan.Host)
	shared.SetStringIfKnown(&body.AuthType, plan.AuthType)

	if _, err := prepareRequest(config, plan, gitCredentialModel{}, true, &body); err != nil {
		resp.Diagnostics.AddError("Prepare Git Credential Request", err.Error())
		return
	}
	result, err := r.client.CreateGitCredentialWithResponse(ctx, body)
	if err = shared.CheckAPIResponse("create Git Credential", result, err); err != nil {
		resp.Diagnostics.AddError("Create Git Credential", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success || result.JSON200.Data.Id == "" {
		resp.Diagnostics.AddError("Create Git Credential", "Arcane did not return a successful response.")
		return
	}
	plan.setRemote(result.JSON200.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *gitCredentialResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state gitCredentialModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.client.ListGitCredentialsWithResponse(ctx)
	if err = shared.CheckAPIResponse("list Git Credential", result, err); err != nil {
		resp.Diagnostics.AddError("Read Git Credential", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success {
		resp.Diagnostics.AddError("Read Git Credential", "Arcane did not return a successful list response.")
		return
	}
	for _, item := range result.JSON200.Data.GetOrEmpty() {
		if item.Id == state.ID.ValueString() {
			state.setRemote(item)
			resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
			return
		}
	}
	resp.State.RemoveResource(ctx)
}

func (r *gitCredentialResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config gitCredentialModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var body client.UpdateGitCredentialJSONRequestBody
	changed := false
	// Non-nullable API fields use their zero value when a Terraform attribute is cleared.

	changed = shared.SetStringIfChanged(&body.Name, plan.Name, state.Name) || changed

	requestChanged, err := prepareRequest(config, plan, state, false, &body)
	if err != nil {
		resp.Diagnostics.AddError("Prepare Git Credential Request", err.Error())
		return
	}
	changed = changed || requestChanged

	if !changed {
		plan.ID = shared.UsePriorIfUnknown(plan.ID, state.ID)
		plan.Name = shared.UsePriorIfUnknown(plan.Name, state.Name)
		plan.Host = shared.UsePriorIfUnknown(plan.Host, state.Host)
		plan.AuthType = shared.UsePriorIfUnknown(plan.AuthType, state.AuthType)
		plan.UsernameWo = shared.UsePriorIfUnknown(plan.UsernameWo, state.UsernameWo)
		plan.TokenWo = shared.UsePriorIfUnknown(plan.TokenWo, state.TokenWo)
		plan.SSHKeyWo = shared.UsePriorIfUnknown(plan.SSHKeyWo, state.SSHKeyWo)
		plan.SSHKeyPassphraseWo = shared.UsePriorIfUnknown(plan.SSHKeyPassphraseWo, state.SSHKeyPassphraseWo)
		plan.SecretWoVersion = shared.UsePriorIfUnknown(plan.SecretWoVersion, state.SecretWoVersion)

		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}
	result, err := r.client.UpdateGitCredentialWithResponse(ctx, state.ID.ValueString(), body)
	if err = shared.CheckAPIResponse("update Git Credential", result, err); err != nil {
		resp.Diagnostics.AddError("Update Git Credential", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success || result.JSON200.Data.Id == "" {
		resp.Diagnostics.AddError("Update Git Credential", "Arcane did not return a successful response.")
		return
	}
	plan.setRemote(result.JSON200.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *gitCredentialResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state gitCredentialModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	result, err := r.client.DeleteGitCredentialWithResponse(ctx, state.ID.ValueString())
	if err == nil && result.StatusCode() == http.StatusNotFound {
		return
	}
	if err = shared.CheckAPIResponse("delete Git Credential", result, err); err != nil {
		resp.Diagnostics.AddError("Delete Git Credential", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success {
		resp.Diagnostics.AddError("Delete Git Credential", "Arcane did not confirm deletion.")
	}
}

func (r *gitCredentialResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
