package gitops_sync

import (
	"fmt"
	"strings"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
)

func prepareRequest(config, plan, _ gitOpsSyncModel, _ bool, _ *client.GitOpsSync) (bool, error) {
	mode := plan.Mode.ValueString()
	target := plan.TargetType.ValueString()
	switch mode {
	case "deploy":
		if strings.TrimSpace(plan.ComposePath.ValueString()) == "" {
			return false, fmt.Errorf("compose_path is required for a deploy sync")
		}
	case "backup", "bidirectional":
		if target != "project" {
			return false, fmt.Errorf("%s syncs require target_type project", mode)
		}
		if strings.TrimSpace(plan.ProjectID.ValueString()) == "" || strings.TrimSpace(plan.BackupDirectory.ValueString()) == "" {
			return false, fmt.Errorf("project_id and backup_directory are required for a %s sync", mode)
		}
	default:
		return false, fmt.Errorf("mode must be deploy, backup, or bidirectional")
	}
	if target != "project" && target != "swarm_stack" {
		return false, fmt.Errorf("target_type must be project or swarm_stack")
	}
	if target == "swarm_stack" && (!config.ProjectID.IsNull() || config.PreDeployScriptPath.ValueString() != "") {
		return false, fmt.Errorf("swarm_stack syncs cannot specify project_id or a pre-deploy script")
	}
	if !config.RedeployPolicy.IsNull() && !config.RedeployPolicy.IsUnknown() {
		switch config.RedeployPolicy.ValueString() {
		case "", "running", "always", "never":
		default:
			return false, fmt.Errorf("redeploy_policy must be running, always, or never")
		}
	}
	return false, nil
}
