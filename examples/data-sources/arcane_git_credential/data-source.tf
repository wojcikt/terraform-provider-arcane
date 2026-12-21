data "arcane_git_credential" "existing" {
  id = var.credential_id
}

data "arcane_git_credential" "by_name" {
  name = var.credential_name
}

variable "credential_id" {
  type = string
}

variable "credential_name" {
  type = string
}
