data "arcane_gitops_sync" "existing" {
  environment_id = var.environment_id
  id             = var.sync_id
}

variable "environment_id" {
  type = string
}

variable "sync_id" {
  type = string
}
