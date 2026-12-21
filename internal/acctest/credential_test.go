package acctest

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

func testGitCredentials(t *testing.T, keys gitSSHKeys) {
	for _, transport := range Transports() {
		t.Run(transport, func(t *testing.T) {
			testGitCredential(t, transport, keys)
		})
	}
}

func testGitCredential(t *testing.T, transport string, keys gitSSHKeys) {
	settings := Setup(t, transport, keys)
	const address = "arcane_git_credential.test"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProviderFactories(),
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_11_0)},
		CheckDestroy:             settings.CheckDestroy,
		Steps: []resource.TestStep{
			{
				Config: CredentialConfig(settings.Name, 1) + `
data "arcane_git_credential" "existing" {
  id = arcane_git_credential.test.id
}
data "arcane_git_credential" "by_name" {
  name = arcane_git_credential.test.name
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(address, "id"),
					resource.TestCheckResourceAttr(address, "host", settings.Host),
					resource.TestCheckResourceAttr(address, "auth_type", settings.AuthType),
					resource.TestCheckResourceAttrPair("data.arcane_git_credential.existing", "host", address, "host"),
					resource.TestCheckResourceAttrPair("data.arcane_git_credential.existing", "auth_type", address, "auth_type"),
					resource.TestCheckResourceAttrPair("data.arcane_git_credential.by_name", "id", address, "id"),
					resource.TestCheckNoResourceAttr(address, "token_wo"),
					resource.TestCheckNoResourceAttr(address, "ssh_key_wo"),
					resource.TestCheckNoResourceAttr(address, "ssh_key_passphrase_wo"),
				),
			},
			{
				Config: CredentialConfig(settings.Name+"-updated", 2),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "name", settings.Name+"-updated"),
					resource.TestCheckResourceAttr(address, "secret_wo_version", "2"),
				),
			},
			{
				ResourceName: address, ImportState: true, ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{"secret_wo_version"},
			},
		},
	})
}
