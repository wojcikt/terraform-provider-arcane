package shared

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
)

func TestConfigureClients(t *testing.T) {
	api := &client.ClientWithResponses{}
	for _, tt := range []struct {
		name string
		data any
		want *client.ClientWithResponses
		err  bool
	}{
		{"nil", nil, nil, false},
		{"wrong type", "wrong", nil, true},
		{"client", api, api, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var res resource.ConfigureResponse
			got := ConfigureAPIClient(resource.ConfigureRequest{ProviderData: tt.data}, &res)
			if got != tt.want || res.Diagnostics.HasError() != tt.err {
				t.Fatalf("resource client %v, diagnostics %v", got, res.Diagnostics)
			}
			var data datasource.ConfigureResponse
			got = ConfigureDataSourceClient(datasource.ConfigureRequest{ProviderData: tt.data}, &data)
			if got != tt.want || data.Diagnostics.HasError() != tt.err {
				t.Fatalf("data source client %v, diagnostics %v", got, data.Diagnostics)
			}
		})
	}
}
