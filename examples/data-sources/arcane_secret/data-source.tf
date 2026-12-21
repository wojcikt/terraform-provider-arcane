data "arcane_secret" "by_id" {
  id = var.secret_id
}

data "arcane_secret" "by_key" {
  key = "DB_PASSWORD"
}

variable "secret_id" {
  type = string
}
