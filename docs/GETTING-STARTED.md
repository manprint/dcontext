<!-- generated-by: gsd-doc-writer -->
# Getting Started: dcontext

dcontext is a Docker CLI plugin (`docker dcontext`) that manages isolated Docker
environments on a single host. Each environment runs its own TLS-secured
`docker:dind` daemon on a private loopback port, exposed through a dedicated
Docker CLI context. Switching environments is a single command.

## Prerequisites

- **Go toolchain** — the module targets Go 1.27.1 (`go.mod`, `toolchain go1.27.3`); build with a
  matching or newer toolchain.
- **Docker CLI + running Docker daemon** — the plugin is a CLI plugin
  (`docker dcontext`), and `create` reads the host daemon version over
  `unix:///var/run/docker.sock` to pair the dind image tag.
- **make** — the provided `Makefile` drives build, install, and test targets.

The host Docker daemon must support CLI plugins (standard on current Docker
CLI versions).

## Installation

Clone the repository and install the plugin binary into the Docker CLI plugin
directory:

```bash
git clone <repository-url> dcontext
cd dcontext

# Build the plugin binary (static, CGO-disabled)
make build

# Install into ~/.docker/cli-plugins (Docker CLI plugin discovery path)
make install
```

The plugin is then available as a Docker subcommand:

```bash
docker dcontext --help
```

Updating the plugin is the same `make install` — it overwrites the binary in
place.

## First environment

Create your first environment (name must match `[a-z0-9._-]`, ≤ 63 chars, no
`dcontext-` prefix):

```bash
docker dcontext create demo
```

`create` pulls the host-version-paired `docker:<version>-dind` image (never an
implicit `latest`), allocates a free loopback port from 2375–3374, generates
TLS certificates, starts the daemon, and registers a `dcontext-demo` Docker
context. State lives under `~/.dcontext/environments/demo/`.

### Custom images

Instead of the host-version-paired default image, `create` accepts a curated
custom image by name:

```bash
docker dcontext create --custom-image <name> <env>
```

The two curated names are `dind-official-full` and
`dind-official-full-minimal`; `docker dcontext create --help` lists them.
They resolve to pinned refs (never the floating `latest` tag):

- `dind-official-full` → `ghcr.io/manprint/dind-official-full:1.2.2`
- `dind-official-full-minimal` → `ghcr.io/manprint/dind-official-full-minimal:1.2.2`

On the custom path, `env.json` records the image ref, the post-pull `sha256:`
manifest digest, and the environment daemon's **actual** version (the host
daemon version is not paired with the image). If the host daemon version and
the custom image's version differ, a warning may appear on stderr — it is
non-blocking, and `create` succeeds either way.

## Basic workflow: create → activate → use → deactivate

```bash
# 1. Create an environment
docker dcontext create demo

# 2. Activate it — switches your Docker context to the env's daemon
docker dcontext activate demo

# 3. You are now inside the isolated environment; ordinary docker commands
#    target it
docker ps

# 4. Leave it — returns to the previously active context
docker dcontext deactivate demo
```

`deactivate` restores the Docker context that was current before the first
activation (defaults to `default`), stops the env container, and records the
environment as `stopped`.

## Multiple environments

Each environment gets a unique loopback port, reserved persistently across
processes (scanned ascending from 2375). `activate` is a true switch: before
switching, it auto-deactivates any other environment that conflicts with the
target —

- any **other** environment whose env.json records the **same port** and whose
  container is running (one dind daemon per port), and
- the environment **currently selected as the Docker context**, regardless of
  port — activating `prod` while `dev` is current stops `dev` too.

Only non-selected environments on different ports keep running, so unrelated
environments can run concurrently.

```bash
docker dcontext create dev
docker dcontext create prod

docker dcontext activate dev   # switches context to dev's daemon
docker dcontext activate prod  # switches again; dev was current, so it is stopped
docker dcontext activate dev   # dev starts again; prod was current, so it is stopped
```

List all environments (table, JSON, or names only):

```bash
docker dcontext list
docker dcontext list --format json
docker dcontext list -q
```

## Export / import (backup and migration)

Export archives a **stopped** environment into a `tar.zst` file in the current
directory (`<name>-<timestamp>.tar.zst`). The environment must be stopped and
its context must not be current:

```bash
docker dcontext deactivate demo
docker dcontext export demo
# -> environment 'demo' exported to ./demo-20260814T120000Z.tar.zst
```

`--stdout` streams the archive bytes to stdout for piping (diagnostics stay on
stderr):

```bash
docker dcontext export --stdout demo > demo.tar.zst
```

Import restores an archive as a new environment. The original name is read
from the archive; `--name` overrides it, and `-f` replaces an existing
environment:

```bash
docker dcontext import ./demo-20260814T120000Z.tar.zst
docker dcontext import -f ./demo-20260814T120000Z.tar.zst
docker dcontext import --name demo ./backup.tar.zst
cat ./demo-20260814T120000Z.tar.zst | docker dcontext import
```

## Remove

Removal asks for confirmation (`[y/N]`); `-f` forces removal of an active or
broken environment:

```bash
docker dcontext remove demo
docker dcontext remove -f demo
```

## Common setup issues

- **Mutating commands rejected when Docker env vars are set.** `create`,
  `activate`, `deactivate`, `remove`, `export`, and `import` fail fast if
  `DOCKER_HOST`, `DOCKER_CONTEXT`, `DOCKER_TLS_VERIFY`, or `DOCKER_CERT_PATH`
  are set — those would override the context selection. Fix:
  `unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH`.
- **`export` fails with "not stopped" or "context is current".** Deactivate
  the environment first, and make sure no other command is using the
  `dcontext-<name>` context.
- **`create` fails when no matching dind tag exists.** The tag chain
  `docker:<X.Y.Z>-dind → docker:<X.Y>-dind → docker:<X>-dind` must resolve
  against the configured registry (default: Docker Hub); there is no implicit
  `latest` fallback.
- **Name rejected.** Environment names must match `[a-z0-9._-]`, be at most
  63 chars, and must not start with the `dcontext-` prefix.
- **Unknown custom image rejected.** `create --custom-image <name>` fails
  with `invalid custom image "<name>": must be one of [dind-official-full
  dind-official-full-minimal]` when the name is not curated; the valid names
  are also listed by `create --help`. Nothing is created on failure — no env
  dir, no container, no context.

## Next steps

- See [ARCHITECTURE.md](ARCHITECTURE.md) for the environment model, create
  pipeline, and TLS/networking design.
- See [CONFIGURATION.md](CONFIGURATION.md) for the state layout
  (`~/.dcontext`), env.json schema, guarded environment variables, and CLI
  flags.
- Run `make test` (unit) or `make test-all` (full gate) to verify your
  installation.