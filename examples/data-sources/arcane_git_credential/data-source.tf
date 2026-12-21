data "arcane_git_credential" "existing" {
  id = var.credential_id
}

variable "credential_id" {
  type = string
}
