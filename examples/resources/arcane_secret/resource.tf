variable "database_password" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "arcane_secret" "database" {
  key              = "DB_PASSWORD"
  value_wo         = var.database_password
  value_wo_version = 1

  # Omit environment_ids to target all environments.
  environment_ids        = ["0"]
  inject_into_containers = false
}
