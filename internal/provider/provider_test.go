package provider

import (
	"context"
	"slices"
	"sort"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
)

func TestRegisteredTypes(t *testing.T) {
	ctx := context.Background()
	p := New("test")()
	var resources, sources []string
	for _, factory := range p.Resources(ctx) {
		var resp resource.MetadataResponse
		factory().Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "arcane"}, &resp)
		resources = append(resources, resp.TypeName)
	}
	for _, factory := range p.DataSources(ctx) {
		var resp datasource.MetadataResponse
		factory().Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "arcane"}, &resp)
		sources = append(sources, resp.TypeName)
	}
	sort.Strings(resources)
	sort.Strings(sources)
	wantResources := []string{"arcane_backup_s3_destination", "arcane_environment_settings", "arcane_git_credential", "arcane_git_repository", "arcane_gitops_sync", "arcane_secret"}
	wantSources := []string{"arcane_backup_s3_destination", "arcane_git_credential", "arcane_git_repository", "arcane_gitops_sync", "arcane_secret"}
	if !slices.Equal(resources, wantResources) {
		t.Errorf("resources = %v, want %v", resources, wantResources)
	}
	if !slices.Equal(sources, wantSources) {
		t.Errorf("data sources = %v, want %v", sources, wantSources)
	}
}

func TestProviderMetadata(t *testing.T) {
	t.Parallel()

	p := New("1.2.3")()
	var resp provider.MetadataResponse
	p.Metadata(context.Background(), provider.MetadataRequest{}, &resp)

	if resp.TypeName != "arcane" {
		t.Errorf("TypeName = %q, want %q", resp.TypeName, "arcane")
	}
	if resp.Version != "1.2.3" {
		t.Errorf("Version = %q, want %q", resp.Version, "1.2.3")
	}
}

func TestProviderSchema(t *testing.T) {
	t.Parallel()

	p := New("test")()
	var resp provider.SchemaResponse
	p.Schema(context.Background(), provider.SchemaRequest{}, &resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if _, ok := resp.Schema.Attributes["endpoint"]; !ok {
		t.Error("expected schema to define 'endpoint' attribute")
	}

	apiKeyAttr, ok := resp.Schema.Attributes["api_key"]
	if !ok {
		t.Fatal("expected schema to define 'api_key' attribute")
	}
	if !apiKeyAttr.IsSensitive() {
		t.Error("expected 'api_key' attribute to be sensitive")
	}
}

func makeConfig(t *testing.T, p provider.Provider, values map[string]tftypes.Value) tfsdk.Config {
	t.Helper()

	var schemaResp provider.SchemaResponse
	p.Schema(context.Background(), provider.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("schema error: %v", schemaResp.Diagnostics)
	}

	objType := tftypes.Object{
		AttributeTypes: map[string]tftypes.Type{
			"endpoint": tftypes.String,
			"api_key":  tftypes.String,
		},
	}

	return tfsdk.Config{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(objType, values),
	}
}

func requireConfiguredClient(t *testing.T, data any, endpoint string) *client.ClientWithResponses {
	t.Helper()
	c, ok := data.(*client.ClientWithResponses)
	if !ok || c == nil {
		t.Fatalf("expected *client.ClientWithResponses in ResourceData, got %T", data)
	}
	transport, ok := c.ClientInterface.(*client.Client)
	if !ok || transport == nil {
		t.Fatalf("expected *client.Client, got %T", c.ClientInterface)
	}
	if want := endpoint + "/"; transport.Server != want {
		t.Errorf("Server = %q, want %q", transport.Server, want)
	}
	return c
}

func TestProviderConfigure(t *testing.T) {
	t.Run("explicit config", func(t *testing.T) {
		t.Setenv(envEndpoint, "")
		t.Setenv(envAPIKey, "")

		p := New("0.1.0")()
		cfg := makeConfig(t, p, map[string]tftypes.Value{
			"endpoint": tftypes.NewValue(tftypes.String, "https://arcane.example.com/api/"),
			"api_key":  tftypes.NewValue(tftypes.String, "test-key"),
		})

		var resp provider.ConfigureResponse
		p.Configure(context.Background(), provider.ConfigureRequest{Config: cfg}, &resp)

		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
		}

		c := requireConfiguredClient(t, resp.ResourceData, "https://arcane.example.com/api")
		if resp.DataSourceData != c || resp.EphemeralResourceData != c {
			t.Error("expected DataSourceData and EphemeralResourceData to share the initialized client")
		}
	})

	t.Run("env var fallback", func(t *testing.T) {
		t.Setenv(envEndpoint, "https://env.example.com/api")
		t.Setenv(envAPIKey, "env-key")

		p := New("0.1.0")()
		cfg := makeConfig(t, p, map[string]tftypes.Value{
			"endpoint": tftypes.NewValue(tftypes.String, nil),
			"api_key":  tftypes.NewValue(tftypes.String, nil),
		})

		var resp provider.ConfigureResponse
		p.Configure(context.Background(), provider.ConfigureRequest{Config: cfg}, &resp)

		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
		}

		requireConfiguredClient(t, resp.ResourceData, "https://env.example.com/api")
	})

	t.Run("missing values return diagnostics", func(t *testing.T) {
		t.Setenv(envEndpoint, "")
		t.Setenv(envAPIKey, "")

		p := New("0.1.0")()
		cfg := makeConfig(t, p, map[string]tftypes.Value{
			"endpoint": tftypes.NewValue(tftypes.String, nil),
			"api_key":  tftypes.NewValue(tftypes.String, nil),
		})

		var resp provider.ConfigureResponse
		p.Configure(context.Background(), provider.ConfigureRequest{Config: cfg}, &resp)

		if !resp.Diagnostics.HasError() {
			t.Fatal("expected error diagnostics when endpoint and api_key are missing")
		}
		if got := resp.Diagnostics.ErrorsCount(); got != 2 {
			t.Errorf("ErrorsCount() = %d, want 2", got)
		}
	})

	t.Run("invalid endpoint returns diagnostics", func(t *testing.T) {
		t.Setenv(envEndpoint, "")
		t.Setenv(envAPIKey, "")

		p := New("0.1.0")()
		cfg := makeConfig(t, p, map[string]tftypes.Value{
			"endpoint": tftypes.NewValue(tftypes.String, "not-a-url"),
			"api_key":  tftypes.NewValue(tftypes.String, "test-key"),
		})

		var resp provider.ConfigureResponse
		p.Configure(context.Background(), provider.ConfigureRequest{Config: cfg}, &resp)

		if !resp.Diagnostics.HasError() {
			t.Fatal("expected error diagnostics for invalid endpoint")
		}
	})
}
