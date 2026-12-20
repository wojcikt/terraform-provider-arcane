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

## Common tasks

```bash
mise run generate       # Regenerate internal/client/client.gen.go from the checked-in spec
mise run openapi:fetch  # Fetch the spec from running Arcane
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

## Local Arcane

Start the services from the repository root.

```bash
docker compose up -d --build --wait
```

Arcane is available at [http://127.0.0.1:3552](http://127.0.0.1:3552).
The initial username is `arcane`. Retrieve the generated password with

```bash
docker compose cp arcane:/app/data/initial-admin-password - | tar -xO
```

Sign in, change the password if prompted, and create an API key in Arcane.
Use `http://127.0.0.1:3552/api` as the provider endpoint and set
`ARCANE_API_KEY` to the key. Keep credentials out of Git.

Arcane connects to a dedicated Docker-in-Docker daemon over a shared Unix
socket. Its containers, images, networks, and volumes live inside that
daemon. Arcane has no mount of the host Docker socket.

The DinD service runs in privileged mode. Use this setup on trusted
development machines and runners. The named volumes retain Arcane and
Docker data across restarts. Ports published by inner containers are
available on the DinD container and need additional Compose port mappings
to reach the host. This setup uses development mode and is intended for
local use.

Stop the services with `docker compose down`. The data volume remains.

## Updating the OpenAPI spec

Change the Arcane image tag in `compose.yaml` to upgrade the local release.
With Compose running, run

```bash
mise run openapi:fetch
mise run generate
```

The first task fetches, sorts, and filters `/api/openapi.json` from the local manager.
It also removes the local server URL with `internal/client/openapi-overlay.yaml`.
The second generates the Go client. The spec and client are checked in together.
Normal builds and `mise run generate` use the checked-in spec without Docker.

The checked-in spec keeps the operation IDs listed in
`internal/client/openapi-filter.yaml` and removes unused components. When adding an
operation, update that filter, then fetch and generate again.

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
