package gitops_sync

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestPrepareRequest(t *testing.T) {
	tests := []struct {
		name, mode, target, compose, project, directory string
		wantError                                       bool
	}{
		{"deploy", "deploy", "project", "compose.yaml", "", "", false},
		{"missing compose", "deploy", "project", "", "", "", true},
		{"swarm", "deploy", "swarm_stack", "compose.yaml", "", "", false},
		{"backup", "backup", "project", "", "project-id", "apps/demo", false},
		{"bidirectional", "bidirectional", "project", "", "project-id", "apps/demo", false},
		{"missing project", "backup", "project", "", "", "apps/demo", true},
		{"missing directory", "backup", "project", "", "project-id", "", true},
		{"swarm backup", "backup", "swarm_stack", "", "project-id", "apps/demo", true},
		{"invalid mode", "other", "project", "compose.yaml", "", "", true},
		{"invalid target", "deploy", "other", "compose.yaml", "", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := gitOpsSyncModel{
				Mode: types.StringValue(tt.mode), TargetType: types.StringValue(tt.target),
				ComposePath: types.StringValue(tt.compose), ProjectID: types.StringValue(tt.project),
				BackupDirectory: types.StringValue(tt.directory),
			}
			_, err := prepareRequest(gitOpsSyncModel{}, plan, gitOpsSyncModel{}, true, &client.GitOpsSync{})
			if (err != nil) != tt.wantError {
				t.Fatalf("error = %v, want error %t", err, tt.wantError)
			}
		})
	}
}

func TestResourceLifecycle(t *testing.T) {
	ctx := context.Background()
	var remote map[string]any
	var lastBody map[string]any
	var methods []string
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		methods = append(methods, req.Method)
		wantPath := "/api/agents/0/gitops/syncs"
		if req.Method != http.MethodPost {
			wantPath += "/sync-id"
		}
		if req.URL.Path != wantPath {
			t.Errorf("path = %q, want %q", req.URL.Path, wantPath)
		}
		status := http.StatusOK
		var data any
		switch req.Method {
		case http.MethodPost, http.MethodPatch:
			lastBody = nil
			if err := json.NewDecoder(req.Body).Decode(&lastBody); err != nil {
				t.Fatal(err)
			}
			if req.Method == http.MethodPost {
				remote = map[string]any{"id": "sync-id", "environmentId": "0"}
			}
			maps.Copy(remote, lastBody)
			data = remote
		case http.MethodGet:
			if remote == nil {
				status = http.StatusNotFound
			} else {
				data = remote
			}
		case http.MethodDelete:
			remote = nil
			data = map[string]any{"message": "deleted"}
		default:
			t.Fatalf("unexpected method %s", req.Method)
		}
		body, err := json.Marshal(map[string]any{"success": true, "data": data})
		if err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})
	api, err := client.New("http://arcane.test/api", "test-key", "test", client.WithHTTPClient(&http.Client{Transport: transport}))
	if err != nil {
		t.Fatal(err)
	}
	r := &gitOpsSyncResource{client: api}
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	schema := schemaResp.Schema
	plan := tfsdk.Plan{Schema: schema}
	model := gitOpsSyncModel{
		EnvironmentID: types.StringValue("0"), Name: types.StringValue("demo"),
		RepositoryID: types.StringValue("repo-id"), Branch: types.StringValue("main"),
		Mode: types.StringValue("bidirectional"), TargetType: types.StringValue("project"),
		ProjectID: types.StringValue("project-id"), BackupDirectory: types.StringValue("apps/demo"),
		BackupPaths: shared.StringListValue([]string{"config"}),
	}
	if diags := plan.Set(ctx, &model); diags.HasError() {
		t.Fatal(diags)
	}
	config := tfsdk.Config{Schema: schema, Raw: plan.Raw}
	create := resource.CreateResponse{State: tfsdk.State{Schema: schema}}
	r.Create(ctx, resource.CreateRequest{Plan: plan, Config: config}, &create)
	if create.Diagnostics.HasError() {
		t.Fatal(create.Diagnostics)
	}
	if lastBody["repositoryId"] != "repo-id" || lastBody["backupDirectory"] != "apps/demo" {
		t.Fatalf("unexpected create body: %v", lastBody)
	}
	read := resource.ReadResponse{State: create.State}
	r.Read(ctx, resource.ReadRequest{State: create.State}, &read)
	if read.Diagnostics.HasError() {
		t.Fatal(read.Diagnostics)
	}
	if diags := read.State.Get(ctx, &model); diags.HasError() {
		t.Fatal(diags)
	}
	model.Name = types.StringValue("updated")
	model.BackupPaths = shared.StringListValue([]string{"config", "data"})
	if diags := plan.Set(ctx, &model); diags.HasError() {
		t.Fatal(diags)
	}
	update := resource.UpdateResponse{State: read.State}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: read.State, Config: tfsdk.Config{Schema: schema, Raw: plan.Raw}}, &update)
	if update.Diagnostics.HasError() {
		t.Fatal(update.Diagnostics)
	}
	if len(lastBody) != 2 || lastBody["name"] != "updated" {
		t.Fatalf("update should contain only changed fields, got %v", lastBody)
	}
	importState := resource.ImportStateResponse{State: tfsdk.State{Schema: schema}}
	if diags := importState.State.Set(ctx, &gitOpsSyncModel{BackupPaths: types.ListNull(types.StringType)}); diags.HasError() {
		t.Fatal(diags)
	}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "0/sync-id"}, &importState)
	if importState.Diagnostics.HasError() {
		t.Fatal(importState.Diagnostics)
	}
	read = resource.ReadResponse{State: importState.State}
	r.Read(ctx, resource.ReadRequest{State: importState.State}, &read)
	if read.Diagnostics.HasError() {
		t.Fatal(read.Diagnostics)
	}
	deleted := resource.DeleteResponse{}
	r.Delete(ctx, resource.DeleteRequest{State: update.State}, &deleted)
	if deleted.Diagnostics.HasError() {
		t.Fatal(deleted.Diagnostics)
	}
	read = resource.ReadResponse{State: update.State}
	r.Read(ctx, resource.ReadRequest{State: update.State}, &read)
	if read.Diagnostics.HasError() || !read.State.Raw.IsNull() {
		t.Fatalf("expected removed state, got %v, %v", read.State.Raw, read.Diagnostics)
	}
	if got := strings.Join(methods, ","); got != "POST,GET,PATCH,GET,DELETE,GET" {
		t.Errorf("methods = %s", got)
	}
}

