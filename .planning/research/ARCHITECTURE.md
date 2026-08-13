# Architecture Research

**Domain:** Docker CLI plugin (Go) — isolated docker-in-docker environments managed via native docker contexts
**Researched:** 2026-08-13
**Confidence:** HIGH (primary sources: docker/cli source, local context store, official-images manifests)

## Standard Architecture

### System Overview

```
┌────────────────────────────────────────────────────────────────────────────┐
│                        docker CLI (host, 27+)                              │
│  ┌──────────────────────────────────────────────────────────────────────┐  │
│  │  resolution: ~/.docker/cli-plugins/docker-dcontext                   │  │
│  │  invocation: docker dcontext create ...  → executes binary           │  │
│  │  validation: hidden subcommand `docker-cli-plugin-metadata`          │  │
│  └──────────────────────────────────┬───────────────────────────────────┘  │
└─────────────────────────────────────┼──────────────────────────────────────┘
                                      │ exec (binary)
┌─────────────────────────────────────┴──────────────────────────────────────┐
│                          dcontext plugin (Go)                               │
│  ┌──────────────┐ ┌──────────────┐ ┌──────────────┐ ┌──────────────────┐   │
│  │ cmd/ (cobra) │ │ state/       │ │ dockerops/   │ │ contextops/      │   │
│  │ create       │ │ env registry │ │ moby SDK     │ │ docker context   │   │
│  │ activate     │ │ env.json     │ │ host client  │ │ create/use/rm    │   │
│  │ list         │ │ reconcile    │ │ (explicit    │ │ (exec CLI)       │   │
│  │ export/...   │ │ flock locks  │ │  socket)     │ │ env-var guard    │   │
│  └──────┬───────┘ └──────┬───────┘ └──────┬───────┘ └────────┬─────────┘   │
├─────────┴─────────────────┴────────────────┴──────────────────┴─────────────┤
│                          export/ (tar + zstd pipeline)                       │
│                          (tar CLI w/ xattrs → klauspost/compress zstd)       │
├──────────────────────────────────────────────────────────────────────────────┤
│  host daemon        docker context store        ~/.dcontext/                │
│  unix:///var/run/   ~/.docker/contexts/meta/    environments/<name>/        │
│  docker.sock        <sha256(name)>/meta.json    ├── data/  (bind mount →    │
│  (SDK, ops)         ~/.docker/config.json       │   /var/lib/docker)        │
│                     currentContext (use/verify) ├── env.json                │
│                                                  └── .lock                  │
│  dind container `dcontext-<name>`: docker:<v>-dind, --privileged,           │
│  network host, bind ~/.dcontext/.../data → /var/lib/docker                  │
└──────────────────────────────────────────────────────────────────────────────┘
```

### Component Responsibilities

| Component | Responsibility | Typical Implementation |
|-----------|----------------|------------------------|
| `cmd/` (cobra root) | Command tree `create/activate/deactivate/list/remove/export/import`; wired through `plugin.Run(makeCmd, metadata.Metadata)` | `github.com/docker/cli/cli-plugins/plugin` + `github.com/spf13/cobra` |
| `state/` | Environment registry: `~/.dcontext/environments/<name>/env.json` (name, created, daemonVersion, dindImage, containerID, status, previousContext); reconciliation of container/context vs metadata; per-env + global `flock` locks | JSON files written via temp-file + atomic rename; `gofrs/flock` or `syscall.Flock` |
| `dockerops/` | All host-daemon engine ops: `ServerVersion`, `ImagePull`, `ContainerCreate/Start/Stop/Remove/Inspect`, wait-for-ready ping loop | moby SDK `github.com/docker/docker/client` with **explicit** host client (`unix:///var/run/docker.sock`, API-version negotiation) |
| `contextops/` | Docker context lifecycle: `create dcontext-<name>`, `use`, `rm`; DOCKER_HOST/DOCKER_CONTEXT guard; verify via config.json `currentContext` | `exec` of `docker context ...` (args slice, no shell) |
| `export/` | Stop-dind → tar (with xattrs) → zstd stream → `tar.zstd`; import inverse + stale-state cleanup | `exec tar --xattrs-include='*' --acls` piped through `klauspost/compress/zstd` |
| `lock/` | Exclusive per-environment + registry locks; non-blocking with "busy" error | flock on `~/.dcontext/environments/<name>/.lock` and `~/.dcontext/.lock` |

