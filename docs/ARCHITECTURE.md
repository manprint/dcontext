<!-- generated-by: gsd-doc-writer -->
# Architecture: dcontext

## System overview

dcontext is a Docker CLI plugin (`docker dcontext`) written in Go that manages
isolated Docker environments on a single host. Each environment is a
`docker:<version>-dind` container running a private dockerd daemon with its own
data directory, its own TLS certificate pair, and a dedicated loopback TCP
port. Environments are selected by switching Docker's current context through
the CLI's own context store (`dcontext-<name>` contexts), so ordinary `docker`
commands transparently run inside the selected environment.

The system has three interacting stores:

1. **Host Docker daemon** — reachable only through a client pinned to
   `unix:///var/run/docker.sock` (`internal/dockerops`); the source of all
   container lifecycle operations and the daemon that hosts every env's dind
   container.
2. **Per-environment state registry** — `~/.dcontext/environments/<name>/env.json`
   (`internal/registry`), the authoritative record of each environment's
   identity, version, status, loopback port claim, and image digest.
3. **Docker context store** — written exclusively through re-exec of the
   invoking `docker` CLI (`internal/contextops`); the mechanism by which an
   environment becomes "active".

Architectural style: layered command → orchestration → infrastructure
packages, with consumer-side interface seams used for testability and a
strict stdout/stderr discipline (stdout carries only render output, all
diagnostics go to stderr). Since v1.2, per-invocation structured slog
diagnostics (JSON on stderr) are produced by `internal/logging` and emitted
from every command entry/exit boundary.

## Environment model

Each environment is a directory under `~/.dcontext/environments/<name>/`; the
directory name is the canonical environment identity (`internal/registry/env.go`):

```
~/.dcontext/
├── .lock                 # global registry reservation (flock, transient)
├── locks/<name>.lock     # per-environment mutation locks (flock)
├── ports/<port>.lock     # per-port reservations held through daemon bind
├── tmp/                  # import spools (flock-held while in use)
└── environments/
    └── <name>/
        ├── env.json      # schema version "1", mode 0600, atomic writes
        ├── certs/        # entrypoint-generated TLS material
        │   ├── client/{ca,cert,key}.pem
        │   └── server/{ca,cert,key}.pem
        └── data/         # dind storage root, bind-mounted to /var/lib/docker
```

`env.json` carries a versioned schema (`EnvSchemaVersion = "1"`) with fields:
`schemaVersion`, `name`, `version` (dind version string), `createdAt`, `status`
(`creating` / `running` / `stopped` / `removed`), `previousContext` (captured
at first activation), `port` (D-20 loopback claim), `digest` (resolved
dind image manifest digest), and `image` (curated image ref — written on the
custom path only, empty on the default path, D-53). Writes are atomic
(same-directory temp + fsync + rename + dir fsync) and the file is never
world-writable (mode 0600).
Reads never take the global lock; only state-mutating commands lock.

### Mutation locking

`registry.AcquireMutationLocks` takes the global `.lock` exclusively for the
short acquisition phase only, then retains the sorted per-environment
`locks/<name>.lock` files for the whole command; `AcquireCreateMutationLocks`
takes the global lock *shared* so independent creates can overlap, retrying
briefly so an exclusive mutation can finish its own acquisition phase. Both
are non-blocking on the per-environment lock: a busy environment fails fast
with `environment '<name>' is busy` rather than queueing. When `activate`
stops a rival environment it also takes that rival's lock
(`registry.TryLockEnvironment`, per-environment only), so a busy rival aborts
the activation instead of being stopped underneath its own command.

The lock name is always **the environment the command mutates**. For every
command but `import` that is the positional argument. For `import` it is
`ImportSource.TargetName()`: the `--name` override when given, the archive's
own root name otherwise. Locking the archive root name instead would leave the
renamed target — its directory, its context, its container — mutated outside
any lock while a concurrent `remove`/`activate`/`import` of that same name ran
in parallel. `TargetName()` is the single definition both the command layer
(which locks) and `lifecycle.Import` (which writes) read.

### Loopback port allocation

