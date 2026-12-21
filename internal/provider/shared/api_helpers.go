package shared

import (
	"fmt"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/oapi-codegen/nullable"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
)

func ConfigureAPIClient(req resource.ConfigureRequest, resp *resource.ConfigureResponse) *client.ClientWithResponses {
	return configureAPIClient(req.ProviderData, &resp.Diagnostics)
}

func ConfigureDataSourceClient(req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) *client.ClientWithResponses {
	return configureAPIClient(req.ProviderData, &resp.Diagnostics)
}

func configureAPIClient(data any, diagnostics *diag.Diagnostics) *client.ClientWithResponses {
	if data == nil {
		return nil
	}
	apiClient, ok := data.(*client.ClientWithResponses)
	if !ok {
		diagnostics.AddError("Unexpected Provider Data", fmt.Sprintf("Expected an Arcane API client, got %T.", data))
	}
	return apiClient
}

// SetString assigns a string to an optional generated string or string enum.
func SetString[T ~string](field **T, value string) {
	converted := T(value)
	*field = &converted
}

func SetNullableString[T ~string](field *nullable.Nullable[T], value string) {
	field.Set(T(value))
}

// StringListValue converts an API string slice to a Terraform list.
// Arcane may omit an empty list in its response.
func StringListValue(values []string) types.List {
	elements := make([]attr.Value, len(values))
	for i, value := range values {
		elements[i] = types.StringValue(value)
	}
	return types.ListValueMust(types.StringType, elements)
}

// DataSourceSelector validates the mutually exclusive ID and name inputs.
func DataSourceSelector(id, name types.String) (string, string, error) {
	if id.IsUnknown() || name.IsUnknown() {
		return "", "", fmt.Errorf("lookup id or name must be known")
	}
	if id.IsNull() == name.IsNull() {
		return "", "", fmt.Errorf("specify exactly one of id or name")
	}
	if !id.IsNull() {
		if id.ValueString() == "" {
			return "", "", fmt.Errorf("a non-empty id is required")
		}
		return "id", id.ValueString(), nil
	}
	if name.ValueString() == "" {
		return "", "", fmt.Errorf("a non-empty name is required")
	}
	return "name", name.ValueString(), nil
}

func CheckAPIResponse(operation string, response interface{ StatusCode() int }, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	status := response.StatusCode()
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return fmt.Errorf("%s: Arcane returned HTTP %d (%s)", operation, status, http.StatusText(status))
	}
	return nil
}
