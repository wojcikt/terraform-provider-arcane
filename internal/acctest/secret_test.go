package acctest

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
)

func testSecret(t *testing.T) {
	api, err := client.New(os.Getenv("ARCANE_ENDPOINT"), os.Getenv("ARCANE_API_KEY"), "acceptance")
	if err != nil {
		t.Fatal(err)
	}
	key := "TF_ACC_" + strings.ToUpper(rand.Text())
	t.Setenv("TF_VAR_secret_value", "first-test-value")
	const address = "arcane_secret.test"
	config := func(version int, inject bool) string {
		return fmt.Sprintf(`
provider "arcane" {}
variable "secret_value" {
  type = string
  sensitive = true
  ephemeral = true
}
resource "arcane_secret" "test" {
  key = %q
  value_wo = var.secret_value
  value_wo_version = %d
  inject_into_containers = %t
}
data "arcane_secret" "by_id" {
  id = arcane_secret.test.id
}
data "arcane_secret" "by_key" {
  key = arcane_secret.test.key
}
`, key, version, inject)
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProviderFactories(),
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_11_0)},
		CheckDestroy: func(state *terraform.State) error {
			result, err := api.ListVariablesWithResponse(context.Background())
			if err != nil {
				return err
			}
			if result.JSON200 == nil || !result.JSON200.Success {
				return fmt.Errorf("could not list variables")
			}
			for _, v := range result.JSON200.Data.GetOrEmpty() {
				if v.Key != nil && *v.Key == key {
					return fmt.Errorf("secret still exists")
				}
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: config(1, false),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "key", key),
					resource.TestCheckResourceAttr(address, "all_environments", "true"),
					resource.TestCheckResourceAttrPair("data.arcane_secret.by_id", "id", address, "id"),
					resource.TestCheckResourceAttrPair("data.arcane_secret.by_key", "id", address, "id"),
					resource.TestCheckNoResourceAttr(address, "value_wo"),
				),
			},
			{
				PreConfig: func() { t.Setenv("TF_VAR_secret_value", "second-test-value") },
				Config:    config(2, true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "value_wo_version", "2"),
					resource.TestCheckResourceAttr(address, "inject_into_containers", "true"),
					resource.TestCheckNoResourceAttr(address, "value_wo"),
				),
			},
			{ResourceName: address, ImportState: true, ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{"value_wo_version"}},
		},
	})
}