`registry.ReservePort` (in `internal/registry/lock.go`) allocates from
`2375..3374`. It consults **both** the persistent env.json claims of every
registered environment (`claimedPorts` scans the registry) **and** a live
socket probe on `127.0.0.1:<port>`. A stopped environment still owns its port
— the env.json record is the persistent claim that outlives the transient
create flock, so a second environment can never be allocated a port that a
stopped environment will bind on next start (host networking: two dind
daemons on one loopback address collide). The per-port flock is held until the
daemon has bound the port (create's handoff from allocation to bind).

## Component diagram

```mermaid
graph TD
    CLI[docker CLI + plugin framework<br/>cmd/dcontext] --> REG[registry<br/>~/.dcontext state]
    CLI --> CTXOPS[contextops<br/>docker context store via re-exec]
    CLI --> OPS[dockerops<br/>pinned host socket client]
    CLI --> LOG[logging<br/>invocation-scoped slog events]

    OPS --> HOST[(host dockerd<br/>unix:///var/run/docker.sock)]
    HOST --> DIND[dind env containers<br/>dcontext-<name>, dcontext-<name>-bootstrap]
    DIND --> ENVDAEMON[env dockerd<br/>127.0.0.1:port, TLS]
    CTXOPS --> CTXSTORE[(docker context store<br/>dcontext-<name> entries)]

    ENVDAEMON -. TLS ping / verify .-> CLI

    subgraph create-pipeline [internal/create]
        TAG[ResolveTag: docker:&lt;X.Y.Z&gt;-dind chain walk]
    end

    subgraph archive-engine [internal/archive]
        PAX[PAX tar + zstd<br/>symlink/xattr/hardlink handling]
    end

    subgraph lifecycle [internal/lifecycle]
        LIFECYCLE[activate / deactivate / remove / export / import]
    end

    CLI --> create-pipeline
    CLI --> lifecycle
    lifecycle --> archive-engine
    lifecycle --> OPS
    lifecycle --> CTXOPS
```

Data-flow direction: command layer (only layer touching the plugin SDK) →
framework-free orchestration (`internal/lifecycle`, `internal/create`) →
infrastructure (`dockerops` pinned client, `contextops` re-exec, `registry`
state files). The environment daemon is contacted only via an explicit TLS
client built from the env's certs — never via ambient clients that follow the
current docker context (which would recurse into the env itself).

## Data flow

### Create pipeline (`internal/create/create.go`)

Run in the locked write-ahead order (D-28); every failure after the
`env.json(creating)` write rolls back only resources this run observed
creating (ownership-aware, reverse creation order):

1. **Validate name** (`create.ValidateName`): charset `[a-z0-9._-]`, max 63
   chars, no `dcontext-` prefix — before any mutation.
2. **Pre-checks**: env dir / container (`dcontext-<name>`) / context must not
   already exist (exact-name container match via anchored regex — Docker's
   `name` filter is a prefix match).
3. **Version pairing** (`create.ResolveTag`): reads host daemon version, walks
   `docker:<X.Y.Z>-dind → docker:<X.Y>-dind → docker:<X>-dind`, verifying each
   candidate's manifest via `DistributionInspect` on the pinned host client;
   captures the winning index digest. Missing tag continues the walk; there is
   **no implicit `latest` fallback**.
4. **Port allocation**: `registry.ReservePort` (persistent env.json claims +
   live probe), holding the per-port flock through the daemon bind.
5. **Write-ahead**: `env.json` with status `creating` is written before any
   external mutation; the env dir is never deleted afterwards.
6. **Pull**: the *resolved* dind image is pulled before any container
   mutation (container create does not pull absent images).
7. **Bootstrap certs**: short-lived `dcontext-<name>-bootstrap` container runs
   the official dind entrypoint (default bridge network — its fixed
   `0.0.0.0:2376` stays unreachable from the host) to generate TLS material
   into `certs/`; the pipeline waits for all three client cert files before
   removing the bootstrap by its observed ID.
8. **Context create**: `docker context create dcontext-<name>` pointing at
   `tcp://127.0.0.1:<port>` with the client cert paths
   (`contextops.Create` re-exec, verified via `ContextExists`).
9. **Env container**: privileged, host network, `data/` → `/var/lib/docker`
   and `certs/` → `/certs` binds, explicit dockerd CMD binding
   `127.0.0.1:<port>` only (never `0.0.0.0`).
10. **Wait-ready**: TLS ping every 500 ms until the daemon answers or 60 s
    deadline (`create.WaitReady`); cert-existence pre-check first.
11. **Pairing re-verify + commit**: env daemon version and storage driver read
    over an explicit TLS client; `vfs` warns (never asserted otherwise);
    `env.json` committed to `running`.
12. **Success line** on stderr; stdout stays pure.

**Custom branch (`--custom-image <name>`).** The steps above are the
default path. With `--custom-image`, the pipeline diverges at three points:
- **Step 3** resolves the name through the curated map (`internal/create/custom.go`,
  a compile-time constant) instead of walking the host-version tag chain — the
  full pinned ref (`ghcr.io/manprint/<name>:1.2.2`) is used as-is and host-version
  pairing is skipped. The name is validated **before** any mutation, and the
  error lists the valid names when it is unknown.
- **Step 6** captures the digest post-pull from the pulled image's `RepoDigests`
  (fail-closed: an empty digest fails create) rather than from the tag-chain
  `DistributionInspect`.
- **Step 11** records the env daemon's **actual** version (read over the TLS
  verify client) plus the `image` ref into `env.json`; a host-vs-custom version
  mismatch produces only a non-blocking stderr warning (D-51/D-59).

