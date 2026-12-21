resource "arcane_environment_settings" "local" {
  environment_id              = "0"
  scheduled_prune_enabled     = true
  scheduled_prune_interval    = "0 3 * * 0"
  prune_container_mode        = "stopped"
  prune_image_mode            = "dangling"
  prune_volume_mode           = "none"
  prune_network_mode          = "unused"
  prune_build_cache_mode      = "none"
  vulnerability_scan_enabled  = true
  vulnerability_scan_interval = "0 2 * * *"
  polling_enabled             = true
  polling_interval            = "0 * * * *"
}
