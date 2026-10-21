<!-- generated-by: gsd-doc-writer -->
# Configuration

dcontext is a Docker CLI plugin (`docker dcontext`) that manages isolated,
TLS-secured Docker-in-Docker environments. The plugin has **no configuration
files of its own**: all behavior is driven by (a) a fixed on-disk state layout
under `~/.dcontext`, (b) the standard Docker CLI configuration it participates
in, (c) compile-time constants in the source, and (d) a small set of CLI flags.
Docker's own environment variables are only ever *guarded* (rejected when they
would break context mutation), never read as configuration; the single
dcontext-specific variable is `DCONTEXT_LOG_LEVEL`, the environment tier of the
logging precedence chain.

## Configuration model

| Layer | Location | Purpose |
|-------|----------|---------|
| Runtime state | `~/.dcontext/` | Per-environment registry (`env.json`), TLS certs, data volumes, locks |
| Docker config | `~/.docker/config.json` (via `DOCKER_CONFIG`) | Current-context selection; dcontext contexts are ordinary Docker CLI contexts |
| Plugin install | `~/.docker/cli-plugins/docker-dcontext` | Binary discovery by the Docker CLI (`make install`) |
| Workflow automation | `.planning/config.json` (repo) | Project-local automation toggles used by the repo's tooling |

## State root: `~/.dcontext`

The state root is derived from the user home directory at runtime
(`os.UserHomeDir()` + `.dcontext`, `cmd/dcontext/mutation_lock.go`,
`cmd/dcontext/list.go`). It is **not** configurable via environment or flags.

```
~/.dcontext/
├── .lock                  # global mutation lock (flock, mode 0600)
├── locks/                 # per-environment flock files (<name>.lock, mode 0600)
├── ports/                 # per-port flock files (<port>.lock, mode 0600), held across the create pipeline (`internal/registry/lock.go` ReservePort)
├── tmp/                   # import spools (.dcontext-import-*.spool, dir mode 0700), flock-held while in use; orphans swept by the next import
└── environments/
    └── <name>/            # one directory per environment (D-03/D-04)
        ├── env.json       # environment state (mode 0600, atomic writes)
        ├── certs/         # entrypoint-generated TLS material (client/, server/)
        └── data/          # dind data volume (/var/lib/docker inside the container)
```

### `env.json`

Per-environment state written atomically (temp file + fsync + rename + dir
fsync) and never world-writable (`internal/registry/write.go`). Schema version
is `"1"` (`EnvSchemaVersion`); the field set is locked (`internal/registry/env.go`):

| Field | JSON key | Type | Meaning |
|-------|----------|------|---------|
| SchemaVersion | `schemaVersion` | string | env.json schema version (`"1"`), distinct from the plugin metadata schema and the dind version |
| Name | `name` | string | Environment name; must match the directory name |
| Version | `version` | string | dind version string (e.g. `29.7.2`), resolved against the host daemon version |
| CreatedAt | `createdAt` | string (RFC 3339) | Creation timestamp, UTC |
| Status | `status` | string | Last known status: `creating`, `running`, `stopped` (persisted); `missing`/`partial` appear only as render-time derivations in `dcontext list` (`internal/list/list.go`) |
| PreviousContext | `previousContext` | string | Docker context active before the first `activate`; `"default"` when the default context was current |
| Port | `port` | int | Loopback TCP port the env daemon listens on (`127.0.0.1:<port>`) |
| Digest | `digest` | string | Resolved dind image manifest digest (index digest, from `DistributionInspect`) |
| Image | `image` | string | Curated image ref the env was created from (D-53); written on the custom path only, empty on the default path (`omitempty`) |

`port` and `digest` are additive fields (D-34/D-35): env.json files written
before they existed scan cleanly (both are `omitempty`). `image` is likewise
additive (D-53) — absent on every default-path env.

Example:

```json
{
  "schemaVersion": "1",
  "name": "odoo19",
  "version": "29.7.2",
  "createdAt": "2026-08-14T10:00:00Z",
  "status": "running",
  "previousContext": "default",
  "port": 2375,
  "digest": "sha256:9f1d…"
}
```

## Docker image selection

dcontext never uses an implicit `latest`. At `create` time the plugin reads the
**host daemon version** over the pinned host socket and walks the tag chain
(`internal/create/tag.go`), accepting the first tag whose manifest exists:

```
docker:<X.Y.Z>-dind → docker:<X.Y>-dind → docker:<X>-dind
```

For a host running 29.7.2 the resolved reference is `docker:29.7.2-dind`; a
host running 29.7 resolves `docker:29.7-dind`. The winning tag's index digest
is captured into `env.json`. If the whole chain is missing, create fails with
an error naming every tried candidate.
<!-- VERIFY: the docker:<X.Y.Z>-dind / docker:<X.Y>-dind / docker:<X>-dind tags must be present in the configured registry (default: Docker Hub) for create to succeed; availability of specific versions (e.g. docker:29.7.2-dind) depends on the registry's published tags -->

