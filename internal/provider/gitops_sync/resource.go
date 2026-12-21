package gitops_sync

import (
	"context"
	"net/http"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

var (
	_ resource.Resource                = &gitOpsSyncResource{}
	_ resource.ResourceWithConfigure   = &gitOpsSyncResource{}
	_ resource.ResourceWithImportState = &gitOpsSyncResource{}
)

type gitOpsSyncResource struct {
	client *client.ClientWithResponses
}

type gitOpsSyncModel struct {
	ID                   types.String `tfsdk:"id"`
	EnvironmentID        types.String `tfsdk:"environment_id"`
	Name                 types.String `tfsdk:"name"`
	RepositoryID         types.String `tfsdk:"repository_id"`
	Branch               types.String `tfsdk:"branch"`
	Mode                 types.String `tfsdk:"mode"`
	TargetType           types.String `tfsdk:"target_type"`
	ComposePath          types.String `tfsdk:"compose_path"`
	ComposeOverridePath  types.String `tfsdk:"compose_override_path"`
	ProjectID            types.String `tfsdk:"project_id"`
	ProjectName          types.String `tfsdk:"project_name"`
	BackupDirectory      types.String `tfsdk:"backup_directory"`
	BackupPaths          types.List   `tfsdk:"backup_paths"`
	CommitMessage        types.String `tfsdk:"commit_message"`
	AutoSync             types.Bool   `tfsdk:"auto_sync"`
	SyncInterval         types.Int64  `tfsdk:"sync_interval"`
	SyncDirectory        types.Bool   `tfsdk:"sync_directory"`
	BackupOnSave         types.Bool   `tfsdk:"backup_on_save"`
	PullImageAfterSync   types.Bool   `tfsdk:"pull_image_after_sync"`
	RedeployPolicy       types.String `tfsdk:"redeploy_policy"`
	EnvContent           types.String `tfsdk:"env_content"`
	MaxSyncFiles         types.Int64  `tfsdk:"max_sync_files"`
	MaxSyncTotalSize     types.Int64  `tfsdk:"max_sync_total_size"`
	MaxSyncBinarySize    types.Int64  `tfsdk:"max_sync_binary_size"`
	PreDeployScriptPath  types.String `tfsdk:"pre_deploy_script_path"`
	PreDeployRunnerImage types.String `tfsdk:"pre_deploy_runner_image"`
	PreDeployEnv         types.String `tfsdk:"pre_deploy_env"`
	PreDeployExtraMounts types.String `tfsdk:"pre_deploy_extra_mounts"`
	PreDeployNetworkMode types.String `tfsdk:"pre_deploy_network_mode"`
	PreDeployTimeoutSec  types.Int64  `tfsdk:"pre_deploy_timeout_sec"`
	LastSyncStatus       types.String `tfsdk:"last_sync_status"`
	LastSyncCommit       types.String `tfsdk:"last_sync_commit"`
	LastSyncError        types.String `tfsdk:"last_sync_error"`
	BackupState          types.String `tfsdk:"backup_state"`
	BackupFailureReason  types.String `tfsdk:"backup_failure_reason"`
	BackupPending        types.Bool   `tfsdk:"backup_pending"`
}

func NewGitOpsSyncResource() resource.Resource {
	return &gitOpsSyncResource{}
}

func (r *gitOpsSyncResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_gitops_sync"
}

func (r *gitOpsSyncResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an Arcane GitOps sync in an environment. Creating or updating a sync can deploy a project or write to the Git repository, depending on its mode. Arcane can attempt an initial sync even when `auto_sync` is disabled. Check `last_sync_status` and `last_sync_error` for its result. Import using `environment_id/id`.",
		Attributes: map[string]schema.Attribute{
			"id":                      schema.StringAttribute{MarkdownDescription: "Arcane GitOps sync ID.", Computed: true},
			"environment_id":          schema.StringAttribute{MarkdownDescription: "ID of the environment containing the sync. Changing it replaces the sync.", Required: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
			"name":                    schema.StringAttribute{MarkdownDescription: "Display name of the sync.", Required: true},
			"repository_id":           schema.StringAttribute{MarkdownDescription: "ID of the Git repository to sync with.", Required: true},
			"branch":                  schema.StringAttribute{MarkdownDescription: "Git branch to sync.", Required: true},
			"mode":                    schema.StringAttribute{MarkdownDescription: "Sync direction, `deploy`, `backup`, or `bidirectional`. Changing it replaces the sync.", Optional: true, Computed: true, Default: stringdefault.StaticString("deploy"), PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIfConfigured()}},
			"target_type":             schema.StringAttribute{MarkdownDescription: "Target type, `project` or `swarm_stack`. Swarm stacks support deploy mode only. Changing it replaces the sync.", Optional: true, Computed: true, Default: stringdefault.StaticString("project"), PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIfConfigured()}},
			"compose_path":            schema.StringAttribute{MarkdownDescription: "Compose file path in the repository. Required for deploy mode and set by Arcane for backup and bidirectional modes.", Optional: true, Computed: true},
			"compose_override_path":   schema.StringAttribute{MarkdownDescription: "Repository path of a Compose override file. An empty value enables automatic detection.", Optional: true, Computed: true},
			"project_id":              schema.StringAttribute{MarkdownDescription: "Existing project to back up or adopt. Required for backup and bidirectional modes. Changing it replaces the sync.", Optional: true, Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIfConfigured()}},
			"project_name":            schema.StringAttribute{MarkdownDescription: "Name of the project or stack to deploy. Arcane derives it when omitted.", Optional: true, Computed: true},
			"backup_directory":        schema.StringAttribute{MarkdownDescription: "Repository directory for project files in backup and bidirectional modes. Changing it replaces the sync.", Optional: true, Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIfConfigured()}},
			"backup_paths":            schema.ListAttribute{MarkdownDescription: "Project-relative files and directories to include in a backup or bidirectional sync.", ElementType: types.StringType, Optional: true, Computed: true},
			"commit_message":          schema.StringAttribute{MarkdownDescription: "Commit subject for backup and bidirectional modes. Supports `{project}` and `{user}`.", Optional: true, Computed: true},
			"auto_sync":               schema.BoolAttribute{MarkdownDescription: "Run the sync automatically at the configured interval.", Optional: true, Computed: true},
			"sync_interval":           schema.Int64Attribute{MarkdownDescription: "Minutes between automatic syncs.", Optional: true, Computed: true},
			"sync_directory":          schema.BoolAttribute{MarkdownDescription: "Copy the Compose file's directory along with its files.", Optional: true, Computed: true},
			"backup_on_save":          schema.BoolAttribute{MarkdownDescription: "Push changes when project files are saved in Arcane. Applies to backup and bidirectional modes.", Optional: true, Computed: true},
			"pull_image_after_sync":   schema.BoolAttribute{MarkdownDescription: "Pull project images after a sync that changed files when no redeploy follows.", Optional: true, Computed: true},
			"redeploy_policy":         schema.StringAttribute{MarkdownDescription: "Redeploy policy, `running`, `always`, or `never`.", Optional: true, Computed: true},
			"env_content":             schema.StringAttribute{MarkdownDescription: "Environment variables merged over the repository's .env on deploy. Stored in Terraform state.", Sensitive: true, Optional: true, Computed: true},
			"max_sync_files":          schema.Int64Attribute{MarkdownDescription: "Maximum number of files copied by a directory sync or backup. Zero means unlimited.", Optional: true, Computed: true},
			"max_sync_total_size":     schema.Int64Attribute{MarkdownDescription: "Maximum total bytes copied by a directory sync or backup. Zero means unlimited.", Optional: true, Computed: true},
			"max_sync_binary_size":    schema.Int64Attribute{MarkdownDescription: "Maximum binary file size in bytes. Zero means unlimited.", Optional: true, Computed: true},
			"pre_deploy_script_path":  schema.StringAttribute{MarkdownDescription: "Project-relative pre-deploy script path. Requires lifecycle support and directory sync.", Optional: true, Computed: true},
			"pre_deploy_runner_image": schema.StringAttribute{MarkdownDescription: "Image for the pre-deploy runner. An empty value uses Arcane's default.", Optional: true, Computed: true},
			"pre_deploy_env":          schema.StringAttribute{MarkdownDescription: "Environment variables for the pre-deploy script. Stored in Terraform state.", Sensitive: true, Optional: true, Computed: true},
			"pre_deploy_extra_mounts": schema.StringAttribute{MarkdownDescription: "Extra pre-deploy runner bind mounts, one absolute source:target[:ro|rw] per line.", Optional: true, Computed: true},
			"pre_deploy_network_mode": schema.StringAttribute{MarkdownDescription: "Pre-deploy runner network mode, such as `none`, `bridge`, or `host`.", Optional: true, Computed: true},
			"pre_deploy_timeout_sec":  schema.Int64Attribute{MarkdownDescription: "Pre-deploy script timeout in seconds.", Optional: true, Computed: true},
			"last_sync_status":        schema.StringAttribute{MarkdownDescription: "Status of the last sync.", Computed: true},
			"last_sync_commit":        schema.StringAttribute{MarkdownDescription: "Commit of the last sync.", Computed: true},
			"last_sync_error":         schema.StringAttribute{MarkdownDescription: "Error reported for the last sync, if any.", Sensitive: true, Computed: true},
			"backup_state":            schema.StringAttribute{MarkdownDescription: "Current Git backup state.", Computed: true},
			"backup_failure_reason":   schema.StringAttribute{MarkdownDescription: "Reason for the most recent backup failure, if any.", Sensitive: true, Computed: true},
			"backup_pending":          schema.BoolAttribute{MarkdownDescription: "Whether a Git backup is pending.", Computed: true},
		},
	}
}

