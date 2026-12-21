data "arcane_backup_s3_destination" "existing" {
  id = var.destination_id
}

data "arcane_backup_s3_destination" "by_name" {
  name = var.destination_name
}

variable "destination_id" {
  type = string
}

variable "destination_name" {
  type = string
}
