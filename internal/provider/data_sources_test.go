package provider

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
)

type dataSourceTransport func(*http.Request) (*http.Response, error)

func (f dataSourceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestDataSourceLookups(t *testing.T) {
	ctx := context.Background()
	sources := map[string]datasource.DataSource{}
	for _, factory := range generatedDataSources() {
		source := factory()
		var metadata datasource.MetadataResponse
		source.Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "arcane"}, &metadata)
		sources[metadata.TypeName] = source
	}

	tests := []struct {
		name       string
		source     string
		input      map[string]string
		path       string
		status     int
		body       string
		want       map[string]any
		diagnostic string
	}{
		{
			name: "credential from list", source: "arcane_git_credential",
			input: map[string]string{"id": "cred"}, path: "/gitops/credentials", status: 200,
			body: `{"success":true,"data":[{"id":"other","name":"Other"},{"id":"cred","name":"Deploy","host":"git.example","authType":"ssh","repositoryCount":2}]}`,
			want: map[string]any{"name": "Deploy", "host": "git.example", "auth_type": "ssh", "repository_count": int64(2)},
		},
		{
			name: "repository", source: "arcane_git_repository",
			input: map[string]string{"id": "repo"}, path: "/gitops/repositories/repo", status: 200,
			body: `{"success":true,"data":{"id":"repo","name":"Config","url":"https://git.example/config","provider":"gitea","enabled":true,"credentialId":"cred","hasToken":false,"token":"must-not-be-exposed"}}`,
			want: map[string]any{"name": "Config", "url": "https://git.example/config", "git_provider": "gitea", "enabled": true, "credential_id": "cred", "has_token": false},
		},
		{
			name: "S3 destination", source: "arcane_backup_s3_destination",
			input: map[string]string{"id": "dest"}, path: "/backups/s3/dest", status: 200,
			body: `{"success":true,"data":{"id":"dest","name":"Backups","bucket":"archive","useSsl":true,"secretConfigured":true,"secretAccessKey":"must-not-be-exposed"}}`,
			want: map[string]any{"name": "Backups", "bucket": "archive", "use_ssl": true, "secret_configured": true},
		},
		{
			name: "scoped sync", source: "arcane_gitops_sync",
			input: map[string]string{"id": "sync", "environment_id": "env"}, path: "/agents/env/gitops/syncs/sync", status: 200,
			body: `{"success":true,"data":{"id":"sync","environmentId":"env","name":"Deploy","repositoryId":"repo","branch":"main","backupPaths":["config"],"envContent":"SECRET=value","syncInterval":5}}`,
			want: map[string]any{"environment_id": "env", "name": "Deploy", "repository_id": "repo", "branch": "main", "backup_paths": []string{"config"}, "sync_interval": int64(5)},
		},
		{
			name: "credential missing", source: "arcane_git_credential",
			input: map[string]string{"id": "missing"}, path: "/gitops/credentials", status: 200,
			body: `{"success":true,"data":[{"id":"other","name":"Other"}]}`, diagnostic: "No Git Credential found",
		},
		{
			name: "credential list failed", source: "arcane_git_credential",
			input: map[string]string{"id": "cred"}, path: "/gitops/credentials", status: 200,
			body: `{"success":false,"data":[]}`, diagnostic: "successful list response",
		},
		{
			name: "HTTP not found", source: "arcane_git_repository",
			input: map[string]string{"id": "missing"}, path: "/gitops/repositories/missing", status: 404,
			body: `{}`, diagnostic: "HTTP 404",
		},
		{
			name: "wrong response ID", source: "arcane_backup_s3_destination",
			input: map[string]string{"id": "dest"}, path: "/backups/s3/dest", status: 200,
			body: `{"success":true,"data":{"id":"other"}}`, diagnostic: "successful response",
		},
		{
			name: "malformed response", source: "arcane_git_repository",
			input: map[string]string{"id": "repo"}, path: "/gitops/repositories/repo", status: 200,
			body: `{`, diagnostic: "read Git Repository",
		},
		{
			name: "empty ID", source: "arcane_git_credential",
			input: map[string]string{"id": ""}, diagnostic: "non-empty id",
		},
		{
			name: "empty scope", source: "arcane_gitops_sync",
			input: map[string]string{"id": "sync", "environment_id": ""}, diagnostic: "non-empty environment_id",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			source := sources[test.source]
			if source == nil {
				t.Fatalf("data source %q is not registered", test.source)
			}
			var schemaResp datasource.SchemaResponse
			source.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
			if schemaResp.Diagnostics.HasError() {
				t.Fatalf("schema: %v", schemaResp.Diagnostics)
			}
			for _, secret := range []string{"token", "token_wo", "ssh_key", "ssh_key_wo", "secret_access_key", "secret_access_key_wo"} {
				if _, exists := schemaResp.Schema.Attributes[secret]; exists {
					t.Errorf("unexpected secret attribute %q", secret)
				}
			}
			if test.source == "arcane_gitops_sync" {
				for _, name := range []string{"env_content", "pre_deploy_env", "last_sync_error", "backup_failure_reason"} {
					if !schemaResp.Schema.Attributes[name].IsSensitive() {
						t.Errorf("%s should be sensitive", name)
					}
				}
			}

			transport := dataSourceTransport(func(req *http.Request) (*http.Response, error) {
				if test.path == "" || req.Method != http.MethodGet || req.URL.Path != test.path {
					t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
				}
				return &http.Response{
					StatusCode: test.status, Header: http.Header{"Content-Type": {"application/json"}},
					Body: io.NopCloser(strings.NewReader(test.body)), Request: req,
				}, nil
			})
			api, err := client.New("https://arcane.example", "key", "test", client.WithHTTPClient(&http.Client{Transport: transport}))
			if err != nil {
				t.Fatal(err)
			}
			var configureResp datasource.ConfigureResponse
			source.(datasource.DataSourceWithConfigure).Configure(ctx, datasource.ConfigureRequest{ProviderData: api}, &configureResp)
			if configureResp.Diagnostics.HasError() {
				t.Fatalf("configure: %v", configureResp.Diagnostics)
			}

			objectType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
			values := make(map[string]tftypes.Value, len(objectType.AttributeTypes))
			for name, typ := range objectType.AttributeTypes {
				var value any
				if input, ok := test.input[name]; ok {
					value = input
				}
				values[name] = tftypes.NewValue(typ, value)
			}
			req := datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objectType, values)}}
			resp := datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
			source.Read(ctx, req, &resp)
			if test.diagnostic != "" {
				var messages []string
				for _, d := range resp.Diagnostics {
					messages = append(messages, d.Summary(), d.Detail())
				}
				if !resp.Diagnostics.HasError() || !strings.Contains(strings.Join(messages, " "), test.diagnostic) {
					t.Fatalf("diagnostics = %v, want %q", messages, test.diagnostic)
				}
				return
			}
			if resp.Diagnostics.HasError() {
				t.Fatalf("read: %v", resp.Diagnostics)
			}
			for name, want := range test.want {
				var got any
				switch want.(type) {
				case string:
					var value types.String
					resp.Diagnostics.Append(resp.State.GetAttribute(ctx, path.Root(name), &value)...)
					got = value.ValueString()
				case bool:
					var value types.Bool
					resp.Diagnostics.Append(resp.State.GetAttribute(ctx, path.Root(name), &value)...)
					got = value.ValueBool()
				case int64:
					var value types.Int64
					resp.Diagnostics.Append(resp.State.GetAttribute(ctx, path.Root(name), &value)...)
					got = value.ValueInt64()
				case []string:
					var value types.List
					var elements []string
					resp.Diagnostics.Append(resp.State.GetAttribute(ctx, path.Root(name), &value)...)
					resp.Diagnostics.Append(value.ElementsAs(ctx, &elements, false)...)
					got = elements
				default:
					t.Fatalf("unsupported expected value %T", want)
				}
				if resp.Diagnostics.HasError() || !reflect.DeepEqual(got, want) {
					t.Errorf("%s = %v, want %v (diagnostics %v)", name, got, want, resp.Diagnostics)
				}
			}
		})
	}
}
