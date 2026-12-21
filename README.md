# terraform-provider-arcane

Terraform provider for [Arcane](https://getarcane.app). It uses the Terraform
Plugin Framework and an OpenAPI 3.1 client generated with `oapi-codegen` v2.
The provider serves Terraform plugin protocol version 6.

## Supported resources and data sources

| Resource | Purpose |
| --- | --- |
| [`arcane_secret`](docs/resources/secret.md) | Manage a manual global secret. |
| [`arcane_git_credential`](docs/resources/git_credential.md) | Manage a Git credential shared by repositories. |
| [`arcane_git_repository`](docs/resources/git_repository.md) | Register a Git repository with Arcane. |
| [`arcane_gitops_sync`](docs/resources/gitops_sync.md) | Manage a GitOps sync in an environment. |
| [`arcane_environment_settings`](docs/resources/environment_settings.md) | Manage selected environment automation settings. |
| [`arcane_backup_s3_destination`](docs/resources/backup_s3_destination.md) | Manage an S3 backup destination. |

The Git, S3, and secret resources also have data sources of the same name. See the
[data source documentation](docs/data-sources/) and [examples](examples/) for
configuration and import details.

## Provider configuration

Set the Arcane API base URL and API key in the provider configuration or via
`ARCANE_ENDPOINT` and `ARCANE_API_KEY`. Explicit configuration takes precedence
over the corresponding environment variable. The endpoint must be an absolute
HTTP or HTTPS URL, such as `https://arcane.example.com/api`. The API key is sent
in the `X-Api-Key` header.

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
  # Set ARCANE_API_KEY in the environment.
}

resource "arcane_git_repository" "config" {
  name = "Application configuration"
  url  = "https://github.com/example/app-config.git"
}
```

Write-only inputs require Terraform 1.11 or later. For manual global secrets,
use `value_wo` and change `value_wo_version` to rotate the value. The secret
data source returns metadata only and accepts exactly one of `id` or `key`.
Keys can be shared across environment scopes, so use the ID for ambiguous keys.

For credentials and S3 secrets, use the relevant `*_wo` attributes and change `secret_wo_version`
or `secret_access_key_wo_version` to rotate them. S3 connection changes and
changes to an inline-authenticated repository's URL also require the secret.
The repository resource supports a saved credential via `credential_id`.
Avoid embedding secrets in Git URLs.

GitOps settings such as `env_content` and `pre_deploy_env` are sensitive and
can be stored in Terraform state. Protect state and plan files accordingly.
Creating or updating a GitOps sync can deploy a project or write to the Git
repository, depending on its mode. Arcane can attempt an initial sync even
when `auto_sync` is disabled. Check `last_sync_status` and `last_sync_error` for
the result.

The credential and S3 destination data sources accept exactly one of `id` or
`name`. Name matching is exact and case-sensitive, and uses list endpoints that
require the corresponding list permissions. Write-only secrets are excluded
from these lookups. The Git repository data source requires `id`, and the
GitOps sync data source requires `id` and `environment_id`.

## Development setup

Install [mise](https://mise.jdx.dev), then trust the repository and install the
pinned toolchain.

```bash
mise trust
mise install
```

Fetching the OpenAPI spec and running acceptance tests require Docker.
Acceptance tests also require privileged containers.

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
mise run test           # Run unit tests with the race detector
mise run build          # Build dist/terraform-provider-arcane
mise run install-local  # Build into ~/.local/bin/terraform-provider-arcane
```

## Local development with Terraform (`dev_overrides`)

1. Build the provider locally. Create the destination directory first if needed.

   ```bash
   mkdir -p "$HOME/.local/bin"
   mise run install-local
   ```

2. Add a `dev_overrides` block to `~/.terraformrc`. Replace the path with the
   absolute directory containing the binary.

   ```hcl
   provider_installation {
     dev_overrides {
       "wojcikt/arcane" = "/absolute/path/to/.local/bin"
     }
     direct {}
   }
   ```

3. Use the provider in a test configuration as shown above. Terraform commands
   such as `plan` and `apply` use the local binary. For a configuration with
   only this provider, you can skip `terraform init`. If initialization is
   needed for other dependencies, note that `init` still attempts to install
   providers from their registries.

