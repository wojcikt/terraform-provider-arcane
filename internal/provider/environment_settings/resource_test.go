package environment_settings

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func testSchema(t *testing.T, r *environmentSettingsResource) schema.Schema {
	t.Helper()
	var resp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	return resp.Schema
}

func testRaw(s schema.Schema, values map[string]any) tftypes.Value {
	object := s.Type().TerraformType(context.Background()).(tftypes.Object)
	attrs := make(map[string]tftypes.Value, len(object.AttributeTypes))
	for name, typ := range object.AttributeTypes {
		attrs[name] = tftypes.NewValue(typ, values[name])
	}
	return tftypes.NewValue(object, attrs)
}

func TestEnvironmentSettingsLifecycle(t *testing.T) {
	ctx := context.Background()
	remote := map[string]string{
		"scheduledPruneEnabled": "false", "vulnerabilityScanEnabled": "false",
		"scheduledPruneInterval": "0 0 * * *", "autoHealMaxRestarts": "5",
	}
	var patches []map[string]string
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/agents/0/settings" {
			t.Fatalf("unexpected path %s", req.URL.Path)
		}
		switch req.Method {
		case http.MethodPatch:
			var body map[string]string
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			patches = append(patches, body)
			for k, v := range body {
				remote[k] = v
			}
		case http.MethodGet:
		default:
			t.Fatalf("unexpected method %s", req.Method)
		}
		var snapshot struct {
			Settings []map[string]string `json:"settings"`
		}
		for k, v := range remote {
			snapshot.Settings = append(snapshot.Settings, map[string]string{"key": k, "value": v})
		}
		data, err := json.Marshal(snapshot)
		if err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(string(data))), Request: req}, nil
	})
	api, err := client.New("https://arcane.example", "key", "test", client.WithHTTPClient(&http.Client{Transport: transport}))
	if err != nil {
		t.Fatal(err)
	}
	r := &environmentSettingsResource{client: api}
	s := testSchema(t, r)
	plan := func(values map[string]any) tfsdk.Plan {
		return tfsdk.Plan{Schema: s, Raw: testRaw(s, values)}
	}
	state := func() tfsdk.State { return tfsdk.State{Schema: s} }

	create := resource.CreateResponse{State: state()}
	r.Create(ctx, resource.CreateRequest{Plan: plan(map[string]any{
		"environment_id": "0", "scheduled_prune_enabled": true,
		"vulnerability_scan_enabled": false, "auto_heal_max_restarts": int64(3),
	})}, &create)
	if create.Diagnostics.HasError() {
		t.Fatal(create.Diagnostics)
	}
	want := map[string]string{"scheduledPruneEnabled": "true", "vulnerabilityScanEnabled": "false", "autoHealMaxRestarts": "3"}
	if len(patches) != 1 || !reflect.DeepEqual(patches[0], want) {
		t.Fatalf("create patches = %v", patches)
	}
	var id types.String
	create.Diagnostics.Append(create.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if create.Diagnostics.HasError() || id.ValueString() != "0" {
		t.Fatalf("id = %v, diagnostics = %v", id, create.Diagnostics)
	}
	var unconfigured types.String
	create.Diagnostics.Append(create.State.GetAttribute(ctx, path.Root("scheduled_prune_interval"), &unconfigured)...)
	if !unconfigured.IsNull() {
		t.Fatalf("unconfigured setting should remain null: %v", unconfigured)
	}

	remote["scheduledPruneEnabled"] = "false"
	remote["scheduledPruneInterval"] = "15 1 * * *"
	read := resource.ReadResponse{State: state()}
	r.Read(ctx, resource.ReadRequest{State: create.State}, &read)
	if read.Diagnostics.HasError() {
		t.Fatal(read.Diagnostics)
	}
	var drift types.Bool
	read.Diagnostics.Append(read.State.GetAttribute(ctx, path.Root("scheduled_prune_enabled"), &drift)...)
	if drift.ValueBool() {
		t.Fatal("refresh failed to detect drift")
	}
	update := resource.UpdateResponse{State: state()}
	r.Update(ctx, resource.UpdateRequest{State: read.State, Plan: plan(map[string]any{
		"environment_id": "0", "id": "0", "scheduled_prune_enabled": true,
		"vulnerability_scan_enabled": false,
	})}, &update)
	if update.Diagnostics.HasError() {
		t.Fatal(update.Diagnostics)
	}
	if len(patches) != 2 || !reflect.DeepEqual(patches[1], map[string]string{"scheduledPruneEnabled": "true"}) {
		t.Fatalf("update patches = %v", patches)
	}
	// Removing auto_heal_max_restarts relinquishes it without resetting Arcane.
	if remote["autoHealMaxRestarts"] != "3" {
		t.Fatal("removed setting was changed")
	}
	importState := resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: testRaw(s, nil)}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "0"}, &importState)
	if importState.Diagnostics.HasError() {
		t.Fatal(importState.Diagnostics)
	}
	imported := resource.ReadResponse{State: state()}
	r.Read(ctx, resource.ReadRequest{State: importState.State}, &imported)
	if imported.Diagnostics.HasError() {
		t.Fatal(imported.Diagnostics)
	}
	var interval types.String
	imported.Diagnostics.Append(imported.State.GetAttribute(ctx, path.Root("scheduled_prune_interval"), &interval)...)
	if interval.ValueString() != "15 1 * * *" {
		t.Fatalf("import did not populate remote settings: %v", interval)
	}
	remove := resource.UpdateResponse{State: state()}
	r.Update(ctx, resource.UpdateRequest{State: update.State, Plan: plan(map[string]any{
		"environment_id": "0", "id": "0", "vulnerability_scan_enabled": false,
	})}, &remove)
	if remove.Diagnostics.HasError() || len(patches) != 2 || remote["scheduledPruneEnabled"] != "true" {
		t.Fatalf("removal should leave Arcane unchanged: %v, %v", remove.Diagnostics, patches)
	}
}

func TestEnvironmentSettingsReadErrors(t *testing.T) {
	ctx := context.Background()
	for _, test := range []struct {
		name, body string
		status     int
	}{
		{"http error", `{}`, 403},
		{"invalid json", `{`, 200},
		{"missing setting", `{"settings":[]}`, 200},
		{"invalid boolean", `{"settings":[{"key":"scheduledPruneEnabled","value":"invalid"}]}`, 200},
	} {
		t.Run(test.name, func(t *testing.T) {
			transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: test.status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(test.body)), Request: req}, nil
			})
			api, err := client.New("https://arcane.example", "key", "test", client.WithHTTPClient(&http.Client{Transport: transport}))
			if err != nil {
				t.Fatal(err)
			}
			r := &environmentSettingsResource{client: api}
			s := testSchema(t, r)
			raw := testRaw(s, map[string]any{"environment_id": "0", "id": "0", "scheduled_prune_enabled": true})
			resp := resource.ReadResponse{State: tfsdk.State{Schema: s}}
			r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: raw}}, &resp)
			if !resp.Diagnostics.HasError() {
				t.Fatal("expected a diagnostic")
			}
		})
	}
}