## Recommended Project Structure

```
dcontext/
├── cmd/
│   ├── main.go            # plugin.Run(makeCmd, metadata.Metadata{SchemaVersion:"0.1.0", Vendor:...})
│   ├── root.go            # cobra tree: create/activate/deactivate/list/remove/export/import
│   ├── create.go
│   ├── activate.go        # + deactivate
│   ├── list.go
│   ├── remove.go
│   └── export.go          # + import
├── internal/
│   ├── state/
│   │   ├── registry.go    # envs.json index, env.json read/write (atomic), path helpers
│   │   ├── reconcile.go   # container/context state vs metadata → EnvironmentStatus
│   │   └── names.go       # env name validation [a-z0-9_-], container/context name derivation
│   ├── dockerops/
│   │   ├── client.go      # host client factory (explicit socket, negotiation)
│   │   ├── version.go     # ServerVersion → dind image tag resolution + fallbacks
│   │   ├── container.go   # create/start/stop/rm/inspect dind container
│   │   ├── image.go       # ImagePull with fallback tags
│   │   └── waitready.go   # ping-until-ready loop w/ timeout
│   ├── contextops/
│   │   ├── guard.go       # DOCKER_HOST/DOCKER_CONTEXT/--context detection
│   │   ├── create.go      # docker context create dcontext-<name> --docker host=tcp://localhost:2375
│   │   ├── use.go         # docker context use + verify config.json
│   │   └── remove.go      # docker context rm
│   ├── export/
│   │   ├── tar.go         # tar CLI wrapper (xattrs/acls), path-safety validation on extract
│   │   ├── zstd.go        # klauspost streaming writer/reader
│   │   └── import.go      # decompress → extract → stale-state cleanup → env.json write
│   └── lock/
│       └── lock.go        # flock helper (shared for env + registry)
├── go.mod                 # require github.com/docker/cli, github.com/docker/docker, klauspost/compress
└── Makefile               # build → ~/.docker/cli-plugins/docker-dcontext
```

### Structure Rationale

- **`internal/` packages are pure Go libs; only `cmd/` touches the plugin SDK.** Keeps the docker-cli dependency surface in one place; unit-testable without invoking the CLI framework.
- **`state/` owns the only persistent truth dcontext writes** (`~/.dcontext/`). It never writes `~/.docker/contexts/` or `~/.docker/config.json` directly — the context store is owned by the docker CLI (see Anti-Patterns).
- **`dockerops/` vs `contextops/` split mirrors the two integration channels**: Engine API (SDK) vs CLI-level context store (exec). Do not merge — they have different failure modes, auth models, and test strategies.
- **`export/` isolated** because it's the only component with heavy I/O + compression; also the only one that must handle untrusted input (imported tar).

## Architectural Patterns

### Pattern 1: Write-Ahead Metadata + Reconciliation

**What:** `env.json` is written with a `status` field (`creating|ready|stopped|corrupt`) *before* each state-changing operation; every command starts by reconciling metadata against reality (container inspect via SDK, context existence via `docker context ls`), repairing or reporting drift.

**When to use:** All stateful commands; unavoidable because docker CLI/docker daemon are external actors that can change state behind the plugin (user runs `docker rm`, `docker context rm`, daemon restart).

**Trade-offs:** Slightly more code; in exchange crash-consistent create/remove and self-healing `list`.