### Activate (`internal/lifecycle/activate.go`)

Guard (env-var override check) and preconditions run before mutation. When
the env container is not running, or the current docker context is not
`dcontext-<name>`, `stopRivals` first deactivates every conflicting running
environment — two rival classes: (1) any **other** environment whose env.json
records the same loopback port (the registry scan is the authoritative port
claim — this also repairs envs created before registry-aware port
allocation), and (2) the environment currently selected as the docker
context, regardless of port — which makes activate a true switch (activating
`odoo19` while `il-secondo` is current deactivates `il-secondo`). A port claim
only participates when the target actually has one: a pre-D-20 record with
`port` 0 never "collides" with another port-less record, but the
context-switch class still applies to it. Rival env.json is committed as
`stopped` so state matches the container. The env
container is started, TLS readiness is waited for, the docker context is
switched to `dcontext-<name>` (verified by reading `currentContext` back),
and `env.json` is committed to `running`. Every mutation is journaled
(`activateJournal`) before it is attempted, and a failure at any later step —
a rival stop, the start, readiness, the context switch or the env.json
commit — undoes it in reverse under a cleanup context: the container this run
started is stopped, each stopped rival is restarted under its lock, waited
for, and gets its pre-stop env.json back, and the original current context is
restored (a restarted rival's record is rewritten before its readiness wait,
and a port-less legacy rival is not waited on). Steps that cannot be undone
are joined into the returned error. A
failed activate therefore never leaves a running container beside a `stopped`
env.json, nor the user's previous environment stopped. `previousContext` is captured only on first activation
(empty means Docker's default context); when the current context is another
environment's `dcontext-*` context — about to be stopped as a rival — that
environment's own restore target is inherited instead (else `default`).

### Deactivate (`internal/lifecycle/deactivate.go`)

Restores the context captured at activation (a manually changed current
context is warned about but never alters the restore target; missing
previous context falls back to `default`; a `dcontext-*` restore target whose
daemon is not running also falls back to `default`), stops the container (10 s
grace), commits `stopped`.

### Remove (`internal/lifecycle/remove.go`)

Safety order: stop container → remove the host container (and a leftover
`dcontext-<name>-bootstrap` container from an interrupted create) → switch away from
`dcontext-<name>` context (only when it is currently selected) → remove
context → remove dind data through a root helper container (dind writes
root-owned files into the bind mount, so deletion from the plugin process is
unreliable — the helper runs `dockerops.HelperImage`, which is inspected and
pulled if absent before any helper container is created, so a host that has
never cached it does not fail mid-teardown) → record terminal `removed` state, delete `env.json`, and delete
the env dir. `--force` permits removal of a running or unreadable environment
but never bypasses a failed stop. Non-forced removal requires interactive
confirmation.

### List (`internal/list/list.go`)

Read-only reconcile (D-12): every registry entry is matched against live
container state and the current docker context, and nothing is written back.
A corrupt `env.json` becomes a `partial` row plus a cleanup hint; a registered
environment whose container was removed outside dcontext becomes `missing`
plus a cleanup hint. The current context is read **once** per invocation, not
once per row.

The IMAGE column comes from the live container when one exists. For a
`missing` row there is no container to read, so it falls back to
`registry.ImageRef(env)` — the recorded curated `image` ref for a
custom-image environment, the host-paired `docker:<version>-dind` otherwise.
`registry.ImageRef` is the single derivation shared with import's pull
preflight, so the row describes the image the environment was actually
created from rather than a tag synthesized from `version` (on the custom path
`version` is the env daemon's own version and the synthesized tag would not
even exist).

With zero environments no daemon is contacted at all; with environments
present, a daemon or context-source failure is a hard error rather than a
degraded table.

### Export (`internal/lifecycle/export.go` + `internal/archive`)

Requires the environment to be stopped and not current. Validates local state
(env.json schema, identity, status) and captures a `SourceIdentity` (device,
inode, size, mtime, env.json SHA-256); revalidation happens before packing
and again immediately before the first archive byte. Packing runs **inside a
short-lived helper container** (`dockerops.PackEnvironment`) built from the
pinned `dockerops.HelperImage`: the env dir and the plugin binary itself are
read-only binds, the helper executes the binary's hidden `--archive-helper
pack` mode, archive bytes are stdout and protocol diagnostics are stderr
(marker-framed). The stdout/stderr demultiplexer runs in its own goroutine; on
context cancellation the helper runner halts both sinks, closes the
attachment and drains that goroutine before returning, so nothing is written
into the caller's archive writer (stdout, or a temp file the caller is about
to close and remove) after the command has reported failure. The archive is PAX tar over
streaming zstd (`internal/archive/archive.go`): symlinks are validated against
root escape (absolute targets are rootfs-anchored — the tree is consumed as a
container root), hardlinks are encoded as `TypeLink`, xattrs ride in
`SCHILY.xattr.*` PAX records, special files (device nodes, sockets, FIFOs)
inside the dind storage are skipped as runtime artifacts — except overlay
whiteouts (0:0 character devices that record a file deleted in a container
layer), which are archived as `TypeChar` 0:0 and recreated with `mknodat` on
import; any other device node is still rejected by `Inspect`. Overlay opaque
directories rely on `trusted.overlay.*` xattrs, which the kernel hides from
processes without `CAP_SYS_ADMIN` *without* an error, so the pack/extract
helper runs with `CapAdd: SYS_ADMIN` (not privileged; read-only rootfs,
network `none`) and the helper binary refuses to start without that
capability (`archive.RequireTrustedXattrAccess`). Archives that contain
whiteouts are rejected by binaries older than this change. Setuid/setgid/
sticky modes are converted correctly for PAX. Output is written to a temp file
in the output dir, fsynced, renamed to `<name>-<timestamp>.tar.zst`, and the
directory is fsynced. A stdout variant streams the archive with SIGPIPE-aware
handling: a downstream that closes the pipe early (`| head`) still exits 0
(EXP-03), but the export then warns that the archive on stdout is incomplete
instead of reporting success.

### Import (`internal/lifecycle/import.go`)

The original command-line pathname is never used for extraction:
`SpoolImport` validates a regular seekable input, copies it to a private
spool (`~/.dcontext/tmp/.dcontext-import-*.spool`, mode 0700 directory), and
records its SHA-256 + file identity. The spool is not in `$TMPDIR`: the
extraction helper bind-mounts it, so it must sit where the daemon already sees
dcontext's files, and a tmpfs `/tmp` would hold the whole archive in RAM.
Each spool is held under an exclusive flock while open; creating one sweeps
spools older than a minute whose lock is free — the orphans of a hard-killed
import. `archive.Inspect` performs a complete, non-mutating validation
pass (single root, entry bounds, path/type checks, symlink-escape checks,
PAX metadata checks incl. ACL validation, env.json decode + identity match)
and computes exact space requirements; a statfs-backed space check runs
against the target filesystem before any mutation. `--force` replacement
journals the old environment (container snapshot, context existence, env
state, current-context) and restores it on rollback; without `--force`, any
existing artifact is a hard error. Extraction happens inside the same pinned
helper image (`--archive-helper extract`) into a sibling stage directory, then
the stage is renamed into place. Image preflight (`preflightImage`) verifies the
archived digest against the local image's repo digests, pulling the tagged
image only when absent. When the tag now names another build (moved upstream,
or retagged by a newer local pull) the archived build is pulled by digest
(`<repo>@<digest>`, with a warning) and the container runs that pinned
reference; a tag this run pulled for nothing is released first, and a digest
pull that still mismatches fails before extraction. The tag ref comes from `imageReference`
(`internal/lifecycle/import.go`): a custom env's recorded `env.Image` is used
**verbatim** (so a custom archive rebuilds from its exact pinned ghcr ref),
and the legacy `docker:<version>-dind` fallback applies only to old archives
with no `image` field. A pulled image is owned by the run and removed on
rollback. The archived loopback port is kept only when this host can honor
it (`registry.ClaimPort`: no other env.json records it, its port flock is
free, and it binds — the bind probe is skipped only when `--force` replaces
the running daemon that holds that same port); otherwise `ReservePort` picks a
fresh one and a warning names the change. After swap, the new context is
created and the container started, with journaled rollback on every failure.
Stage (`.<name>-import-stage-*`) and backup (`.<name>.import-backup`)
directories are dot-prefixed; environment names may not start with a dot, and
the registry scan skips dot-directories.

## Host networking model and TLS

Every env dind container runs with `NetworkMode: host`. The explicit dockerd
CMD binds the daemon on `127.0.0.1:<port>` only — never `0.0.0.0` — which is
what makes concurrent environments possible (the official entrypoint's fixed
`0.0.0.0:2376` bind is avoided). One dind daemon per loopback port; the
registry's persistent port claims plus activate's rival-stopping enforce
uniqueness.

TLS is mandatory: the daemon runs with `--tlsverify` and the
entrypoint-generated server certs; the client connects with the env's
`certs/client/{ca,cert,key}.pem`. The TLS handshake is the mechanism that
binds a client to the correct daemon — a rival daemon answering on the same
port fails the x509 check (every dind CA is subject-named `docker:dind CA`
but keyed differently). The docker context `dcontext-<name>` embeds the same
cert paths, so `docker` commands through that context use identical
verification.

## Docker plugin integration

- `main.go` wires into the Docker CLI via the official plugin framework
  (`github.com/docker/cli/cli-plugins/plugin`), schema version `0.1.0`,
  vendor `dcontext`. The `--archive-helper` hidden mode dispatches the
  in-binary archive pack/extract implementation used inside the helper
  container.
- The binary is built as `docker-dcontext` (`make build`,
  `CGO_ENABLED=0 go build -trimpath ./cmd/dcontext`) and installed to
  `~/.docker/cli-plugins/docker-dcontext` (`make install`), which enables the
  `docker dcontext` subcommand.
- The root `PersistentPreRunE` chains the framework's
  `plugin.PersistentPreRunE` (cobra runs only the nearest hook, so without the
  chain global flags such as `--config` and CLI-socket cancellation would be
  skipped). It then installs interrupt handling: the first SIGINT/SIGTERM
  cancels the command context so the running command rolls back what it
  created (rollback and teardown use `context.WithoutCancel` plus a timeout);
  the third forces exit — the contract the Docker CLI expects from plugins in a
  terminal, where signals reach the plugin directly.
- The docker context store is written **only** through re-exec of the
  invoking CLI (`DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND`, fallback `docker`),
  with args passed as a slice — never through a shell. Each child gets
  `DOCKER_CONFIG` pinned to the plugin's config dir, and a failed child's
  stderr is included in the returned error.
- Mutating operations are guarded against ambient `DOCKER_HOST`,
  `DOCKER_CONTEXT`, `DOCKER_TLS_VERIFY`, `DOCKER_CERT_PATH` overrides
  (`contextops.CheckEnvVars`), which would make context mutation a no-op.
- Since v1.2, every command entry/exit emits one structured slog event (JSON
  on stderr) with command, environment, result, duration and a classified
  error field; the `--log-level` global flag and the `DCONTEXT_LOG_LEVEL`
  environment variable control verbosity (`internal/logging`). Logging is
  redaction-safe and never touches stdout streams or the `--archive-helper`
  marker protocol.
- Command set (`cmd/dcontext/root.go`): `list`, `create`, `activate`,
  `deactivate`, `remove`, `export`, `import`.

## Key abstractions

| Abstraction | Location | Role |
|---|---|---|
| `registry.Env` / `registry.Scan` / `registry.WriteEnv` / `registry.ImageRef` | `internal/registry/env.go`, `scan.go`, `write.go` | versioned per-environment state; partial-error scan semantics; atomic writes; the single image-reference derivation shared by list and import |
| `registry.MutationLocks` / `AcquireMutationLocks` / `AcquireCreateMutationLocks` / `ReservePort` | `internal/registry/lock.go` | nonblocking flock-based mutation locking (global reservation + sorted per-env locks); persistent port claims |
| `dockerops.Host` | `internal/dockerops/dockerops.go` | pinned host-socket accessor implementing every consumer-side interface (list, lifecycle, create) |
| `dockerops.HelperImage` / `ensureHelperImage` | `internal/dockerops/helper_image.go` | the one pinned image every short-lived root helper runs, inspected and pulled on demand before a helper container is created |
| `create.RunOptions` / `HostOps` / `CtxOps` / `Waiter` / `Verifier` | `internal/create/create.go` | consumer-side seams for the create pipeline |
| `create.ResolveTag` / `create.ValidateName` / `create.WaitReady` | `internal/create/tag.go`, `name.go`, `wait.go` | tag-chain resolution, name validation, TLS readiness polling |
| `create.CustomImageRef` / `create.CustomImageNames` / `create.ValidateCustomImage` | `internal/create/custom.go` | curated custom-image map (single source of truth), sorted name listing (help/error), exact-match validation before mutation |
| `lifecycle.RunOptions` (+ `HostOps`, `CtxOps`, `StateOps`, `ArchiveOps`, `ImportHost`, `SnapshotHost`) | `internal/lifecycle/lifecycle.go` | injectable dependency seams for lifecycle orchestration |
| `archive.Pack` / `archive.Inspect` / `archive.Extract` | `internal/archive/archive.go` | streaming PAX/zstd engine: validation pass, space accounting, rootfs-anchored extraction via `os.OpenRoot` |
| `archive.SourceIdentity` / `archive.SpaceChecker` | `internal/archive/archive.go` | export source immutability anchor; statfs space checks |
| `contextops` re-exec + `CurrentContext` | `internal/contextops/*` | the only channel to the docker context store and config file |
| `list.Compose` / `list.Row` / renderers | `internal/list/*` | read-only reconcile of registry vs. live container/context state (one current-context read per invocation); table/JSON/quiet render |
| `logging` (slog config, event schema, redaction) | `internal/logging/*` | invocation-scoped structured diagnostics on stderr (v1.2) |

## Directory structure rationale

```
cmd/dcontext/          CLI layer — the ONLY package allowed to touch the plugin SDK
internal/archive/      portable archive policy: PAX tar + zstd streaming, validation-first
internal/contextops/   docker context-store channel (CLI re-exec, config reads)
internal/create/       create pipeline: validators, tag resolution, wait-ready
internal/dockerops/    the only channel to the host Docker daemon (pinned socket)
internal/lifecycle/    activate/deactivate/remove/export/import orchestration
internal/list/         environment list view (pure library, no SDK dependency)
internal/logging/      invocation-scoped slog diagnostics, redaction, event schema
internal/registry/     per-environment state registry + locking + port allocation
scripts/uat/           automated end-to-end UAT scenarios (make test-e2e)
```

`internal/` packages stay framework-free (no cobra, no plugin SDK) so they can
be unit-tested without a Docker daemon; the command layer wires production
implementations (pinned host, re-exec context ops) into the consumer-side
interfaces, and tests inject fakes. `dockerops` forbids ambient client
constructors entirely — every host-daemon operation goes through the single
pinned socket, which is what prevents a dcontext environment active in the
current docker context from recursively swallowing plugin traffic.

## Development workflow

dcontext is developed under a GSD-driven workflow (`.opencode/gsd-core`):
milestones decompose into phases, each phase into plans with verification
loops. Shipped milestones (see `.planning/`):

1. **v1.0 "Core dind Environments"** (shipped 2026-08-14) — Phases 1-4,
   15 plans, 18/18 requirements: scaffold/registry/list, create with version
   pairing and TLS bootstrap, activate/deactivate/remove with context
   switching, export/import foundations and mutation locking.
2. **v1.1 "Import/Export Streaming"** (shipped 2026-08-15) — Phases 5-7:
   streaming archive plumbing, stdout export / stdin import, SIGPIPE
   discipline.
3. **v1.2 "logging-helper"** (completed 2026-08-15) — Phases 8-10: slog
   logging contract and redaction, command instrumentation with boundary
   events, declarative Cobra help and automated quality gates (stream purity
   and helper-protocol isolation).

Design decisions are recorded as `D-<n>` references throughout the source
comments (e.g., D-28 write-ahead order, D-35 tag resolution, D-37 context
guard), with the full record in `.planning/`.
