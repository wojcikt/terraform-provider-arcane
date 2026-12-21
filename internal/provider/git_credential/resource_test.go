package git_credential

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
)

type credentialTransport func(*http.Request) (*http.Response, error)

func (f credentialTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func credentialTestState(t *testing.T, r *gitCredentialResource) (tfsdk.State, gitCredentialModel) {
	t.Helper()
	ctx := context.Background()
	var schema resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schema)
	model := gitCredentialModel{
		ID: types.StringValue("cred"), Name: types.StringValue("deploy"),
		Host: types.StringValue("git.example"), AuthType: types.StringValue("http"),
		SecretWoVersion: types.Int64Value(1),
	}
	state := tfsdk.State{Schema: schema.Schema}
	if diags := state.Set(ctx, &model); diags.HasError() {
		t.Fatal(diags)
	}
	return state, model
}

func TestCredentialReadMissingAndFailedLists(t *testing.T) {
	for _, tt := range []struct {
		name               string
		status             int
		body               string
		wantError, removed bool
	}{
		{"HTTP failure", 503, `{"success":false}`, true, false},
		{"unsuccessful response", 200, `{"success":false,"data":[]}`, true, false},
		{"missing credential", 200, `{"success":true,"data":[]}`, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			transport := credentialTransport(func(req *http.Request) (*http.Response, error) {
				if req.Method != http.MethodGet || req.URL.Path != "/api/gitops/credentials" {
					t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
				}
				return &http.Response{StatusCode: tt.status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(tt.body))}, nil
			})
			api, err := client.New("http://arcane.test/api", "test", "test", client.WithHTTPClient(&http.Client{Transport: transport}))
			if err != nil {
				t.Fatal(err)
			}
			r := &gitCredentialResource{client: api}
			state, _ := credentialTestState(t, r)
			resp := resource.ReadResponse{State: state}
			r.Read(context.Background(), resource.ReadRequest{State: state}, &resp)
			if resp.Diagnostics.HasError() != tt.wantError || resp.State.Raw.IsNull() != tt.removed {
				t.Fatalf("diagnostics %v, state %v", resp.Diagnostics, resp.State.Raw)
			}
			if tt.wantError && !reflect.DeepEqual(resp.State.Raw, state.Raw) {
				t.Fatal("failed read changed state")
			}
		})
	}
}

func TestCredentialNoOpUpdate(t *testing.T) {
	ctx := context.Background()
	transport := credentialTransport(func(req *http.Request) (*http.Response, error) {
		t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
		return nil, nil
	})
	api, err := client.New("http://arcane.test/api", "test", "test", client.WithHTTPClient(&http.Client{Transport: transport}))
	if err != nil {
		t.Fatal(err)
	}
	r := &gitCredentialResource{client: api}
	state, model := credentialTestState(t, r)
	model.ID = types.StringUnknown()
	plan := tfsdk.Plan{Schema: state.Schema}
	if diags := plan.Set(ctx, &model); diags.HasError() {
		t.Fatal(diags)
	}
	resp := resource.UpdateResponse{State: state}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state, Config: tfsdk.Config{Schema: state.Schema, Raw: plan.Raw}}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	var result gitCredentialModel
	if diags := resp.State.Get(ctx, &result); diags.HasError() {
		t.Fatal(diags)
	}
	if !result.ID.Equal(types.StringValue("cred")) || !result.TokenWo.IsNull() {
		t.Fatalf("unexpected state: %#v", result)
	}
}