func (r *gitOpsSyncResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = shared.ConfigureAPIClient(req, resp)
}

func (m *gitOpsSyncModel) setRemote(remote client.GitOpsSync) {
	m.ID = shared.StringFromPointer(remote.Id)
	m.EnvironmentID = shared.StringFromPointer(remote.EnvironmentId)
	m.Name = shared.StringFromPointer(remote.Name)
	m.RepositoryID = shared.StringFromPointer(remote.RepositoryId)
	m.Branch = shared.StringFromPointer(remote.Branch)
	m.Mode = shared.StringFromPointer(remote.Mode)
	m.TargetType = shared.StringFromPointer(remote.TargetType)
	m.ComposePath = shared.StringFromPointer(remote.ComposePath)
	m.ComposeOverridePath = shared.StringFromPointer(remote.ComposeOverridePath)
	m.ProjectID = shared.NullStringFromPointer(remote.ProjectId)
	m.ProjectName = shared.StringFromPointer(remote.ProjectName)
	m.BackupDirectory = shared.StringFromPointer(remote.BackupDirectory)
	m.BackupPaths = shared.StringListValue(remote.BackupPaths.GetOrEmpty())
	m.CommitMessage = shared.StringFromPointer(remote.CommitMessage)
	m.AutoSync = shared.BoolFromPointer(remote.AutoSync)
	m.SyncInterval = shared.Int64FromPointer(remote.SyncInterval)
	m.SyncDirectory = shared.BoolFromPointer(remote.SyncDirectory)
	m.BackupOnSave = shared.BoolFromPointer(remote.BackupOnSave)
	m.PullImageAfterSync = shared.BoolFromPointer(remote.PullImageAfterSync)
	m.RedeployPolicy = shared.StringFromPointer(remote.RedeployPolicy)
	if remote.EnvContent != nil {
		m.EnvContent = types.StringValue(string(*remote.EnvContent))
	} else if m.EnvContent.IsNull() || m.EnvContent.IsUnknown() {
		m.EnvContent = types.StringValue("")
	}
	m.MaxSyncFiles = shared.Int64FromPointer(remote.MaxSyncFiles)
	m.MaxSyncTotalSize = shared.Int64FromPointer(remote.MaxSyncTotalSize)
	m.MaxSyncBinarySize = shared.Int64FromPointer(remote.MaxSyncBinarySize)
	m.PreDeployScriptPath = shared.StringFromPointer(remote.PreDeployScriptPath)
	m.PreDeployRunnerImage = shared.StringFromPointer(remote.PreDeployRunnerImage)
	if remote.PreDeployEnv != nil {
		m.PreDeployEnv = types.StringValue(string(*remote.PreDeployEnv))
	} else if m.PreDeployEnv.IsNull() || m.PreDeployEnv.IsUnknown() {
		m.PreDeployEnv = types.StringValue("")
	}
	m.PreDeployExtraMounts = shared.StringFromPointer(remote.PreDeployExtraMounts)
	m.PreDeployNetworkMode = shared.StringFromPointer(remote.PreDeployNetworkMode)
	m.PreDeployTimeoutSec = shared.Int64FromPointer(remote.PreDeployTimeoutSec)
	m.LastSyncStatus = shared.StringFromPointer(remote.LastSyncStatus)
	m.LastSyncCommit = shared.StringFromPointer(remote.LastSyncCommit)
	m.LastSyncError = shared.StringFromPointer(remote.LastSyncError)
	m.BackupState = shared.StringFromPointer(remote.BackupState)
	m.BackupFailureReason = shared.StringFromPointer(remote.BackupFailureReason)
	m.BackupPending = shared.BoolFromPointer(remote.BackupPending)
}

