variable "s3_secret_access_key" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "arcane_backup_s3_destination" "backups" {
  name                         = "Production backups"
  bucket                       = "production-arcane-backups"
  region                       = "us-east-1"
  access_key_id                = "EXAMPLE_ACCESS_KEY_ID"
  secret_access_key_wo         = var.s3_secret_access_key
  prefix                       = "arcane"
  secret_access_key_wo_version = 1
}
