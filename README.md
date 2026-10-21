<!-- generated-by: gsd-doc-writer -->

# dcontext

[![CI](https://github.com/manprint/dcontext/actions/workflows/ci.yml/badge.svg)](https://github.com/manprint/dcontext/actions/workflows/ci.yml)

A Docker CLI plugin (`docker dcontext`) that manages isolated Docker environments, each backed by a private `docker:dind` container with its own TLS-secured daemon on a dedicated loopback port.

dcontext gives you complete, isolated Docker environments on a single host. Each environment runs its own `docker:dind` daemon (host-version-paired image tag, never implicit `latest`), owns a private loopback port, and is exposed through a dedicated Docker CLI context. Switching environments is a single command.

## Installation

Requires a Go toolchain (module targets Go 1.27.1, toolchain go1.27.3) and a running Docker daemon that supports CLI plugins.

```bash
# Build the plugin binary
make build

# Install into the Docker CLI plugins directory (~/.docker/cli-plugins)
make install
```

The plugin is then available as `docker dcontext`:

```bash
docker dcontext --help
```

## Quick start

1. Install the plugin (`make install` — see above).
2. Create an environment:

   ```bash
   docker dcontext create demo
   ```

   This pulls the host-version-paired `docker:<version>-dind` image, generates TLS certificates, starts the daemon, and registers a `dcontext-demo` Docker context.

3. Activate it:

   ```bash
   docker dcontext activate demo
   ```

   Activating switches your Docker context to the environment's daemon. Run `docker ps` inside it — you are now in an isolated Docker environment.

4. See all environments:

   ```bash
   docker dcontext list
   ```

## Usage

### Lifecycle

```bash
# Create an environment (name must use lowercase letters, digits, '.', '_' or '-', max 63 chars)
docker dcontext create demo

# Or create from a curated custom image (see CONFIGURATION.md for the full map)
docker dcontext create --custom-image dind-official-full demo

# List environments (table, json, or quiet names only)
docker dcontext list
docker dcontext list --format json
docker dcontext list -q

# Switch to an environment's daemon
docker dcontext activate demo

# Leave it (returns to the previously active context)
docker dcontext deactivate demo

# Remove an environment (asks for confirmation; -f forces removal of active or broken envs)
docker dcontext remove demo
docker dcontext remove -f demo
```

### Export / import (backup and migration)

Export archives a **stopped** environment into a `tar.zst` file in the current directory (`<name>-<timestamp>.tar.zst`). The environment must be stopped and its context must not be current.

```bash
docker dcontext deactivate demo
docker dcontext export demo
# -> environment 'demo' exported to ./demo-20260814T120000Z.tar.zst
```

Import restores an archive as a new environment (its original name is read from the archive; `--name` overrides it and `-f` replaces an existing environment). With `--name`, the override is also the environment whose mutation lock is held for the whole import:

```bash
docker dcontext import ./demo-20260814T120000Z.tar.zst
docker dcontext import -f ./demo-20260814T120000Z.tar.zst
docker dcontext import --name demo --force ./backup.tar.zst
```

### Behavior notes

- Each environment gets a unique loopback port (allocated and reserved across processes). Activating an environment stops any other environment that claims the same port, and also stops the environment currently selected as the Docker context (a true switch, regardless of port); environments on other ports can run concurrently.
- `export`, `import`, and `remove` run their privileged filesystem work inside a short-lived helper container built from a pinned image (`alpine:3`), which is pulled automatically if the host has not cached it.
- Environment state lives in `~/.dcontext/environments/<name>/env.json` (mode 0600, written atomically).
- Commands that mutate state refuse to run when `DOCKER_HOST`, `DOCKER_CONTEXT`, `DOCKER_TLS_VERIFY`, or `DOCKER_CERT_PATH` are set — those variables would override the context selection.
- Diagnostics go to stderr; stdout stays pure (scriptable output).

## Project layout

- `cmd/dcontext/` — Cobra command tree and Docker CLI plugin wiring
- `internal/contextops/` — Docker context-store operations (create/use/remove, re-exec based)
- `internal/create/` — create pipeline: port allocation, image tag resolution, TLS bootstrap
- `internal/dockerops/` — host daemon operations over the pinned socket
- `internal/lifecycle/` — activate/deactivate/export/import/remove orchestration
- `internal/archive/` — archive pack/extract engine (PAX tar + zstd)
- `internal/registry/` — per-environment state registry (`~/.dcontext/environments`)
- `internal/list/` — list rendering (table/json/quiet)
- `internal/logging/` — leveled diagnostics to stderr (stdout stays pure)

## Testing

```bash
make test          # unit tests
make test-race     # unit tests under the race detector
make test-help     # daemon-free command-surface tests (help matrix, hidden helpers, archive-helper protocol)
make test-e2e      # automated UAT scenarios (scripts/uat/run.sh, includes a build)
make test-all      # unit + race + e2e + go vet
```