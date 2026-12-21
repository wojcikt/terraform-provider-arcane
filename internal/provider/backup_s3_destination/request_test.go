package backup_s3_destination

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
)

func TestPrepareRequest(t *testing.T) {
	state := backupS3DestinationModel{
		Endpoint: types.StringValue("store:3900"), Bucket: types.StringValue("backups"),
		Region: types.StringValue("us-east-1"), AccessKeyID: types.StringValue("access"),
		UseSsl: types.BoolValue(false), ForcePathStyle: types.BoolValue(true),
		SecretAccessKeyWoVersion: types.Int64Value(1),
	}
	secret := backupS3DestinationModel{SecretAccessKeyWo: types.StringValue("test-secret")}
	tests := []struct {
		name     string
		creating bool
		change   func(*backupS3DestinationModel)
		config   backupS3DestinationModel
		wantSend bool
		wantErr  bool
	}{
		{name: "create", creating: true, config: secret, wantSend: true},
		{name: "missing on create", creating: true, wantErr: true},
		{name: "metadata only"},
		{name: "rotation", change: func(p *backupS3DestinationModel) { p.SecretAccessKeyWoVersion = types.Int64Value(2) }, config: secret, wantSend: true},
		{name: "missing on rotation", change: func(p *backupS3DestinationModel) { p.SecretAccessKeyWoVersion = types.Int64Value(2) }, wantErr: true},
		{name: "endpoint", change: func(p *backupS3DestinationModel) { p.Endpoint = types.StringValue("other:3900") }, wantErr: true},
		{name: "bucket", change: func(p *backupS3DestinationModel) { p.Bucket = types.StringValue("other") }, wantErr: true},
		{name: "region", change: func(p *backupS3DestinationModel) { p.Region = types.StringValue("other") }, wantErr: true},
		{name: "access key", change: func(p *backupS3DestinationModel) { p.AccessKeyID = types.StringValue("other") }, wantErr: true},
		{name: "ssl", change: func(p *backupS3DestinationModel) { p.UseSsl = types.BoolValue(true) }, wantErr: true},
		{name: "path style", change: func(p *backupS3DestinationModel) { p.ForcePathStyle = types.BoolValue(false) }, wantErr: true},
		{name: "connection change with secret", change: func(p *backupS3DestinationModel) { p.Bucket = types.StringValue("other") }, config: secret, wantSend: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			plan := state
			if test.change != nil {
				test.change(&plan)
			}
			var body client.S3Destination
			sent, err := prepareRequest(test.config, plan, state, test.creating, &body)
			if (err != nil) != test.wantErr || sent != test.wantSend || (body.SecretAccessKey != nil) != test.wantSend {
				t.Fatalf("sent=%t, secret present=%t, err=%v", sent, body.SecretAccessKey != nil, err)
			}
		})
	}
}