**Example:**
```go
type Environment struct {
    Name            string `json:"name"`
    Created         time.Time `json:"created"`
    DaemonVersion   string `json:"daemon_version"`   // host daemon at create time
    DindImage       string `json:"dind_image"`       // resolved tag, e.g. docker:27.5.1-dind
    ContainerID     string `json:"container_id"`
    Status          string `json:"status"`           // creating|ready|stopped|corrupt
    PreviousContext string `json:"previous_context"` // for deactivate restore
}

// reconcile compares env.json with docker inspect + docker context ls,
// returns a corrected status; called at the start of every command.
func (r *Registry) Reconcile(ctx context.Context, e *Environment) (Status, error)
```

### Pattern 2: Guard → Verify → Activate

**What:** Every context switch is wrapped: (1) refuse when `DOCKER_HOST` / `DOCKER_CONTEXT` / `--context` is set (they override `docker context use` by design — docker/cli #1809, #3765); (2) record previous context from `~/.docker/config.json` `currentContext` before switching; (3) `docker context use dcontext-<name>`; (4) verify `currentContext` actually equals the target (reads config.json back — the same file `docker context use` writes).

**When to use:** `activate`/`deactivate`. Non-negotiable: the whole product premise is "context switch actually works".

**Trade-offs:** One extra file read; protects against the single most common dcontext failure mode.

**Example:**
```go
if os.Getenv("DOCKER_HOST") != "" || os.Getenv("DOCKER_CONTEXT") != "" {
    return fmt.Errorf("DOCKER_HOST/DOCKER_CONTEXT override docker context: activate would have no effect (unset them)")
}
prev, err := cfgfile.ReadCurrentContext()          // ~/.docker/config.json
execDocker("context", "use", "dcontext-"+name)
if got := cfgfile.ReadCurrentContext(); got != "dcontext-"+name {
    return fmt.Errorf("context switch failed: active context is %q", got)
}
```

### Pattern 3: Explicit Host Client

**What:** Never use the plugin-framework `dockerCLI.Client()` for host-daemon operations. The framework binds the client to the *current* context — when an environment is active, that client would talk to the dind daemon itself. Build a dedicated client pinned to the host socket.

**When to use:** Every `dockerops/` call.

**Trade-offs:** Ignores `DOCKER_HOST`-style customization for the host connection — correct for this product: dcontext *manages* host docker, it is not meant to run against remote hosts.

**Example:**
```go
func HostClient() (*client.Client, error) {
    return client.NewClientWithOpts(
        client.WithHost("unix:///var/run/docker.sock"),
        client.WithAPIVersionNegotiation(), // client supports 27+ daemons of any version
    )
}
```

### Pattern 4: Pipeline with Rollback

**What:** `create` is a linear step pipeline (mkdir → pull → container create → start → wait-ready → context create → finalize env.json). Each step records a cleanup action; on failure, run cleanups in reverse and leave env.json `status:corrupt` only if something is unrecoverable.

**When to use:** `create`, `import`, `remove`.

**Trade-offs:** Rollback code is the subtle part; keep cleanups idempotent (remove-by-name tolerates missing).

### Pattern 5: Global vs Per-Environment Locks

**What:** Registry mutations (`create`, `remove`, `import`) take the global `~/.dcontext/.lock`; per-environment mutations (`activate`, `deactivate`, `export`, `remove <name>`) take `~/.dcontext/environments/<name>/.lock`. `flock` with `LOCK_NB` → clear "environment is busy" error instead of blocking.

**When to use:** All commands; concurrency is the cheap-to-prevent, expensive-to-debug class of bugs here.

**Trade-offs:** Locks are per-machine (flock is local) — fine: dcontext is single-host by design.

## Data Flow

### Create

```
dcontext create prod
    ↓
[state] mkdir ~/.dcontext/environments/prod/{data,}  + write env.json(status=creating) [atomic rename]
    ↓
[dockerops] HostClient().ServerVersion() → "27.5.1"  → resolve tag: docker:27.5.1-dind
    ↓ (fallbacks: 27.5-dind → 27-dind on 404)
[dockerops] ImagePull(docker:27.5.1-dind)
    ↓
[dockerops] ContainerCreate: name=dcontext-prod, image=docker:27.5.1-dind,
            privileged, network=host, binds={data:/var/lib/docker}
    ↓
[dockerops] ContainerStart → wait-ready ping loop (tcp://localhost:2375, timeout)
    ↓
[contextops] docker context create dcontext-prod --docker "host=tcp://localhost:2375"
             --description "dcontext environment prod"
    ↓
[state] env.json: containerID, dindImage, status=ready  [atomic rename]
    ↑ on failure at any step: rollback executed steps (stop/rm container, rm context, rm dir)
```

### Activate / Deactivate

```
dcontext activate prod
    ↓
[contextops] guard: DOCKER_HOST/DOCKER_CONTEXT set? → error
    ↓
[state] env.json.status: stopped? → ContainerStart + wait-ready
    ↓
[state] record PreviousContext = ~/.docker/config.json currentContext → env.json
    ↓
[contextops] docker context use dcontext-prod → verify config.json
```
```
dcontext deactivate prod
    ↓
[contextops] guard → docker context use <PreviousContext|default> → verify
    ↓
[dockerops] ContainerStop (resource saving, per Key Decision)
    ↓
[state] env.json status=stopped
```

### Export / Import

```
dcontext export prod → prod.tar.zstd
    ↓ (lock env)
[dockerops] ContainerStop + wait for exit
    ↓
[exec tar] tar -C data -cf - --xattrs-include='*' --acls .      (xattrs required by overlayfs state)
    ↓ stream
[zstd] klauspost NewWriter(out, SpeedBetterCompression) → io.Copy → Close
    ↓
[state] write to temp file → atomic rename → unlock
```
```
dcontext import prod.tar.zstd
    ↓ (lock registry; block if name exists without --force)
[zstd] NewReader(in) → stream
[exec tar] extract -C environments/prod/data --xattrs-include='*' --acls  (+ path-safety validation)
    ↓
[state] cleanup stale containerd state: rm -rf data/containerd data/tmp   (MEDIUM confidence; see Pitfalls)
    ↓
[dockerops] create+start container (image tag from env.json or current daemon) → wait-ready
    ↓
[contextops] context create → env.json ready
```

### List (reconciliation read path)

```
dcontext list
    ↓
[state] read envs.json + each env.json
    ↓
[dockerops] inspect container by containerID → running|stopped|missing
[contextops] docker context ls --format json → context present? current?
    ↓
[state] synthesize row: name, status (reconciled), active(*), size (du -sh, cached in env.json), created
         + flags: orphan container (dcontext-* not in registry), orphan context
```

## Scaling Considerations

| Scale | Architecture Adjustments |
|-------|--------------------------|
| 1–20 environments on one host (target) | As designed: flock is local, daemon serializes engine ops, host network avoids port conflicts |
| 20–100 environments | `list` size computation becomes the first bottleneck — refresh `size` lazily (on stop/export only), cache in env.json; consider parallel inspect with errgroup |
| Beyond one host | Out of scope by constraint (no multi-host). flock semantics would need replacement (distributed lock) — do not pre-build |

### Scaling Priorities

1. **First bottleneck:** `list` computing `du -sh` per env on every call (I/O bound). Fix: cache size in env.json, refresh only on stop/export/import.
2. **Second bottleneck:** disk space on the host (dind data dirs are full Docker daemon roots). `list` should surface per-env size prominently; export cleans nothing by itself.

## Anti-Patterns

### Anti-Pattern 1: Ambient `dockerCLI.Client()` for host operations

**What people do:** use the client handed to the plugin by `plugin.Run` for container ops.
**Why it's wrong:** it follows the *current* docker context — when `dcontext-<env>` is active (the product's normal state!), every host op targets the dind daemon. Creates a recursion trap: activating env B while env A is active would create B's container *inside* A.
**Do this instead:** dedicated client pinned to `unix:///var/run/docker.sock` with API negotiation (Pattern 3).

