package acctest

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

func gitRepositoryAcceptanceConfig(settings Settings, linked bool, version int, description string) string {
	auth := `credential_id = arcane_git_credential.test.id`
	if !linked {
		auth = fmt.Sprintf(`
  auth_type         = var.git_auth_type
  username          = var.git_auth_type == "http" ? var.git_username : null
  token_wo          = var.git_auth_type == "http" ? var.git_secret : null
  ssh_key_wo        = var.git_auth_type == "ssh" ? var.git_secret : null
  secret_wo_version = %d
`, version)
	}
	prefix := Variables
	if settings.CanLinkCredential {
		prefix = CredentialConfig(settings.Name+"-credential", 1)
	}
	descriptionValue := "null"
	if description != "" {
		descriptionValue = fmt.Sprintf("%q", description)
	}
	return prefix + fmt.Sprintf(`
resource "arcane_git_repository" "test" {
  name        = %q
  url         = var.git_url
  description = %s
  %s
}
`, settings.Name, descriptionValue, auth)
}

func publicGitRepositoryConfig(settings Settings) string {
	return Variables + fmt.Sprintf(`
resource "arcane_git_repository" "test" {
  name = %q
  url  = var.git_url
}
`, settings.Name)
}

func testGitRepositories(t *testing.T, keys gitSSHKeys) {
	for _, transport := range Transports() {
		t.Run(transport, func(t *testing.T) {
			testGitRepository(t, transport, keys)
		})
	}
}

func testGitRepository(t *testing.T, transport string, keys gitSSHKeys) {
	settings := Setup(t, transport, keys)
	const address = "arcane_git_repository.test"
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttrSet(address, "id"),
		resource.TestCheckResourceAttr(address, "url", settings.URL),
		resource.TestCheckResourceAttr(address, "auth_type", settings.AuthType),
		settings.CheckConnection(address),
	}
	if settings.CanLinkCredential {
		checks = append(checks, resource.TestCheckResourceAttrPair(address, "credential_id", "arcane_git_credential.test", "id"))
	} else {
		checks = append(checks, resource.TestCheckResourceAttr(address, "has_token", "true"))
	}
	hasSecret := "has_token"
	if settings.AuthType == "ssh" {
		hasSecret = "has_ssh_key"
	}
	steps := []resource.TestStep{
		{
			Config: publicGitRepositoryConfig(settings),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(address, "auth_type", "none"),
				resource.TestCheckNoResourceAttr(address, "credential_id"),
			),
		},
		{
			Config: gitRepositoryAcceptanceConfig(settings, settings.CanLinkCredential, 1, "acceptance step 1") + `
data "arcane_git_repository" "existing" {
  id = arcane_git_repository.test.id
}
`,
			Check: resource.ComposeTestCheckFunc(append(checks,
				resource.TestCheckResourceAttrPair("data.arcane_git_repository.existing", "url", address, "url"),
				resource.TestCheckResourceAttrPair("data.arcane_git_repository.existing", "auth_type", address, "auth_type"),
			)...),
		},
		{
			ResourceName: address, ImportState: true, ImportStateVerify: true,
			ImportStateVerifyIgnore: []string{"secret_wo_version"},
		},
	}
	if settings.CanLinkCredential {
		steps = append(steps, resource.TestStep{
			Config: gitRepositoryAcceptanceConfig(settings, true, 1, "updated while linked"),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(address, "description", "updated while linked"),
				resource.TestCheckResourceAttrPair(address, "credential_id", "arcane_git_credential.test", "id"),
				settings.CheckConnection(address),
			),
		})
	}
	steps = append(steps,
		resource.TestStep{
			Config: gitRepositoryAcceptanceConfig(settings, false, 2, "acceptance step 2"),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(address, "auth_type", settings.AuthType),
				resource.TestCheckResourceAttr(address, hasSecret, "true"),
				resource.TestCheckResourceAttr(address, "secret_wo_version", "2"),
				resource.TestCheckNoResourceAttr(address, "token_wo"),
				resource.TestCheckNoResourceAttr(address, "ssh_key_wo"),
				settings.CheckConnection(address),
			),
		},
		resource.TestStep{
			Config: gitRepositoryAcceptanceConfig(settings, false, 3, "acceptance step 3"),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(address, "description", "acceptance step 3"),
				resource.TestCheckResourceAttr(address, "secret_wo_version", "3"),
				settings.CheckConnection(address),
			),
		},
		resource.TestStep{
			Config: gitRepositoryAcceptanceConfig(settings, false, 3, ""),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckNoResourceAttr(address, "description"),
				settings.CheckConnection(address),
			),
		},
		resource.TestStep{
			ResourceName: address, ImportState: true, ImportStateVerify: true,
			ImportStateVerifyIgnore: []string{"secret_wo_version"},
		},
		resource.TestStep{
			Config: publicGitRepositoryConfig(settings),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(address, "auth_type", "none"),
				resource.TestCheckResourceAttr(address, "has_token", "false"),
				resource.TestCheckResourceAttr(address, "has_ssh_key", "false"),
			),
		},
	)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProviderFactories(),
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_11_0)},
		CheckDestroy:             settings.CheckDestroy,
		Steps:                    steps,
	})
}