## Updating the OpenAPI spec

Change `ARCANE_IMAGE` in `mise.toml` to upgrade the pinned Arcane release.
Then run

```bash
mise run openapi:fetch
mise run generate
```

The fetch task exports and formats the spec from the pinned image. It applies
`internal/client/openapi-filter.yaml` and removes the server URL with
`internal/client/openapi-overlay.yaml`. The generate task uses the checked-in
spec and does not require Docker. Commit the regenerated files with changes
to the spec or bindings.

The filter lists the operations to retain and removes unused components.
When adding an operation, update the filter, fetch the spec, and generate again.

## Terraform code generation

`internal/cmd/codegen/provider.yaml` describes resource and data source schemas,
OpenAPI operations, and field mappings. Run `mise run generate` after changing
the mappings or the spec, and commit the regenerated bindings.

Each attribute declares its Terraform type and mode. Go names come from the
Terraform name, such as `auth_type` becoming `AuthType` and `ssh_key` becoming
`SSHKey`. API names default to lower camel case. Use `api` when the names
differ, as with `git_provider` and `provider`.

The `read` mapping selects the client field representation, such as
`string_ptr` or `nullable_string`. The client field name is derived from the
API name and can be overridden with `read_field`. The `send` policy selects
`create`, `update`, or `both`. Updates omit unchanged fields. Cleared nullable
fields are sent as JSON null, and non-nullable fields use their zero value.
Defaults and replacement behavior are declared with `default` and `replace`.
The client response type defaults to the resource or data source Go name and
can be set with `response_type`.

For sensitive optional/computed strings with a `string_ptr` read mapping and
`send: both`, `preserve_known: true` retains known planned values after apply.
It also retains the prior state when the API omits the field during refresh.

Generated resources and data sources live under
`internal/provider/<terraform-name>/`, such as `internal/provider/git_credential/`.
A resource and data source with the same Terraform name share a package. Keep
handwritten hooks and unit tests in that package. Generated registrations live in
`internal/provider/registration_gen.go`. Register handwritten resources in
`internal/provider/provider.go`. The generator uses `goimports` to remove unused
imports and format generated files.

Authentication and other API-specific behavior remain in handwritten hooks
under `internal/provider`. Write-only values are supplied through these hooks
and cleared from state. The generator supports string, bool, int64, and string
list attributes, CRUD operations with an HTTP 200 success envelope, and
ID-based reads. A resource can declare a required, replacement-only `scope`
attribute for APIs that use an additional path parameter. Scoped resources
import using `scope-value/id`, such as `environment_id/id` for GitOps syncs.

For generated data sources with `name_lookup`, the generator validates the
listed API operation and calls the package's `findByName` hook. The hook handles
exact matching and any pagination.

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

## Acceptance tests

Run the acceptance suite with

```bash
mise run test:acc
```

Testcontainers starts Arcane, Docker-in-Docker, Forgejo, and Garage. Arcane uses
the image pinned in `mise.toml`. The suite requests reuse of containers by
name, so test containers and related Docker resources may remain after a run.
Existing containers can also affect subsequent runs. The HTTP credentials are
test-only. SSH client keys are generated in memory for each suite.

For Colima, set the Docker connection and container socket paths before running
the task.

```bash
export DOCKER_HOST="$(docker context inspect --format '{{.Endpoints.docker.Host}}')"
export TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE=/var/run/docker.sock
```

The Git tests exercise HTTP and SSH with saved and inline credentials. Arcane
requires HTTPS for saved HTTP credentials, so the local HTTP test uses inline
credentials. The suite also covers GitOps syncs and S3 destinations. Write-only
test cases require Terraform 1.11 or later. The suite is skipped during ordinary
`go test` runs.

## Releases

Tagging `v*` triggers `.github/workflows/release.yaml`, which builds and signs
Terraform Registry assets using GoReleaser v2. Configure these GitHub
repository secrets before tagging a release.

- `GPG_PRIVATE_KEY`
- `PASSPHRASE`

For the first release, register the signing key's public portion in the
[Terraform Registry](https://developer.hashicorp.com/terraform/registry/providers/publishing),
then publish the GitHub repository through the Registry's provider publishing
flow. Subsequent GitHub releases are picked up by the Registry webhook.