func TestImportRejectsInvalidIDs(t *testing.T) {
	r := &gitOpsSyncResource{}
	for _, id := range []string{"", "sync-id", "/sync-id", "0/", "0/id/extra"} {
		var resp resource.ImportStateResponse
		r.ImportState(context.Background(), resource.ImportStateRequest{ID: id}, &resp)
		if !resp.Diagnostics.HasError() {
			t.Errorf("expected error for %q", id)
		}
	}
}

func TestRemoteEmptyBackupPaths(t *testing.T) {
	var model gitOpsSyncModel
	model.setRemote(client.GitOpsSync{})
	if model.BackupPaths.IsNull() || model.BackupPaths.IsUnknown() || len(model.BackupPaths.Elements()) != 0 {
		t.Fatalf("omitted backup paths should be an empty list, got %v", model.BackupPaths)
	}
}

func TestSensitiveResourceLifecycle(t *testing.T) {
	for _, applyResponse := range []string{"omitted", "changed"} {
		t.Run(applyResponse, func(t *testing.T) {
			ctx := context.Background()
			var remote, lastBody map[string]any
			readValues := false
			transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch req.Method {
				case http.MethodPost, http.MethodPatch:
					lastBody = nil
					if err := json.NewDecoder(req.Body).Decode(&lastBody); err != nil {
						t.Fatal(err)
					}
					if req.Method == http.MethodPost {
						remote = map[string]any{"id": "sync-id", "environmentId": "0"}
					}
					maps.Copy(remote, lastBody)
				case http.MethodGet:
				default:
					t.Fatalf("unexpected method %s", req.Method)
				}
				data := maps.Clone(remote)
				if req.Method != http.MethodGet || !readValues {
					delete(data, "envContent")
					delete(data, "preDeployEnv")
					if req.Method != http.MethodGet && applyResponse == "changed" {
						data["envContent"] = "different"
						data["preDeployEnv"] = "different"
					}
				}
				body, err := json.Marshal(map[string]any{"success": true, "data": data})
				if err != nil {
					t.Fatal(err)
				}
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
			})
			api, err := client.New("http://arcane.test/api", "test-key", "test", client.WithHTTPClient(&http.Client{Transport: transport}))
			if err != nil {
				t.Fatal(err)
			}
			r := &gitOpsSyncResource{client: api}
			var schemaResp resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
			schema := schemaResp.Schema
			plan := tfsdk.Plan{Schema: schema}
			model := gitOpsSyncModel{
				EnvironmentID: types.StringValue("0"), Name: types.StringValue("demo"),
				RepositoryID: types.StringValue("repo-id"), Branch: types.StringValue("main"),
				Mode: types.StringValue("deploy"), TargetType: types.StringValue("project"),
				ComposePath: types.StringValue("compose.yaml"), BackupPaths: types.ListNull(types.StringType),
				EnvContent: types.StringValue("EXAMPLE=one"), PreDeployEnv: types.StringValue("STEP=one"),
			}
			setPlan := func() {
				if diags := plan.Set(ctx, &model); diags.HasError() {
					t.Fatal(diags)
				}
			}
			checkState := func(state tfsdk.State, env, pre string) {
				t.Helper()
				var got gitOpsSyncModel
				if diags := state.Get(ctx, &got); diags.HasError() {
					t.Fatal(diags)
				}
				if !got.EnvContent.Equal(types.StringValue(env)) || !got.PreDeployEnv.Equal(types.StringValue(pre)) {
					t.Fatal("sensitive state does not match expected values")
				}
			}
			setPlan()
			create := resource.CreateResponse{State: tfsdk.State{Schema: schema}}
			r.Create(ctx, resource.CreateRequest{Plan: plan, Config: tfsdk.Config{Schema: schema, Raw: plan.Raw}}, &create)
			if create.Diagnostics.HasError() {
				t.Fatal(create.Diagnostics)
			}
			if lastBody["envContent"] != "EXAMPLE=one" || lastBody["preDeployEnv"] != "STEP=one" {
				t.Fatal("create did not send both configured fields")
			}
			checkState(create.State, "EXAMPLE=one", "STEP=one")
			read := resource.ReadResponse{State: create.State}
			r.Read(ctx, resource.ReadRequest{State: create.State}, &read)
			if read.Diagnostics.HasError() {
				t.Fatal(read.Diagnostics)
			}
			checkState(read.State, "EXAMPLE=one", "STEP=one")
			if diags := read.State.Get(ctx, &model); diags.HasError() {
				t.Fatal(diags)
			}
			model.EnvContent = types.StringValue("")
			model.PreDeployEnv = types.StringValue("STEP=two")
			setPlan()
			update := resource.UpdateResponse{State: read.State}
			r.Update(ctx, resource.UpdateRequest{Plan: plan, State: read.State, Config: tfsdk.Config{Schema: schema, Raw: plan.Raw}}, &update)
			if update.Diagnostics.HasError() {
				t.Fatal(update.Diagnostics)
			}
			if lastBody["envContent"] != "" || lastBody["preDeployEnv"] != "STEP=two" {
				t.Fatal("update did not send both changed fields")
			}
			checkState(update.State, "", "STEP=two")
			remote["envContent"], remote["preDeployEnv"] = "EXAMPLE=remote", "STEP=remote"
			readValues = true
			read = resource.ReadResponse{State: update.State}
			r.Read(ctx, resource.ReadRequest{State: update.State}, &read)
			if read.Diagnostics.HasError() {
				t.Fatal(read.Diagnostics)
			}
			checkState(read.State, "EXAMPLE=remote", "STEP=remote")
			importState := resource.ImportStateResponse{State: tfsdk.State{Schema: schema}}
			if diags := importState.State.Set(ctx, &gitOpsSyncModel{BackupPaths: types.ListNull(types.StringType)}); diags.HasError() {
				t.Fatal(diags)
			}
			r.ImportState(ctx, resource.ImportStateRequest{ID: "0/sync-id"}, &importState)
			if importState.Diagnostics.HasError() {
				t.Fatal(importState.Diagnostics)
			}
			readValues = false
			read = resource.ReadResponse{State: importState.State}
			r.Read(ctx, resource.ReadRequest{State: importState.State}, &read)
			if read.Diagnostics.HasError() {
				t.Fatal(read.Diagnostics)
			}
			checkState(read.State, "", "")

			model.EnvContent = types.StringUnknown()
			model.PreDeployEnv = types.StringUnknown()
			setPlan()
			create = resource.CreateResponse{State: tfsdk.State{Schema: schema}}
			r.Create(ctx, resource.CreateRequest{Plan: plan, Config: tfsdk.Config{Schema: schema, Raw: plan.Raw}}, &create)
			if create.Diagnostics.HasError() {
				t.Fatal(create.Diagnostics)
			}
			if _, ok := lastBody["envContent"]; ok {
				t.Fatal("create sent an unknown env_content")
			}
			if _, ok := lastBody["preDeployEnv"]; ok {
				t.Fatal("create sent an unknown pre_deploy_env")
			}
			fallback := ""
			if applyResponse == "changed" {
				fallback = "different"
			}
			checkState(create.State, fallback, fallback)
		})
	}
}