### Anti-Pattern 2: Writing the docker context store directly

**What people do:** hand-craft `~/.docker/contexts/meta/<id>/meta.json` and tls dirs to skip `docker context create`.
**Why it's wrong:** the store layout (sha256-of-name dirs, Metadata/Endpoints schema, tls dirs) is CLI-internal and version-movable; a typo corrupts the user's whole docker config.
**Do this instead:** always `exec docker context create/use/rm`. The store format is documented in research only for read-side debugging (`docker context ls --format json` is the supported read API).

### Anti-Pattern 3: Shell interpolation of environment names

**What people do:** `fmt.Sprintf("docker context create dcontext-%s ...", name)` executed via `sh -c`.
**Why it's wrong:** env names are user input; `; rm -rf /` in a name becomes host-level RCE. Also names flow into container names, image tags, paths.
**Do this instead:** validate names against `^[a-z0-9][a-z0-9_-]*$` at entry, then use `exec.Command("docker", "context", "create", ...)` with an args slice (no shell) everywhere.

### Anti-Pattern 4: docker save/split for export

**What people do:** `docker save | gzip` or exporting volumes separately.
**Why it's wrong:** split-state (images vs containers vs volumes) — restore is multi-step and lossy; constraint explicitly rejects it.
**Do this instead:** stop dind, tar the whole `/var/lib/docker` (bind dir) — single consistent snapshot including images, containers, volumes, build cache.

