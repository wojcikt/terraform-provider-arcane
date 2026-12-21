package backup_s3_destination

import (
	"fmt"
	"strings"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

func prepareRequest(config, plan, state backupS3DestinationModel, creating bool, body *client.S3Destination) (bool, error) {
	connectionChanged := !plan.Endpoint.Equal(state.Endpoint) ||
		!plan.Bucket.Equal(state.Bucket) || !plan.Region.Equal(state.Region) ||
		!plan.AccessKeyID.Equal(state.AccessKeyID) || !plan.UseSsl.Equal(state.UseSsl) ||
		!plan.ForcePathStyle.Equal(state.ForcePathStyle)
	if !creating && !connectionChanged && plan.SecretAccessKeyWoVersion.Equal(state.SecretAccessKeyWoVersion) {
		return false, nil
	}
	if config.SecretAccessKeyWo.IsNull() || config.SecretAccessKeyWo.IsUnknown() || strings.TrimSpace(config.SecretAccessKeyWo.ValueString()) == "" {
		return false, fmt.Errorf("a nonempty secret_access_key_wo is required when creating, rotating, or changing connection settings")
	}
	shared.SetString(&body.SecretAccessKey, config.SecretAccessKeyWo.ValueString())
	return true, nil
}
