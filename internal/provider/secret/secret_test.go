package secret

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func rawResource(s schema.Schema, values map[string]any) tftypes.Value {
	object := s.Type().TerraformType(context.Background()).(tftypes.Object)
	attrs := make(map[string]tftypes.Value, len(object.AttributeTypes))
	for name, typ := range object.AttributeTypes {
		value := values[name]
		if ids, ok := value.([]string); ok {
			elements := make([]tftypes.Value, len(ids))
			for i, id := range ids {
				elements[i] = tftypes.NewValue(tftypes.String, id)
			}
			value = elements
		}
		attrs[name] = tftypes.NewValue(typ, value)
	}
	return tftypes.NewValue(object, attrs)
}

func TestSecretLifecycle(t *testing.T) {
	ctx := context.Background()
	var remote map[string]any
	var value string
	var writes []map[string]any
	transport := transportFunc(func(req *http.Request) (*http.Response, error) {
		var result any
		switch req.Method {
		case http.MethodGet:
			if req.URL.Path != "/variables" {
				t.Fatalf("unexpected path %s", req.URL.Path)
			}
			items := []any{map[string]any{"id": "plain", "key": "DB_PASSWORD", "isSecret": false, "value": "plaintext"}}
			if remote != nil {
				copy := maps.Clone(remote)
				copy["value"] = "unexpected-sensitive-response"
				items = append(items, copy)
			}
			result = map[string]any{"success": true, "data": items}
		case http.MethodPost, http.MethodPatch:
			wantPath := "/variables"
			if req.Method == http.MethodPatch {
				wantPath += "/secret-id"
			}
			if req.URL.Path != wantPath {
				t.Fatalf("unexpected path %s", req.URL.Path)
			}
			var body map[string]any
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			writes = append(writes, maps.Clone(body))
			if req.Method == http.MethodPost {
				remote = map[string]any{"id": "secret-id"}
			}
			if v, ok := body["value"]; ok {
				value = v.(string)
				delete(body, "value")
			}
			maps.Copy(remote, body)
			result = map[string]any{"success": true, "data": map[string]any{"variable": remote}}
		case http.MethodDelete:
			if req.URL.Path != "/variables/secret-id" {
				t.Fatalf("unexpected path %s", req.URL.Path)
			}
			remote = nil
			result = map[string]any{"success": true, "data": map[string]any{}}
		default:
			t.Fatalf("unexpected method %s", req.Method)
		}
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(string(data))), Request: req}, nil
	})
	api, err := client.New("https://arcane.example", "key", "test", client.WithHTTPClient(&http.Client{Transport: transport}))
	if err != nil {
		t.Fatal(err)
	}
	r := &secretResource{client: api}
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	s := schemaResp.Schema
	plan := func(v map[string]any) tfsdk.Plan { return tfsdk.Plan{Schema: s, Raw: rawResource(s, v)} }
	config := func(v map[string]any) tfsdk.Config { return tfsdk.Config{Schema: s, Raw: rawResource(s, v)} }
	state := func() tfsdk.State { return tfsdk.State{Schema: s} }
	base := map[string]any{"key": "DB_PASSWORD", "environment_ids": []string{}, "inject_into_containers": false, "value_wo_version": int64(1)}
	cfg := maps.Clone(base)
	cfg["value_wo"] = "first-value"
	create := resource.CreateResponse{State: state()}
	r.Create(ctx, resource.CreateRequest{Plan: plan(base), Config: config(cfg)}, &create)
	if create.Diagnostics.HasError() {
		t.Fatal(create.Diagnostics)
	}
	if value != "first-value" || writes[0]["isSecret"] != true || writes[0]["allEnvironments"] != true {
		t.Fatalf("incorrect create request: %v", writes[0])
	}
	var wo types.String
	create.Diagnostics.Append(create.State.GetAttribute(ctx, path.Root("value_wo"), &wo)...)
	if create.Diagnostics.HasError() || !wo.IsNull() {
		t.Fatalf("write-only value in state: %v", create.Diagnostics)
	}

	read := resource.ReadResponse{State: state()}
	r.Read(ctx, resource.ReadRequest{State: create.State}, &read)
	if read.Diagnostics.HasError() {
		t.Fatal(read.Diagnostics)
	}
	read.Diagnostics.Append(read.State.GetAttribute(ctx, path.Root("value_wo"), &wo)...)
	if read.Diagnostics.HasError() || !wo.IsNull() {
		t.Fatal("read exposed secret")
	}

	updated := maps.Clone(base)
	updated["id"] = "secret-id"
	updated["environment_ids"] = []string{"0"}
	updated["inject_into_containers"] = true
	cfg = maps.Clone(updated)
	update := resource.UpdateResponse{State: state()}
	r.Update(ctx, resource.UpdateRequest{State: read.State, Plan: plan(updated), Config: config(cfg)}, &update)
	if update.Diagnostics.HasError() {
		t.Fatal(update.Diagnostics)
	}
	if len(writes) != 2 || writes[1]["value"] != nil || writes[1]["allEnvironments"] != false || value != "first-value" {
		t.Fatalf("metadata update changed value: %v", writes)
	}

	updated["value_wo_version"] = int64(2)
	cfg = maps.Clone(updated)
	cfg["value_wo"] = "second-value"
	rotate := resource.UpdateResponse{State: state()}
	r.Update(ctx, resource.UpdateRequest{State: update.State, Plan: plan(updated), Config: config(cfg)}, &rotate)
	if rotate.Diagnostics.HasError() {
		t.Fatal(rotate.Diagnostics)
	}
	if len(writes) != 3 || writes[2]["value"] != "second-value" || value != "second-value" {
		t.Fatal("rotation did not send the value")
	}

	imported := resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: rawResource(s, nil)}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "secret-id"}, &imported)
	if imported.Diagnostics.HasError() {
		t.Fatal(imported.Diagnostics)
	}
	refresh := resource.ReadResponse{State: state()}
	r.Read(ctx, resource.ReadRequest{State: imported.State}, &refresh)
	if refresh.Diagnostics.HasError() {
		t.Fatal(refresh.Diagnostics)
	}
	var version types.Int64
	refresh.Diagnostics.Append(refresh.State.GetAttribute(ctx, path.Root("value_wo_version"), &version)...)
	if version.ValueInt64() != 1 {
		t.Fatalf("import version = %v", version)
	}

	del := resource.DeleteResponse{}
	r.Delete(ctx, resource.DeleteRequest{State: rotate.State}, &del)
	if del.Diagnostics.HasError() || remote != nil {
		t.Fatalf("delete: %v", del.Diagnostics)
	}
	missing := resource.ReadResponse{State: state()}
	r.Read(ctx, resource.ReadRequest{State: rotate.State}, &missing)
	if missing.Diagnostics.HasError() || !missing.State.Raw.IsNull() {
		t.Fatalf("missing secret not removed: %v", missing.Diagnostics)
	}
}

