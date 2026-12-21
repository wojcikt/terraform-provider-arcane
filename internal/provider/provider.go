package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/backup_s3_destination"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/environment_settings"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/git_credential"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/git_repository"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/gitops_sync"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/secret"
)

const (
	envEndpoint = "ARCANE_ENDPOINT"
	envAPIKey   = "ARCANE_API_KEY"
)

// Ensure ArcaneProvider satisfies the Plugin Framework provider interface.
var _ provider.Provider = &ArcaneProvider{}

// ArcaneProvider defines the provider implementation.
type ArcaneProvider struct {
	version string
}

// ArcaneProviderModel describes the provider configuration data model.
type ArcaneProviderModel struct {
	Endpoint types.String `tfsdk:"endpoint"`
	APIKey   types.String `tfsdk:"api_key"`
}

// New returns a provider constructor using the supplied version string.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &ArcaneProvider{
			version: version,
		}
	}
}

// Metadata sets the provider type name and version.
func (p *ArcaneProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "arcane"
	resp.Version = p.version
}

// Schema defines the provider-level configuration schema.
func (p *ArcaneProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage Arcane resources, including Git credentials and repositories.",
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				MarkdownDescription: "Arcane API base URL (for example, `https://arcane.example.com/api`). May also be set via the `ARCANE_ENDPOINT` environment variable.",
				Optional:            true,
			},
			"api_key": schema.StringAttribute{
				MarkdownDescription: "Arcane API key sent in the `X-Api-Key` header. May also be set via the `ARCANE_API_KEY` environment variable.",
				Optional:            true,
				Sensitive:           true,
			},
		},
	}
}

// Configure resolves provider settings and initializes the Arcane API client.
func (p *ArcaneProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config ArcaneProviderModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if config.Endpoint.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("endpoint"),
			"Unknown Arcane API Endpoint",
			"The provider cannot create the Arcane API client because there is an unknown configuration value for the Arcane API endpoint. Either target apply the source of the value first, set the value statically in the configuration, or use the ARCANE_ENDPOINT environment variable.",
		)
	}

	if config.APIKey.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("api_key"),
			"Unknown Arcane API Key",
			"The provider cannot create the Arcane API client because there is an unknown configuration value for the Arcane API key. Either target apply the source of the value first, set the value statically in the configuration, or use the ARCANE_API_KEY environment variable.",
		)
	}

	if resp.Diagnostics.HasError() {
		return
	}

	endpoint := os.Getenv(envEndpoint)
	if !config.Endpoint.IsNull() {
		endpoint = config.Endpoint.ValueString()
	}

	apiKey := os.Getenv(envAPIKey)
	if !config.APIKey.IsNull() {
		apiKey = config.APIKey.ValueString()
	}

	if endpoint == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("endpoint"),
			"Missing Arcane API Endpoint",
			"The provider cannot create the Arcane API client because the endpoint is missing. Set the endpoint value in the provider configuration or use the ARCANE_ENDPOINT environment variable.",
		)
	}

	if apiKey == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("api_key"),
			"Missing Arcane API Key",
			"The provider cannot create the Arcane API client because the API key is missing. Set the api_key value in the provider configuration or use the ARCANE_API_KEY environment variable.",
		)
	}

	if resp.Diagnostics.HasError() {
		return
	}

	apiClient, err := client.New(endpoint, apiKey, p.version)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Create Arcane API Client",
			"An unexpected error occurred when creating the Arcane API client: "+err.Error(),
		)
		return
	}

	resp.DataSourceData = apiClient
	resp.ResourceData = apiClient
	resp.EphemeralResourceData = apiClient
}

// Resources returns the resources implemented by the provider.
func (p *ArcaneProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		backup_s3_destination.NewBackupS3DestinationResource,
		git_credential.NewGitCredentialResource,
		git_repository.NewGitRepositoryResource,
		gitops_sync.NewGitOpsSyncResource,
		environment_settings.NewResource,
		secret.NewResource,
	}
}

// DataSources returns the data sources implemented by the provider.
func (p *ArcaneProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		backup_s3_destination.NewBackupS3DestinationDataSource,
		git_credential.NewGitCredentialDataSource,
		git_repository.NewGitRepositoryDataSource,
		gitops_sync.NewGitOpsSyncDataSource,
		secret.NewDataSource,
	}
}