On the **custom path**, `create --custom-image <name>` skips the tag chain
entirely and resolves the name through the curated map (a compile-time
constant, `internal/create/custom.go`):

- `dind-official-full` → `ghcr.io/manprint/dind-official-full:1.2.2`
- `dind-official-full-minimal` → `ghcr.io/manprint/dind-official-full-minimal:1.2.2`

The full pinned ref is used as-is — the host daemon version is never paired
with it. The manifest digest is captured post-pull from the image's
`RepoDigests` (fail-closed: an empty digest fails create), and `env.json`
`version` records the environment daemon's **actual** version instead of the
host-resolved tag. Host-version pairing does not apply on the custom path; a
host-vs-custom version mismatch produces a **non-blocking** stderr warning,
never a failure.

### Helper image

Three operations run a short-lived privileged-free helper container on the
host daemon: archive pack, archive extract, and the root-owned data directory
cleanup. All three use one compile-time constant, `dockerops.HelperImage`
(`internal/dockerops/helper_image.go`), pinned to `alpine:3` — not `latest`,
for the same reason the dind image is never implicit-latest. It is inspected
before the first helper container of a command and pulled only when absent, so
a host that has never cached it does not fail in the middle of a teardown or
an import rollback. It is not configurable.

## TLS configuration

Each environment gets its own CA + server + client certificates, generated by
the **official dind entrypoint** into `<env>/certs` (bootstrap container with
`DOCKER_TLS_CERTDIR=/certs`, `internal/dockerops/dind.go`). The real env
container runs with the same env var and an explicit `dockerd` CMD:

```
dockerd --host=unix:///var/run/docker.sock --host=tcp://127.0.0.1:<port>
        --tlsverify --tlscacert=/certs/server/ca.pem
        --tlscert=/certs/server/cert.pem --tlskey=/certs/server/key.pem
```

The daemon binds **127.0.0.1 only** (never `0.0.0.0`). Client certs are read
from `<env>/certs/client/{ca,cert,key}.pem`; wait-ready polls the TLS endpoint
every 500 ms for up to 60 s (`internal/create/wait.go`).

## Fixed constants (not configurable)

| Constant | Value | Source |
|----------|-------|--------|
| Host socket | `unix:///var/run/docker.sock` | `internal/dockerops/client.go` — the only daemon endpoint the plugin ever uses; never selected from env/config/context |
| Port scan | ascending from 2375, span 1000 (2375–3374) | `internal/create/port.go` — no `--port` flag exists; allocation is always automatic |
| Container/context names | `dcontext-<name>`, bootstrap suffix `-bootstrap` | `internal/create/create.go`, `internal/dockerops/dind.go` |
| Name rules | `[a-z0-9._-]`, ≤ 63 chars, no `dcontext-` prefix | `internal/create/name.go` |
| Ping poll | 500 ms interval, 60 s timeout | `internal/create/wait.go` |
| Cert-file wait | 200 ms poll, 30 s timeout, three files | `internal/dockerops/dind.go` |
| Registry root | `~/.dcontext/environments` | `cmd/dcontext/list.go` |

## Environment variables

### Guarded (must be unset for mutating commands)

`create`, `activate`, `deactivate`, `remove`, `export`, and `import` fail fast
if any of these would override the context selected in `config.json`
(`internal/contextops/guard.go`, D-37). Values are deliberately omitted from
the error — they can expose endpoint or filesystem details:

| Variable | Effect when set |
|----------|-----------------|
| `DOCKER_HOST` | Context mutation would have no effect → command rejected |
| `DOCKER_CONTEXT` | Same |
| `DOCKER_TLS_VERIFY` | Same |
| `DOCKER_CERT_PATH` | Same (value redacted in the error) |

Fix: `unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH`.

### Honored (standard Docker CLI)

| Variable | Role |
|----------|------|
| `DOCKER_CONFIG` | Context-store/config-file location for `CurrentContext` reads (Docker CLI `cli/config` loader is `DOCKER_CONFIG`-aware). A global `docker --config <dir> dcontext …` is honored too: the plugin applies it through the plugin framework and pins every re-exec'd `docker context …` child to the same directory |
| `DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND` | Set by the Docker CLI plugin framework; the plugin uses it to re-exec the CLI for context-store writes (`internal/contextops/reexec.go`) |

### Read as configuration

| Variable | Role |
|----------|------|
| `DCONTEXT_LOG_LEVEL` | Structured-logging level: `debug`, `info`, `warn`, `error`. Overridden by `--log-level`; an unrecognized value is a hard error (`internal/logging/logging.go`) |

This is the **only** dcontext-specific configuration variable. It is read in
`logging.Resolve` with the precedence `--log-level` → `DCONTEXT_LOG_LEVEL` →
`info` (LOG-05).

