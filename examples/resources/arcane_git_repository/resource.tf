resource "arcane_git_repository" "public" {
  name = "Public configuration"
  url  = "https://github.com/example/public-config.git"
}

resource "arcane_git_repository" "private" {
  name          = "Private configuration"
  url           = "https://github.com/example/private-config.git"
  credential_id = arcane_git_credential.deploy.id
}

resource "arcane_git_credential" "deploy" {
  name              = "GitHub deploy"
  host              = "github.com"
  auth_type         = "http"
  token_wo          = var.git_token
  secret_wo_version = 1
}

variable "git_token" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "arcane_git_repository" "inline" {
  name              = "Inline configuration"
  url               = "https://github.com/example/inline-config.git"
  auth_type         = "http"
  username          = "git"
  token_wo          = var.git_token
  secret_wo_version = 1
}
