resource "arcane_gitops_sync" "deploy" {
  environment_id = "0"
  name           = "Application"
  repository_id  = arcane_git_repository.app.id
  branch         = "main"
  compose_path   = "deploy/compose.yaml"
  auto_sync      = true
  sync_interval  = 5
}

resource "arcane_git_repository" "app" {
  name = "Application configuration"
  url  = "https://github.com/example/app-config.git"
}
