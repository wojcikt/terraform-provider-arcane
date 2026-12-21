variable "git_token" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "arcane_git_credential" "deploy" {
  name           = "GitHub deploy"
  host           = "github.com"
  auth_type      = "http"
  token          = var.git_token
  secret_version = 1
}