// Keep known planned values when the API omits or changes sensitive fields.
func (m *gitOpsSyncModel) setRemoteAfterApply(remote client.GitOpsSync) {
	envContent, preDeployEnv := m.EnvContent, m.PreDeployEnv
	m.setRemote(remote)
	if !envContent.IsUnknown() {
		m.EnvContent = envContent
	}
	if !preDeployEnv.IsUnknown() {
		m.PreDeployEnv = preDeployEnv
	}
}

func (r *gitOpsSyncResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config gitOpsSyncModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var body client.CreateGitOpsSyncJSONRequestBody

	shared.SetStringIfKnown(&body.Name, plan.Name)

	shared.SetStringIfKnown(&body.RepositoryId, plan.RepositoryID)

	shared.SetStringIfKnown(&body.Branch, plan.Branch)
	shared.SetStringIfKnown(&body.Mode, plan.Mode)
	shared.SetStringIfKnown(&body.TargetType, plan.TargetType)
	shared.SetStringIfKnown(&body.ComposePath, plan.ComposePath)
	shared.SetStringIfKnown(&body.ComposeOverridePath, plan.ComposeOverridePath)

	shared.SetStringIfKnown(&body.ProjectId, plan.ProjectID)

	shared.SetStringIfKnown(&body.ProjectName, plan.ProjectName)
	shared.SetStringIfKnown(&body.BackupDirectory, plan.BackupDirectory)

	if !plan.BackupPaths.IsNull() && !plan.BackupPaths.IsUnknown() {

		var values []string
		resp.Diagnostics.Append(plan.BackupPaths.ElementsAs(ctx, &values, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
		body.BackupPaths.Set(values)
	}

	shared.SetStringIfKnown(&body.CommitMessage, plan.CommitMessage)
	shared.SetBoolIfKnown(&body.AutoSync, plan.AutoSync)
	shared.SetInt64IfKnown(&body.SyncInterval, plan.SyncInterval)
	shared.SetBoolIfKnown(&body.SyncDirectory, plan.SyncDirectory)
	shared.SetBoolIfKnown(&body.BackupOnSave, plan.BackupOnSave)
	shared.SetBoolIfKnown(&body.PullImageAfterSync, plan.PullImageAfterSync)
	shared.SetStringIfKnown(&body.RedeployPolicy, plan.RedeployPolicy)
	shared.SetStringIfKnown(&body.EnvContent, plan.EnvContent)
	shared.SetInt64IfKnown(&body.MaxSyncFiles, plan.MaxSyncFiles)
	shared.SetInt64IfKnown(&body.MaxSyncTotalSize, plan.MaxSyncTotalSize)
	shared.SetInt64IfKnown(&body.MaxSyncBinarySize, plan.MaxSyncBinarySize)
	shared.SetStringIfKnown(&body.PreDeployScriptPath, plan.PreDeployScriptPath)
	shared.SetStringIfKnown(&body.PreDeployRunnerImage, plan.PreDeployRunnerImage)
	shared.SetStringIfKnown(&body.PreDeployEnv, plan.PreDeployEnv)
	shared.SetStringIfKnown(&body.PreDeployExtraMounts, plan.PreDeployExtraMounts)
	shared.SetStringIfKnown(&body.PreDeployNetworkMode, plan.PreDeployNetworkMode)
	shared.SetInt64IfKnown(&body.PreDeployTimeoutSec, plan.PreDeployTimeoutSec)

	if err := validateSync(config, plan); err != nil {
		resp.Diagnostics.AddError("Prepare GitOps Sync Request", err.Error())
		return
	}
	result, err := r.client.CreateGitOpsSyncWithResponse(ctx, plan.EnvironmentID.ValueString(), body)
	if err = shared.CheckAPIResponse("create GitOps Sync", result, err); err != nil {
		resp.Diagnostics.AddError("Create GitOps Sync", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success || result.JSON200.Data.Id == nil || *result.JSON200.Data.Id == "" || result.JSON200.Data.EnvironmentId == nil || *result.JSON200.Data.EnvironmentId == "" {
		resp.Diagnostics.AddError("Create GitOps Sync", "Arcane did not return a successful response.")
		return
	}
	plan.setRemoteAfterApply(result.JSON200.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *gitOpsSyncResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state gitOpsSyncModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.client.GetGitOpsSyncWithResponse(ctx, state.EnvironmentID.ValueString(), state.ID.ValueString())
	if err == nil && result.StatusCode() == http.StatusNotFound {
		resp.State.RemoveResource(ctx)
		return
	}
	if err = shared.CheckAPIResponse("read GitOps Sync", result, err); err != nil {
		resp.Diagnostics.AddError("Read GitOps Sync", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success || result.JSON200.Data.Id == nil || *result.JSON200.Data.Id == "" || result.JSON200.Data.EnvironmentId == nil || *result.JSON200.Data.EnvironmentId == "" {
		resp.Diagnostics.AddError("Read GitOps Sync", "Arcane did not return a successful response.")
		return
	}
	state.setRemote(result.JSON200.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *gitOpsSyncResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config gitOpsSyncModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var body client.UpdateGitOpsSyncJSONRequestBody
	changed := false
	// Non-nullable API fields use their zero value when a Terraform attribute is cleared.

	changed = shared.SetStringIfChanged(&body.Name, plan.Name, state.Name) || changed

	if !plan.RepositoryID.Equal(state.RepositoryID) && !plan.RepositoryID.IsUnknown() {
		changed = true
		shared.SetString(&body.RepositoryId, plan.RepositoryID.ValueString())
	}

	changed = shared.SetStringIfChanged(&body.Branch, plan.Branch, state.Branch) || changed

	changed = shared.SetStringIfChanged(&body.ComposePath, plan.ComposePath, state.ComposePath) || changed

	changed = shared.SetStringIfChanged(&body.ComposeOverridePath, plan.ComposeOverridePath, state.ComposeOverridePath) || changed

	changed = shared.SetStringIfChanged(&body.ProjectName, plan.ProjectName, state.ProjectName) || changed

	if !plan.BackupPaths.Equal(state.BackupPaths) && !plan.BackupPaths.IsUnknown() {
		changed = true

		if plan.BackupPaths.IsNull() {
			body.BackupPaths.SetNull()
		} else {
			var values []string
			resp.Diagnostics.Append(plan.BackupPaths.ElementsAs(ctx, &values, false)...)
			if resp.Diagnostics.HasError() {
				return
			}
			body.BackupPaths.Set(values)
		}
	}

	changed = shared.SetStringIfChanged(&body.CommitMessage, plan.CommitMessage, state.CommitMessage) || changed

	changed = shared.SetBoolIfChanged(&body.AutoSync, plan.AutoSync, state.AutoSync) || changed

	changed = shared.SetInt64IfChanged(&body.SyncInterval, plan.SyncInterval, state.SyncInterval) || changed

	changed = shared.SetBoolIfChanged(&body.SyncDirectory, plan.SyncDirectory, state.SyncDirectory) || changed

	changed = shared.SetBoolIfChanged(&body.BackupOnSave, plan.BackupOnSave, state.BackupOnSave) || changed

	changed = shared.SetBoolIfChanged(&body.PullImageAfterSync, plan.PullImageAfterSync, state.PullImageAfterSync) || changed

	changed = shared.SetStringIfChanged(&body.RedeployPolicy, plan.RedeployPolicy, state.RedeployPolicy) || changed

	changed = shared.SetStringIfChanged(&body.EnvContent, plan.EnvContent, state.EnvContent) || changed

	changed = shared.SetInt64IfChanged(&body.MaxSyncFiles, plan.MaxSyncFiles, state.MaxSyncFiles) || changed

	changed = shared.SetInt64IfChanged(&body.MaxSyncTotalSize, plan.MaxSyncTotalSize, state.MaxSyncTotalSize) || changed

	changed = shared.SetInt64IfChanged(&body.MaxSyncBinarySize, plan.MaxSyncBinarySize, state.MaxSyncBinarySize) || changed

	changed = shared.SetStringIfChanged(&body.PreDeployScriptPath, plan.PreDeployScriptPath, state.PreDeployScriptPath) || changed

	changed = shared.SetStringIfChanged(&body.PreDeployRunnerImage, plan.PreDeployRunnerImage, state.PreDeployRunnerImage) || changed

	changed = shared.SetStringIfChanged(&body.PreDeployEnv, plan.PreDeployEnv, state.PreDeployEnv) || changed

	changed = shared.SetStringIfChanged(&body.PreDeployExtraMounts, plan.PreDeployExtraMounts, state.PreDeployExtraMounts) || changed

	changed = shared.SetStringIfChanged(&body.PreDeployNetworkMode, plan.PreDeployNetworkMode, state.PreDeployNetworkMode) || changed

	changed = shared.SetInt64IfChanged(&body.PreDeployTimeoutSec, plan.PreDeployTimeoutSec, state.PreDeployTimeoutSec) || changed

	if err := validateSync(config, plan); err != nil {
		resp.Diagnostics.AddError("Prepare GitOps Sync Request", err.Error())
		return
	}

	if !changed {
		plan.ID = shared.UsePriorIfUnknown(plan.ID, state.ID)
		plan.EnvironmentID = shared.UsePriorIfUnknown(plan.EnvironmentID, state.EnvironmentID)
		plan.Name = shared.UsePriorIfUnknown(plan.Name, state.Name)
		plan.RepositoryID = shared.UsePriorIfUnknown(plan.RepositoryID, state.RepositoryID)
		plan.Branch = shared.UsePriorIfUnknown(plan.Branch, state.Branch)
		plan.Mode = shared.UsePriorIfUnknown(plan.Mode, state.Mode)
		plan.TargetType = shared.UsePriorIfUnknown(plan.TargetType, state.TargetType)
		plan.ComposePath = shared.UsePriorIfUnknown(plan.ComposePath, state.ComposePath)
		plan.ComposeOverridePath = shared.UsePriorIfUnknown(plan.ComposeOverridePath, state.ComposeOverridePath)
		plan.ProjectID = shared.UsePriorIfUnknown(plan.ProjectID, state.ProjectID)
		plan.ProjectName = shared.UsePriorIfUnknown(plan.ProjectName, state.ProjectName)
		plan.BackupDirectory = shared.UsePriorIfUnknown(plan.BackupDirectory, state.BackupDirectory)
		plan.BackupPaths = shared.UsePriorIfUnknown(plan.BackupPaths, state.BackupPaths)
		plan.CommitMessage = shared.UsePriorIfUnknown(plan.CommitMessage, state.CommitMessage)
		plan.AutoSync = shared.UsePriorIfUnknown(plan.AutoSync, state.AutoSync)
		plan.SyncInterval = shared.UsePriorIfUnknown(plan.SyncInterval, state.SyncInterval)
		plan.SyncDirectory = shared.UsePriorIfUnknown(plan.SyncDirectory, state.SyncDirectory)
		plan.BackupOnSave = shared.UsePriorIfUnknown(plan.BackupOnSave, state.BackupOnSave)
		plan.PullImageAfterSync = shared.UsePriorIfUnknown(plan.PullImageAfterSync, state.PullImageAfterSync)
		plan.RedeployPolicy = shared.UsePriorIfUnknown(plan.RedeployPolicy, state.RedeployPolicy)
		plan.EnvContent = shared.UsePriorIfUnknown(plan.EnvContent, state.EnvContent)
		plan.MaxSyncFiles = shared.UsePriorIfUnknown(plan.MaxSyncFiles, state.MaxSyncFiles)
		plan.MaxSyncTotalSize = shared.UsePriorIfUnknown(plan.MaxSyncTotalSize, state.MaxSyncTotalSize)
		plan.MaxSyncBinarySize = shared.UsePriorIfUnknown(plan.MaxSyncBinarySize, state.MaxSyncBinarySize)
		plan.PreDeployScriptPath = shared.UsePriorIfUnknown(plan.PreDeployScriptPath, state.PreDeployScriptPath)
		plan.PreDeployRunnerImage = shared.UsePriorIfUnknown(plan.PreDeployRunnerImage, state.PreDeployRunnerImage)
		plan.PreDeployEnv = shared.UsePriorIfUnknown(plan.PreDeployEnv, state.PreDeployEnv)
		plan.PreDeployExtraMounts = shared.UsePriorIfUnknown(plan.PreDeployExtraMounts, state.PreDeployExtraMounts)
		plan.PreDeployNetworkMode = shared.UsePriorIfUnknown(plan.PreDeployNetworkMode, state.PreDeployNetworkMode)
		plan.PreDeployTimeoutSec = shared.UsePriorIfUnknown(plan.PreDeployTimeoutSec, state.PreDeployTimeoutSec)
		plan.LastSyncStatus = shared.UsePriorIfUnknown(plan.LastSyncStatus, state.LastSyncStatus)
		plan.LastSyncCommit = shared.UsePriorIfUnknown(plan.LastSyncCommit, state.LastSyncCommit)
		plan.LastSyncError = shared.UsePriorIfUnknown(plan.LastSyncError, state.LastSyncError)
		plan.BackupState = shared.UsePriorIfUnknown(plan.BackupState, state.BackupState)
		plan.BackupFailureReason = shared.UsePriorIfUnknown(plan.BackupFailureReason, state.BackupFailureReason)
		plan.BackupPending = shared.UsePriorIfUnknown(plan.BackupPending, state.BackupPending)

		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}
	result, err := r.client.UpdateGitOpsSyncWithResponse(ctx, state.EnvironmentID.ValueString(), state.ID.ValueString(), body)
	if err = shared.CheckAPIResponse("update GitOps Sync", result, err); err != nil {
		resp.Diagnostics.AddError("Update GitOps Sync", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success || result.JSON200.Data.Id == nil || *result.JSON200.Data.Id == "" || result.JSON200.Data.EnvironmentId == nil || *result.JSON200.Data.EnvironmentId == "" {
		resp.Diagnostics.AddError("Update GitOps Sync", "Arcane did not return a successful response.")
		return
	}
	plan.setRemoteAfterApply(result.JSON200.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *gitOpsSyncResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state gitOpsSyncModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	result, err := r.client.DeleteGitOpsSyncWithResponse(ctx, state.EnvironmentID.ValueString(), state.ID.ValueString(), nil)
	if err == nil && result.StatusCode() == http.StatusNotFound {
		return
	}
	if err = shared.CheckAPIResponse("delete GitOps Sync", result, err); err != nil {
		resp.Diagnostics.AddError("Delete GitOps Sync", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success {
		resp.Diagnostics.AddError("Delete GitOps Sync", "Arcane did not confirm deletion.")
	}
}

func (r *gitOpsSyncResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	scope, id, ok := strings.Cut(req.ID, "/")
	if !ok || scope == "" || id == "" || strings.Contains(id, "/") {
		resp.Diagnostics.AddError("Invalid Import ID", "Use the format environment_id/id.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("environment_id"), scope)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
}