### Anti-Pattern 5: Activate via environment variables

**What people do:** print `export DOCKER_HOST=...` instructions or eval scripts.
**Why it's wrong:** a CLI plugin cannot modify the parent shell's environment; and DOCKER_HOST overrides contexts by design. Non-persistent, non-transparent.
**Do this instead:** native `docker context use` — persistent across shells, transparent to `docker context ls`, undoes with `deactivate`.

### Anti-Pattern 6: Unbounded wait for dind readiness

**What people do:** start container, declare success; or wait forever.
**Why it's wrong:** dockerd takes seconds to boot; a broken environment (bad import, fs error) hangs the command or yields a context that errors later.
**Do this instead:** ping `tcp://localhost:2375` loop with timeout (≈60s default) and a clear failure message; surface container logs on timeout.

### Anti-Pattern 7: Importing a tar without path validation

**What people do:** stream-extract directly into `environments/<name>/data`.
**Why it's wrong:** a malicious/foreign tar can contain `../` paths or absolute paths → writes outside the environment dir.
**Do this instead:** validate every tar header (no `..`, no absolute, reject device/special files) before writing; extract with `tar --no-overwrite-dir` semantics into a fresh dir.

## Integration Points

### External Services

| Service | Integration Pattern | Notes |
|---------|---------------------|-------|
| Host docker daemon | moby SDK, explicit `unix:///var/run/docker.sock`, `WithAPIVersionNegotiation` | Version-agnostic client (27+); `ServerVersion()` for pairing |
| Docker CLI (context store) | `exec docker context create/use/rm/ls`, args slice, parse stdout | Context store has no Engine API; CLI is the supported interface |
| `~/.docker/config.json` | Read `currentContext` (verify after `use`), read `cliPluginsExtraDirs` (not used for writing) | Written only by `docker context use` — dcontext never writes it |
| Docker Hub | `ImagePull(docker:<v>-dind)` | Tag fallback chain exact → minor → major |
| Host filesystem | `~/.dcontext/` (env.json, data/, .lock), `~/.docker/cli-plugins/` (install target) | All registry writes atomic (temp + rename) |

### Internal Boundaries

