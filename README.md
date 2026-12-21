# terraform-provider-arcane

Custom Terraform provider for [Arcane](https://getarcane.app), built
with the Plugin Framework v6 and an OpenAPI 3.1 client generated with
`oapi-codegen` v2.

## Requirements

- [mise](https://mise.jdx.dev) (pins Go, Terraform, Node.js, and development tools)
- Docker with Compose for local Arcane development and spec updates

Trust and install the pinned toolchain:

```bash
mise trust
mise install
```

Install the Git pre-commit hooks with

```bash
mise exec -- prek install
```

The hooks scan staged changes for secrets with gitleaks and format Go files
with gofmt. If formatting changes a file, stage it again before committing.
Run the hooks manually with `mise exec -- prek run --all-files`.

## Common tasks

```bash
mise run generate       # Regenerate the Go client and Terraform bindings
mise run openapi:fetch  # Export the spec from the pinned Arcane image
mise run docs           # Generate docs/ with tfplugindocs
mise run docs:check     # Validate docs/ with tfplugindocs
mise run lint           # Run golangci-lint and go vet
mise run test           # Run unit tests with -race
mise run build          # Build dist/terraform-provider-arcane
mise run install-local  # Build into ~/.local/bin/terraform-provider-arcane
```

## Local development with Terraform (`dev_overrides`)

1. Install the provider binary locally:

   ```bash
   mise run install-local
   ```

2. Add a `dev_overrides` block to `~/.terraformrc`:

   ```hcl
   provider_installation {
     dev_overrides {
       "wojcikt/arcane" = "/absolute/path/to/.local/bin"
     }
     direct {}
   }
   ```

3. Use the provider in a test config:

   ```hcl
   terraform {
     required_providers {
       arcane = {
         source = "wojcikt/arcane"
       }
     }
   }

   provider "arcane" {
     endpoint = "https://arcane.example.com/api"
     # api_key can also be passed via ARCANE_API_KEY
   }
   ```

## Updating the OpenAPI spec

Change `ARCANE_IMAGE` in `mise.toml` to upgrade the local release. Then run

```bash
mise run openapi:fetch
mise run generate
```

The first task exports, sorts, and filters the OpenAPI spec from the pinned image.
It also removes the local server URL with `internal/client/openapi-overlay.yaml`.
The second generates the Go client and Terraform bindings. Generated Go files
are checked in. Commit the regenerated files with changes to the spec or
bindings. Generation uses the checked-in spec without Docker.

The checked-in spec keeps the operation IDs listed in
`internal/client/openapi-filter.yaml` and removes unused components. When adding an
operation, update that filter, then fetch and generate again.

## Terraform code generation

`internal/cmd/codegen/provider.yaml` describes resource and data source schemas,
OpenAPI operations, and field mappings. Run `mise run generate` after changing
the mappings or the spec, and commit the regenerated bindings.

Each attribute declares its Terraform type and mode. Go names come from the
Terraform name, such as `auth_type` becoming `AuthType` and `ssh_key`
becoming `SSHKey`. API names default to lower camel case. Use `api` when the
names differ, as with `git_provider` and `provider`.

The `read` mapping selects the client field representation, such as
`string_ptr` or `nullable_string`. The client field name is derived from the
API name and can be overridden with `read_field`. The `send` policy selects
`create`, `update`, or `both`. Updates omit unchanged fields and send JSON
null for values cleared in the plan. Defaults and replacement behavior are
declared with `default` and `replace`. The client response type defaults to
the resource or data source Go name and can be set with `response_type`.

Generated resources and data sources live under
`internal/provider/<terraform-name>/`, such as `internal/provider/git_credential/`.
A resource and data source with the same Terraform name share a package. Keep
their handwritten hooks and unit tests in that package. Generated resource
registration lives in `internal/provider/registration_gen.go`. Handwritten
resources are registered in `internal/provider/provider.go`. The generator uses `goimports` to
remove unused imports and format generated files.

Authentication and other API-specific behavior remain in handwritten hooks
under `internal/provider`. Write-only values are supplied through these hooks
and cleared from state. The generator supports string, bool, int64, and string
list attributes, CRUD operations with an HTTP 200 success envelope, and
ID-based reads. A resource can declare a required, replacement-only `scope`
attribute for APIs that use an additional path parameter. Scoped resources
import using `scope-value/id`.

## Data sources

The `arcane_git_credential` and `arcane_backup_s3_destination` data sources
accept exactly one of `id` or `name`. Name matching is exact and
case-sensitive. The `arcane_git_repository` data source requires `id`, and
`arcane_gitops_sync` requires `id` and `environment_id`.
Name lookups use list endpoints and require the corresponding list permissions.
Write-only secrets are excluded from these lookups. Sensitive GitOps values
can be stored in Terraform state.

For generated data sources with `name_lookup`, the generator validates the
listed API operation and calls the package's `findByName` hook. The hook
handles exact matching and any pagination.

## Environment settings

`arcane_environment_settings` manages selected settings for an existing
environment. Use `environment_id = "0"` for the local environment. The
resource supports scheduled pruning, vulnerability scans, image polling,
automatic updates, auto-healing, and scheduled image patching.

Only explicitly configured attributes are managed. Removing an attribute or
destroying the resource leaves its value in Arcane unchanged. Use one resource
per environment to avoid conflicting ownership. Import uses the environment ID.

Pruning can permanently delete resources. Review the prune modes and existing
Arcane settings before enabling a schedule, especially volume pruning.
Intervals use Arcane cron expressions. See the
[resource documentation](docs/resources/environment_settings.md) for all
attributes.

## Git acceptance tests

Run the Git acceptance suite with

```bash
mise run test:acc
```

Testcontainers starts a fresh Arcane, Git, and Docker-in-Docker stack and removes
it after the suite. The Git container serves HTTP and SSH using Tini. Docker
must support privileged containers.
Arcane uses the image pinned in `mise.toml`. The HTTP credentials are test-only.
SSH client keys are generated in memory for each suite, and the SSH server
generates its host key when the container starts.

For Colima, set the Docker connection and container socket paths before running
the task.

```bash
export DOCKER_HOST="$(docker context inspect --format '{{.Endpoints.docker.Host}}')"
export TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE=/var/run/docker.sock
```

The tests exercise HTTP and SSH, including saved and inline credentials.
Arcane requires HTTPS for saved HTTP credentials, so the local HTTP test uses
inline credentials.

The suite requires Terraform 1.11 or later and is skipped during ordinary
`go test` runs.

## Releases

Tagging `v*` triggers `.github/workflows/release.yaml`, which builds and signs
Terraform Registry assets using GoReleaser v2. Configure these GitHub
repository secrets before tagging a release:

- `GPG_PRIVATE_KEY`
- `PASSPHRASE`

For the first release, register the signing key's public portion in the
[Terraform Registry](https://developer.hashicorp.com/terraform/registry/providers/publishing),
then publish the GitHub repository through the Registry's provider publishing
flow. Subsequent GitHub releases are picked up by the Registry webhook.
