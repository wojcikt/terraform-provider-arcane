package gitops_sync

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

var (
	_ datasource.DataSource              = &gitOpsSyncDataSource{}
	_ datasource.DataSourceWithConfigure = &gitOpsSyncDataSource{}
)

type gitOpsSyncDataSource struct {
	client *client.ClientWithResponses
}

type gitOpsSyncDataSourceModel struct {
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

func NewGitOpsSyncDataSource() datasource.DataSource {
	return &gitOpsSyncDataSource{}
}

func (d *gitOpsSyncDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_gitops_sync"
}

func (d *gitOpsSyncDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up an Arcane GitOps sync by environment ID and sync ID.",
		Attributes: map[string]schema.Attribute{
			"id":                      schema.StringAttribute{MarkdownDescription: "Arcane GitOps sync ID.", Required: true},
			"environment_id":          schema.StringAttribute{MarkdownDescription: "ID of the environment containing the sync.", Required: true},
			"name":                    schema.StringAttribute{MarkdownDescription: "Sync display name.", Computed: true},
			"repository_id":           schema.StringAttribute{MarkdownDescription: "ID of the Git repository.", Computed: true},
			"branch":                  schema.StringAttribute{MarkdownDescription: "Git branch to sync.", Computed: true},
			"mode":                    schema.StringAttribute{MarkdownDescription: "Sync direction.", Computed: true},
			"target_type":             schema.StringAttribute{MarkdownDescription: "Target type, `project` or `swarm_stack`.", Computed: true},
			"compose_path":            schema.StringAttribute{MarkdownDescription: "Compose file path in the repository.", Computed: true},
			"compose_override_path":   schema.StringAttribute{MarkdownDescription: "Compose override file path.", Computed: true},
			"project_id":              schema.StringAttribute{MarkdownDescription: "ID of the associated project, if any.", Computed: true},
			"project_name":            schema.StringAttribute{MarkdownDescription: "Name of the project or stack.", Computed: true},
			"backup_directory":        schema.StringAttribute{MarkdownDescription: "Repository directory for backed up project files.", Computed: true},
			"backup_paths":            schema.ListAttribute{MarkdownDescription: "Project-relative files and directories included in a backup.", ElementType: types.StringType, Computed: true},
			"commit_message":          schema.StringAttribute{MarkdownDescription: "Commit subject for backup and bidirectional modes.", Computed: true},
			"auto_sync":               schema.BoolAttribute{MarkdownDescription: "Whether the sync runs automatically.", Computed: true},
			"sync_interval":           schema.Int64Attribute{MarkdownDescription: "Minutes between automatic syncs.", Computed: true},
			"sync_directory":          schema.BoolAttribute{MarkdownDescription: "Whether the Compose file's directory is copied.", Computed: true},
			"backup_on_save":          schema.BoolAttribute{MarkdownDescription: "Whether project changes are pushed on save.", Computed: true},
			"pull_image_after_sync":   schema.BoolAttribute{MarkdownDescription: "Whether images are pulled after a sync that changed files.", Computed: true},
			"redeploy_policy":         schema.StringAttribute{MarkdownDescription: "Redeploy policy.", Computed: true},
			"env_content":             schema.StringAttribute{MarkdownDescription: "Environment variables merged over the repository's .env. Stored in Terraform state.", Sensitive: true, Computed: true},
			"max_sync_files":          schema.Int64Attribute{MarkdownDescription: "Maximum number of files copied, or zero for unlimited.", Computed: true},
			"max_sync_total_size":     schema.Int64Attribute{MarkdownDescription: "Maximum total bytes copied, or zero for unlimited.", Computed: true},
			"max_sync_binary_size":    schema.Int64Attribute{MarkdownDescription: "Maximum binary file size in bytes, or zero for unlimited.", Computed: true},
			"pre_deploy_script_path":  schema.StringAttribute{MarkdownDescription: "Project-relative pre-deploy script path.", Computed: true},
			"pre_deploy_runner_image": schema.StringAttribute{MarkdownDescription: "Image for the pre-deploy runner.", Computed: true},
			"pre_deploy_env":          schema.StringAttribute{MarkdownDescription: "Pre-deploy script environment variables. Stored in Terraform state.", Sensitive: true, Computed: true},
			"pre_deploy_extra_mounts": schema.StringAttribute{MarkdownDescription: "Extra pre-deploy runner bind mounts.", Computed: true},
			"pre_deploy_network_mode": schema.StringAttribute{MarkdownDescription: "Pre-deploy runner network mode.", Computed: true},
			"pre_deploy_timeout_sec":  schema.Int64Attribute{MarkdownDescription: "Pre-deploy script timeout in seconds.", Computed: true},
			"last_sync_status":        schema.StringAttribute{MarkdownDescription: "Status of the last sync.", Computed: true},
			"last_sync_commit":        schema.StringAttribute{MarkdownDescription: "Commit of the last sync.", Computed: true},
			"last_sync_error":         schema.StringAttribute{MarkdownDescription: "Error reported for the last sync, if any.", Sensitive: true, Computed: true},
			"backup_state":            schema.StringAttribute{MarkdownDescription: "Current Git backup state.", Computed: true},
			"backup_failure_reason":   schema.StringAttribute{MarkdownDescription: "Reason for the most recent backup failure, if any.", Sensitive: true, Computed: true},
			"backup_pending":          schema.BoolAttribute{MarkdownDescription: "Whether a Git backup is pending.", Computed: true},
		},
	}
}

func (d *gitOpsSyncDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = shared.ConfigureDataSourceClient(req, resp)
}

func (m *gitOpsSyncDataSourceModel) setRemote(remote client.GitOpsSync) {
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
	m.EnvContent = shared.StringFromPointer(remote.EnvContent)
	m.MaxSyncFiles = shared.Int64FromPointer(remote.MaxSyncFiles)
	m.MaxSyncTotalSize = shared.Int64FromPointer(remote.MaxSyncTotalSize)
	m.MaxSyncBinarySize = shared.Int64FromPointer(remote.MaxSyncBinarySize)
	m.PreDeployScriptPath = shared.StringFromPointer(remote.PreDeployScriptPath)
	m.PreDeployRunnerImage = shared.StringFromPointer(remote.PreDeployRunnerImage)
	m.PreDeployEnv = shared.StringFromPointer(remote.PreDeployEnv)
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

func (d *gitOpsSyncDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data gitOpsSyncDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if data.ID.IsNull() || data.ID.IsUnknown() || data.ID.ValueString() == "" {
		resp.Diagnostics.AddError("Read GitOps Sync", "A non-empty id is required.")
		return
	}
	if data.EnvironmentID.IsNull() || data.EnvironmentID.IsUnknown() || data.EnvironmentID.ValueString() == "" {
		resp.Diagnostics.AddError("Read GitOps Sync", "A non-empty environment_id is required.")
		return
	}

	result, err := d.client.GetGitOpsSyncWithResponse(ctx, data.EnvironmentID.ValueString(), data.ID.ValueString())
	if err = shared.CheckAPIResponse("read GitOps Sync", result, err); err != nil {
		resp.Diagnostics.AddError("Read GitOps Sync", err.Error())
		return
	}
	if result.JSON200 == nil || !result.JSON200.Success || result.JSON200.Data.Id == nil || *result.JSON200.Data.Id != data.ID.ValueString() {
		resp.Diagnostics.AddError("Read GitOps Sync", "Arcane did not return a successful response.")
		return
	}
	data.setRemote(result.JSON200.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)

}