func TestSecretLookup(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name, body, selector, value, wantError string
		found                                  bool
	}{
		{"id", `{"success":true,"data":[{"id":"a","key":"KEY","isSecret":true,"allEnvironments":true,"injectIntoContainers":false,"value":"hidden"}]}`, "id", "a", "", true},
		{"key", `{"success":true,"data":[{"id":"a","key":"KEY","isSecret":true,"allEnvironments":true,"injectIntoContainers":false}]}`, "key", "KEY", "", true},
		{"duplicate", `{"success":true,"data":[{"id":"a","key":"KEY","isSecret":true,"allEnvironments":true,"injectIntoContainers":false},{"id":"b","key":"KEY","isSecret":true,"allEnvironments":false,"injectIntoContainers":false}]}`, "key", "KEY", "multiple", false},
		{"readable id", `{"success":true,"data":[{"id":"a","key":"KEY","isSecret":false}]}`, "id", "a", "not a manual secret", false},
		{"readable key", `{"success":true,"data":[{"id":"a","key":"KEY","isSecret":false}]}`, "key", "KEY", "", false},
		{"failed list", `{"success":false,"data":[]}`, "id", "a", "successful variable list", false},
		{"missing list", `{"success":true}`, "id", "a", "successful variable list", false},
		{"incomplete", `{"success":true,"data":[{"id":"a","key":"KEY","isSecret":true}]}`, "id", "a", "incomplete", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transport := transportFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(tc.body)), Request: req}, nil
			})
			api, err := client.New("https://arcane.example", "key", "test", client.WithHTTPClient(&http.Client{Transport: transport}))
			if err != nil {
				t.Fatal(err)
			}
			_, found, err := lookupSecret(ctx, api, tc.selector, tc.value)
			if found != tc.found || (tc.wantError == "" && err != nil) || (tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError))) {
				t.Fatalf("found=%v err=%v", found, err)
			}
		})
	}
}

func TestSecretSelector(t *testing.T) {
	for _, tc := range []struct {
		id, key types.String
		want    string
	}{
		{types.StringValue("id"), types.StringNull(), "id"},
		{types.StringNull(), types.StringValue("KEY"), "key"},
		{types.StringNull(), types.StringNull(), ""},
		{types.StringValue("id"), types.StringValue("KEY"), ""},
		{types.StringValue(""), types.StringNull(), ""},
		{types.StringUnknown(), types.StringNull(), ""},
	} {
		selector, _, err := (dataSourceModel{ID: tc.id, Key: tc.key}).selector()
		if selector != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("selector=%s err=%v", selector, err)
		}
	}
	var resp datasource.SchemaResponse
	(&secretDataSource{}).Schema(context.Background(), datasource.SchemaRequest{}, &resp)
	if _, ok := resp.Schema.Attributes["value"]; ok {
		t.Fatal("data source must not expose values")
	}
}
