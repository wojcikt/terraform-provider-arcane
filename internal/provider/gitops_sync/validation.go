package gitops_sync

import (
	"fmt"
	"strings"
)

func validateSync(config, plan gitOpsSyncModel) error {
	mode := plan.Mode.ValueString()
	target := plan.TargetType.ValueString()
	switch mode {
	case "deploy":
		if strings.TrimSpace(plan.ComposePath.ValueString()) == "" {
			return fmt.Errorf("compose_path is required for a deploy sync")
		}
	case "backup", "bidirectional":
		if target != "project" {
			return fmt.Errorf("%s syncs require target_type project", mode)
		}
		if strings.TrimSpace(plan.ProjectID.ValueString()) == "" || strings.TrimSpace(plan.BackupDirectory.ValueString()) == "" {
			return fmt.Errorf("project_id and backup_directory are required for a %s sync", mode)
		}
	default:
		return fmt.Errorf("mode must be deploy, backup, or bidirectional")
	}
	if target != "project" && target != "swarm_stack" {
		return fmt.Errorf("target_type must be project or swarm_stack")
	}
	if target == "swarm_stack" && (!config.ProjectID.IsNull() || config.PreDeployScriptPath.ValueString() != "") {
		return fmt.Errorf("swarm_stack syncs cannot specify project_id or a pre-deploy script")
	}
	if !config.RedeployPolicy.IsNull() && !config.RedeployPolicy.IsUnknown() {
		switch config.RedeployPolicy.ValueString() {
		case "", "running", "always", "never":
		default:
			return fmt.Errorf("redeploy_policy must be running, always, or never")
		}
	}
	return nil
}
