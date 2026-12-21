data "arcane_git_repository" "existing" {
  id = var.repository_id
}

variable "repository_id" {
  type = string
}