| Boundary | Communication | Notes |
|----------|---------------|-------|
| `cmd/*` ↔ `state/` | direct calls | Commands are thin; validation of names happens in `state/names.go` (single choke point) |
| `cmd/*` ↔ `dockerops/` | direct calls, context.Context | Timeouts: pull (long), wait-ready (60s) |
| `cmd/*` ↔ `contextops/` | direct calls | Guard runs first in activate/deactivate/remove |
| `state/` ↔ `dockerops/`+`contextops/` | via reconcile in `cmd/` | `state/` never calls docker itself — keeps registry testable without a daemon |
| `export/` ↔ `dockerops/` | stop/start hooks | Export must hold env lock across the whole pipeline |

## Build Order Recommendation (dependency-driven)

1. **Phase 1 — Plugin skeleton + registry + list.** `plugin.Run` entrypoint, metadata, install target, name validation, env.json read/write, reconcile scaffolding, `list` (containers/contexts via real daemon calls). Proves: entrypoint mechanics, state layout, SDK + exec dual-channel, name safety. Everything else builds on these.
2. **Phase 2 — create + version pairing.** Version detection, tag fallback chain, pull, container create/start, wait-ready, context create, write-ahead + rollback. Largest phase; depends on Phase 1 registry + dockerops client.
3. **Phase 3 — activate/deactivate + guard.** DOCKER_HOST/DOCKER_CONTEXT guard, previous-context restore, auto-start on activate, stop on deactivate, config.json verification. Depends on Phase 2 (container lifecycle) + Phase 1 (contextops).
4. **Phase 4 — remove + orphan handling.** Confirmation/`--force`, rollback-style teardown (container stop/rm, context rm, data dir rm), orphan detection/prune from `list`. Depends on Phases 1–3.
5. **Phase 5 — export/import + locking.** flock (global + per-env), tar CLI xattr wrapper, zstd streaming, import validation + stale-state cleanup, busy-error UX. Locking helper can land in Phase 1 but full enforcement ships here. Depends on Phase 2 (container lifecycle reuse).

## Open Research Flags

- **dind TCP security (HIGH relevance):** with `--network host`, the dind daemon listens unauthenticated on `localhost:2375` of the host — root-equivalent access for any local process/user. Document as accepted risk; optional mitigation: `DOCKER_TLS_CERTDIR` + TLS context endpoint (needs cert volume) or `iptables` restriction. Needs decision in planning.
- **Restore stale-state cleanup (MEDIUM confidence):** community reports of dockerd failing after `/var/lib/docker` restore (containerd state / overlay attrs); mitigation `rm -rf data/containerd data/tmp` pre-first-start needs verification in Phase 5 spike.
- **`docker context use` output vs config.json:** verification read target is `~/.docker/config.json` `currentContext`; confirm exact precedence vs `DOCKER_CONTEXT` env in Phase 3 spike (guard makes it moot in practice).

## Sources

- docker/cli source (master): `cli-plugins/plugin/plugin.go`, `cli-plugins/manager/manager.go`, `cli-plugins/metadata/metadata.go` — HIGH (primary)
- docker/cli issues #1809, #3765, #6151 (DOCKER_HOST overrides context; precedence warnings) — HIGH (maintainer-confirmed behavior)
- docker-library/official-images PRs #18442/#18492 (tag scheme `<ver>-dind`, `27-dind` floating) — HIGH (primary manifest)
- Local primary source: `~/.docker/contexts/meta/7017e5d6…/meta.json` (store format, sha256-of-name verified: `sha256("test-fabio")` = dir name) — HIGH
- docs.docker.com context create reference + docker.com blog (dind context `tcp://127.0.0.1:2375` pattern) — MEDIUM
- moby/moby #31600 (bind-mounting /var/lib/docker per-daemon; exclusive-access rule) — HIGH
- devcontainers/features #1645/#1653 + tteck/Proxmox #615 (containerd stale-state / restore failure reports) — MEDIUM
- klauspost/compress zstd README + encoder_options.go — HIGH (primary)
- stackoverflow 73782128 (tar --xattrs-include='*' --acls for docker data restore) — LOW/MEDIUM

---
*Architecture research for: dcontext v1.0 — dind environments via docker contexts*
*Researched: 2026-08-13*