## CLI flags

All normal diagnostics are written to stderr. Structured logging is **enabled
at `info` by default**: every command emits one JSON `command event` record to
stderr with `command`, `operation`, `result`, `duration_ms`, plus `environment`
and `error_class` when applicable. Records are pretty-printed — 2-space
indent, one blank line after each record (`internal/logging/pretty.go`) — so a
record spans several lines; machine consumers must parse whole JSON objects
rather than match a single compact line. Set `--log-level` or `DCONTEXT_LOG_LEVEL` to
`warn`/`error` to suppress it on successful runs, or to `debug` for more.
Credentials, TLS material, Docker auth data, and raw sensitive arguments are
redacted. stdout remains reserved for list rendering and export archives.
`docker dcontext --help` performs no daemon or state access.

| Command | Flags |
|---------|-------|
| all commands | `--log-level string` (persistent, `cmd/dcontext/root.go`) |
| `dcontext list` | `--format table|json` (default `table`), `-q`/`--quiet` (names only, wins over `--format`) |
| `dcontext create <name>` | none beyond the persistent flag — port is auto-allocated (D-21), image tag auto-resolved; `--custom-image string` selects a curated custom image (validated before any mutation; help lists the valid names) |
| `activate` / `deactivate` | none beyond the persistent flag (positional arg only) |
| `dcontext export <name>` | `--stdout` (write the archive to stdout for piping instead of a file in the working directory) |
| `dcontext remove <name>` | `-f`/`--force` (remove even if active or broken; also bypasses the confirmation prompt) |
| `dcontext import [file]` | `-f`/`--force` (replace an existing environment), `--name string` (override the archive's environment name — the override is also the environment whose mutation lock is taken). With no `[file]`, the archive is read from stdin; a terminal stdin is rejected |

## Build and install (`Makefile`)

| Target | Command | Description |
|--------|---------|-------------|
| `build` | `CGO_ENABLED=0 go build -trimpath -o docker-dcontext ./cmd/dcontext` | Static, reproducible binary |
| `install` | `install -m 755 docker-dcontext ~/.docker/cli-plugins/` | Places the plugin where the Docker CLI discovers it; updating overwrites in place |
| `test` | `go test ./...` | Unit tests |
| `test-help` | `go test ./cmd/dcontext -run 'TestHelp|TestHelper|TestArchiveHelper' -count=1` | Daemon-free command-surface tests: help matrix, hidden-helper exclusion, `--archive-helper` marker protocol |
| `test-e2e` | `bash scripts/uat/run.sh` | Automated UAT scenario suite; `test-e2e` depends on `build` — scenarios install the freshly built binary into an isolated `DOCKER_CONFIG` |
| `test-all` | `test test-e2e` + `go vet ./...` | Full gate |

The install path is `$(HOME)/.docker/cli-plugins` — the standard Docker CLI
plugin discovery directory.

## Workflow automation config: `.planning/config.json`

The repository ships a project-local automation configuration at
`.planning/config.json`, edited via the project's `gsd-config` tooling or by
hand. Top-level structure:

| Key | Type | Description |
|-----|------|-------------|
| `model_profile` | string | Model selection profile (`"adaptive"` in this repo) |
| `commit_docs` | bool | Whether doc changes are committed with the work that produced them |
| `parallelization` | bool | Enables parallel task execution |
| `search_gitignored` | bool | Whether search tooling includes gitignored files |
| `brave_search` / `firecrawl` / `exa_search` / `tavily_search` / `ref_search` / `perplexity` / `jina` | bool | External search-provider toggles (all off here) |
| `git` | object | Branching strategy (`"none"`), tag creation on milestones, branch-name templates |
| `workflow` | object | Automation toggles: `research`, `plan_check`, `verifier`, `nyquist_validation` (false), `node_repair` (+ budget 2), `code_review` (depth `"standard"`), `pattern_mapper`, `post_planning_gaps`, `security_enforcement` (ASVS level 1, block on `"high"`), `test_automation`, `host_clean_tests`, `ui_phase`, `ui_safety_gate`, `ai_integration_phase`, `api_coverage_gate`, `human_verify_mode` (`"end-of-phase"`), `context_guard_mode` (`"warn"`), `discuss_mode` (`"discuss"`), `auto_advance` (false), `plan_bounce` (false, 2 passes), `auto_prune_state` (false); remaining toggles present but false: `text_mode`, `research_before_questions`, `skip_discuss` |
| `ship` | object | PR body section templates (headings, sources, fallbacks, per-section enable flags) |
| `hooks` | object | `context_warnings` hook toggle |
| `phase_naming` | string | `"sequential"` |
| `plan_review` | object | `source_grounding` with `"grep"` authority |
| `mode` | string | `"yolo"` |
| `granularity` | string | `"coarse"` |

These keys control the repo's internal automation behavior; they have no
effect on the `docker dcontext` runtime.
