data "arcane_backup_s3_destination" "existing" {
  id = var.destination_id
}

variable "destination_id" {
  type = string
}
