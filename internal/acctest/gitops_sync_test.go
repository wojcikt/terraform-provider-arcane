package acctest

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func testGitOpsSync(t *testing.T, keys gitSSHKeys) {
	settings := Setup(t, "http", keys)
	const address = "arcane_gitops_sync.test"
	config := func(name string, interval int) string {
		return gitRepositoryAcceptanceConfig(settings, false, 1, "") + fmt.Sprintf(`
resource "arcane_gitops_sync" "test" {
  environment_id  = "0"
  name            = %q
  repository_id   = arcane_git_repository.test.id
  branch          = "main"
  compose_path    = "compose.yaml"
  auto_sync       = false
  sync_interval   = %d
  redeploy_policy = "never"
}
data "arcane_gitops_sync" "existing" {
  environment_id = arcane_gitops_sync.test.environment_id
  id             = arcane_gitops_sync.test.id
}
`, name, interval)
	}
	importID := func(state *terraform.State) (string, error) {
		rs := state.RootModule().Resources[address]
		if rs == nil || rs.Primary == nil || rs.Primary.ID == "" {
			return "", fmt.Errorf("GitOps sync is missing from state")
		}
		return rs.Primary.Attributes["environment_id"] + "/" + rs.Primary.ID, nil
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProviderFactories(),
		CheckDestroy:             settings.CheckDestroy,
		Steps: []resource.TestStep{
			{
				Config: config(settings.Name, 5),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(address, "id"),
					resource.TestCheckResourceAttr(address, "environment_id", "0"),
					resource.TestCheckResourceAttr(address, "mode", "deploy"),
					resource.TestCheckResourceAttr(address, "sync_interval", "5"),
					resource.TestCheckResourceAttr(address, "last_sync_status", "success"),
					resource.TestCheckResourceAttrSet(address, "last_sync_commit"),
					resource.TestCheckResourceAttrPair("data.arcane_gitops_sync.existing", "branch", address, "branch"),
					resource.TestCheckResourceAttrPair("data.arcane_gitops_sync.existing", "environment_id", address, "environment_id"),
				),
			},
			{
				Config: config(settings.Name+"-updated", 10),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "name", settings.Name+"-updated"),
					resource.TestCheckResourceAttr(address, "sync_interval", "10"),
				),
			},
			{ResourceName: address, ImportState: true, ImportStateIdFunc: importID, ImportStateVerify: true},
		},
	})
}
