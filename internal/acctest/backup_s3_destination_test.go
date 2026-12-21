package acctest

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
)

func testBackupS3Destination(t *testing.T) {
	api, err := client.New(os.Getenv("ARCANE_ENDPOINT"), os.Getenv("ARCANE_API_KEY"), "acceptance")
	if err != nil {
		t.Fatal(err)
	}
	const address = "arcane_backup_s3_destination.test"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProviderFactories(),
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_11_0)},
		CheckDestroy:             (Settings{api: api}).CheckDestroy,
		Steps: []resource.TestStep{
			{
				Config: backupS3DestinationConfig("garage:3900", "test", "backups", 1, true) + `
data "arcane_backup_s3_destination" "existing" {
  id = arcane_backup_s3_destination.test.id
}
data "arcane_backup_s3_destination" "by_name" {
  name = arcane_backup_s3_destination.test.name
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(address, "id"),
					resource.TestCheckResourceAttr(address, "bucket", "arcane-backups"),
					resource.TestCheckResourceAttr(address, "secret_configured", "true"),
					resource.TestCheckResourceAttrPair("data.arcane_backup_s3_destination.existing", "bucket", address, "bucket"),
					resource.TestCheckResourceAttrPair("data.arcane_backup_s3_destination.existing", "secret_configured", address, "secret_configured"),
					resource.TestCheckResourceAttrPair("data.arcane_backup_s3_destination.by_name", "id", address, "id"),
					resource.TestCheckNoResourceAttr(address, "secret_access_key_wo"),
				),
			},
			{
				Config: backupS3DestinationConfig("garage:3900", "updated", "other", 1, false),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "name", "updated"),
					resource.TestCheckResourceAttr(address, "prefix", "other"),
					resource.TestCheckResourceAttr(address, "secret_configured", "true"),
				),
			},
			{
				Config: backupS3DestinationConfig("http://garage:3900", "updated", "other", 2, true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "endpoint", "http://garage:3900"),
					resource.TestCheckResourceAttr(address, "secret_access_key_wo_version", "2"),
					resource.TestCheckNoResourceAttr(address, "secret_access_key_wo"),
				),
			},
			{
				ResourceName: address, ImportState: true, ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{"secret_access_key_wo_version"},
			},
		},
	})
}

func backupS3DestinationConfig(endpoint, name, prefix string, version int, withSecret bool) string {
	secret := "null"
	if withSecret {
		secret = "var.s3_secret_access_key"
	}
	return fmt.Sprintf(`
provider "arcane" {}
variable "s3_access_key_id" { type = string }
variable "s3_bucket" { type = string }
variable "s3_region" { type = string }
variable "s3_secret_access_key" {
  type      = string
  sensitive = true
  ephemeral = true
}
resource "arcane_backup_s3_destination" "test" {
  name              = %q
  endpoint          = %q
  bucket            = var.s3_bucket
  region            = var.s3_region
  access_key_id     = var.s3_access_key_id
  secret_access_key_wo = %s
  prefix            = %q
  use_ssl           = false
  force_path_style  = true
  secret_access_key_wo_version = %d
}
`, name, endpoint, secret, prefix, version)
}
