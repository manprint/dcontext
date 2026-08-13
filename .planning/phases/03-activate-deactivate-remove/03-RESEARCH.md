# Phase 3: Activate, Deactivate & Remove - Research

**Researched:** 2026-08-13
**Domain:** Docker CLI plugin (Go) — environment lifecycle management via native docker context switching (activate/deactivate) and safe removal (root-owned dirs, broken-state recovery)
**Confidence:** HIGH (all core claims verified live this session on Docker 29.7.2 + moby client v0.5.1 SDK; all API signatures source-read from module cache)

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions
- **D-36:** `deactivate` ALWAYS restores `previousContext` registered at activation. If the current docker context differs from the activation target (manual `docker context use` detected), a warning is printed to stderr but restore proceeds regardless — deterministic per SC5.
- **D-37:** Context-switch env-var guard covers **all four** variables: `DOCKER_HOST`, `DOCKER_CONTEXT`, `DOCKER_TLS_VERIFY`, `DOCKER_CERT_PATH`. `activate`, `deactivate`, and `remove` ALL block with a clear error listing the offending variable(s) + `unset` instruction. No state mutation.
- **D-38:** `remove` handles `status: creating` environments (no env container yet): stops the context rm step silently if no context, removes the data dir via helper, records env.json status `removed`. Never fails just because the container was never created.
- **D-39:** `remove --force` on a broken/partial env reconstructs targets from the `dcontext-<name>` namespace: scans for a container with that exact name, the matching docker context, and the env dir — cleans up whatever exists. Does NOT require a parseable env.json.
- **D-40:** `deactivate` uses `docker stop dcontext-<nome>` with default 10s timeout (SIGTERM → SIGKILL). If the container is already stopped/exited (crash, killed externally), stop is a no-op (not an error). Context rm only after stop succeeds or no-container.

### the agent's Discretion
- A8: read-only commands (list, info, ls) are NOT env-var-guarded
- A9: activate on already-running env = no-op success (container already up, context already set)
- A10: `deactivate` restores previousContext even if that context no longer exists (warns, sets currentContext=null or removes the field)
- A11: `remove` on a `running` env = BLOCKED (SC4), requires `deactivate` first or `--force`
- A12: previousContext for Phase 1 envs (created but never activated) = "default" (set at first activate)

### Deferred Ideas (OUT OF SCOPE)
- `--format json` completo su list (LIFE-09) — v2
- `sizeCache` nel env.json — scartato (D-08)
- Auto-repair context mancanti — scartato (D-14)
</user_constraints>

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| LIFE-02 | `dcontext activate [name]` — avvia il container se fermo (wait-ready), esegue `docker context use dcontext-<name>`, salva `previousContext` nello stato | PreviousContext field already in Env struct (`internal/registry/env.go:41`); contextops package provides re-exec seam + CurrentContext; dockerops provides ContainerState + StopContainer; activate flow verified from Phase 2 create patterns |
| LIFE-03 | `dcontext deactivate [name]` — ripristina il context precedente registrato all'attivazione (non `default`), ferma il container | PreviousContext restore verified: `docker context use <previousContext>` succeeds on dead endpoint (verified live); `ContainerStop` on exited container is no-op (verified live via SDK); stop-by-name works (verified) |
| LIFE-05 | `dcontext remove [name]` — blocco se attivo, conferma (o `--force`), ordine sicuro: stop → `docker context rm` → rimozione dir via helper container | `docker context rm` idempotent on missing context (verified live, already handled by contextops.Remove); `docker context rm` on current context requires `--force` (verified live) — remove must switch context away first or use `--force`; root-owned dir removal via helper container verified (verified live) |
| SEC-01 | `activate`/`deactivate`/`remove` bloccano se `DOCKER_HOST`/`DOCKER_CONTEXT` sono settate | Precedence verified live: DOCKER_HOST > DOCKER_CONTEXT > config.json currentContext; env-var guard confirmed necessary — context use succeeds at config level but env vars override at runtime |
| STATE-04 | Stati `missing`/`partial` visibili in list; `remove` gestisce stati rotti | env.json corrupt → `partial` already handled by registry.Scan (D-13); remove --force reconstructs from dcontext-<name> namespace (D-39); pre-existing `dcontext-*` resources must be cleaned |
</phase_requirements>

## Summary

Phase 3 delivers the three lifecycle commands that make dcontext environments actually switchable: **activate** (start container + `docker context use` + save previousContext), **deactivate** (restore previousContext + stop container), and **remove** (stop → context rm → helper-delete data dir + env.json status). The phase reuses all of Phase 1's contextops re-exec seam and Phase 2's dockerops Host facade + write-ahead env.json pattern — it adds only three new primitives: (1) `contextops.Use` (re-exec `docker context use` + verify config.json), (2) `contextops.Guard` (env-var check on all four D-37 variables), and (3) `dockerops.StopContainer` (SDK ContainerStop with 10s timeout).

The critical behavioral discoveries, all **verified live this session** on Docker 29.7.2:

1. **`docker stop` on an already-exited container is a no-op (exit 0 / SDK returns nil)** — confirmed at both CLI and moby client v0.5.1 SDK level via `ContainerStop`. `ContainerStop` also accepts container NAMES (not just IDs) — `trimID` only trims whitespace. However, `ContainerStop` on a **non-existent** container returns an error ("No such container: …") — Phase 3 must check existence first.

2. **`docker context rm` on the currently-active context FAILS without `--force`** (exit 1, "context is in use, set -f flag to force remove"). Remove must either switch context away from dcontext-<name> before rm, or use `docker context rm --force`. With `--force`, it succeeds and falls back to `default`. `docker context rm` on a dead-endpoint context succeeds (exit 0). `docker context rm` on nonexistent succeeds (exit 1, "does not exist") — already idempotently handled by `contextops.Remove`.

3. **The env-var guard is essential, not cosmetic**: `docker context use` writes `currentContext` to `~/.docker/config.json` and returns exit 0 even when `DOCKER_HOST` is set — but `docker context ls` shows a warning that DOCKER_HOST overrides the active context, and `docker context show` returns the DOCKER_HOST/DOCKER_CONTEXT resolution instead of config.json. Precedence is `DOCKER_HOST > DOCKER_CONTEXT > config.json currentContext`. Without the guard, activate "succeeds" but every subsequent `docker` command talks to the wrong daemon.

4. **`docker context use` writes the context NAME (not hash) to config.json**: `config.Load(config.Dir()).CurrentContext` returns `"test-fabio"` (verified via Go program). `docker context use default` removes the `currentContext` field entirely (→ `""`). The `default` context is "IN MEMORY" — no meta dir on disk.

5. **Root-owned dir removal requires a helper container**: `rm -rf` of a user-owned dir containing root-owned files succeeds, but fails ("Permission denied") when there are 0700 root-owned subdirectories (matching `/var/lib/docker` internals). The `docker run --rm -v <dir>:/mnt alpine rm -rf /mnt/…` helper pattern (already in `scripts/uat/lib.sh` `root_clean`) works in all cases.

**Primary recommendation:** implement Phase 3 as a new `internal/lifecycle/` package mirroring Phase 2's `internal/create/` structure (framework-free orchestration with narrow injectable interfaces), reusing the existing `contextops` re-exec seam (adding `Use` + `Guard`), `dockerops.Host` facade (adding `StopContainer`), and `registry` atomic-write pattern. No new external dependencies. All five locked decisions D-36–D-40 are directly supported by verified Docker behaviors.

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| Env-var guard (SEC-01/D-37) | Plugin process (`os.Getenv`) | stderr error message | Must block before any mutation; verified: DOCKER_HOST overrides context use at runtime |
| PreviousContext capture (LIFE-02) | `~/.docker/config.json` via `contextops.CurrentContext()` | `env.json.previousContext` | Read config.json currentContext BEFORE switching; store in env.json; verified: config.Load returns context NAME |
| `docker context use` (LIFE-02/D-36) | Docker CLI context store (re-exec) | config.json read-back verification | CLI is the only supported writer of the context store; verify via config.json currentContext after |
| Container start/wait-ready (LIFE-02) | dind dockerd (env daemon via TLS) | Phase 2 `Waiter`/`wait.go` | Reuses Phase 2's TLS ping loop; container start via moby SDK pinned host client (SEC-03) |
| Container stop (LIFE-02/D-40) | Host daemon via moby SDK `ContainerStop` | name-based lookup | Verified: stop-by-name works; SDK returns nil on already-stopped (no-op); must check existence first for non-existent containers |
| PreviousContext restore (LIFE-03/D-36) | `docker context use <previousContext>` | warning if manual switch detected | Restore the context recorded at activation, not "default"; warn if currentContext differs from expected |
| Container stop on deactivate (LIFE-03/D-40) | Host daemon via moby SDK `ContainerStop` | no-op on exited | Verified: stop on exited container = exit 0 / nil error |
| Safe remove: stop (LIFE-05/D-38/D-40) | Host daemon via moby SDK | container name lookup | Stop before context rm + dir removal; handle status=creating (no container) |
| Safe remove: context rm (LIFE-05) | Docker CLI context store (re-exec) | switch context away first or `--force` | Verified: rm on current context fails without --force; rm on dead endpoint or nonexistent succeeds |
| Safe remove: dir removal (LIFE-05/STATE-04) | Helper container (`docker run --rm -v <dir>:/mnt alpine rm -rf`) | owner-aware deletion | Verified: user rm -rf fails on 0700 root-owned subdirs; helper container succeeds |
| Remove --force broken-env recovery (D-39) | Plugin orchestrator | container name + context name + dir scan | Scan for `dcontext-<name>` container/context/dir; clean up whatever exists; don't require parseable env.json |
| env.json status transitions | `registry.WriteEnv` (atomic) | — | Reuse Phase 1's atomic write (temp+fsync+rename); statuses: creating→running→stopped→removed |

## Standard Stack

### Core

All Phase 3 dependencies are already in `go.mod` (set by Phase 1). **No new external packages.** Phase 3 is pure internal orchestration reusing the existing stack.

| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| github.com/moby/moby/client | v0.5.1 (already pinned) | `ContainerStop` on env containers | SDK accepts container names (`trimID` only trims whitespace); `ContainerStopOptions{Timeout: &t}` maps to `-t` flag; verified via SDK source + live probe |
| github.com/docker/cli (`cli-plugins/metadata`) | v29.7.2+incompatible (already pinned) | `ReexecEnvvar` for `docker context use`/`rm` re-exec | Reuses Phase 1 `contextops.reexec`; args-slice, no shell |
| github.com/gofrs/flock | v0.13.0 (already pinned) | Global + per-env lock for remove/activate | Reuses Phase 1 `registry.AcquireGlobalLock`; non-blocking lock for "busy" UX in Phase 4 |
| stdlib: os, os/exec, encoding/json, io, time | — | Env-var check, re-exec, state read/write | All stdlib; no new surface |

**New internal packages only** (no external deps):
- `internal/lifecycle/` — activate/deactivate/remove orchestration (mirrors Phase 2's `internal/create/`)
- `internal/contextops/use.go` — `Use()` function added to existing package
- `internal/contextops/guard.go` — `Guard()` function added to existing package

**Installation:** (no changes — reuses Phase 1)
```bash
# No new packages to install — Phase 3 is pure internal orchestration
# Build: CGO_ENABLED=0 go build -trimpath -o docker-dcontext ./cmd/dcontext
```

### Supporting

| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| (none new) | — | — | All Phase 3 needs are in the existing stack |

### Alternatives Considered

| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| SDK `ContainerStop` for container stop | Re-exec `docker stop -t 10 <name>` | SDK is typed, env-immune (pinned host client), returns nil on already-stopped; re-exec adds parsing + DOCKER_HOST influence for zero gain |
| `contextops.Use` (re-exec `docker context use`) | `docker/go-sdk/context` package | go-sdk/context is WIP (self-declared pre-v1.0.0); re-exec guarantees CLI-version parity; Phase 2 PATTERNS L283 already established the re-exec pattern |
| Helper container for root-owned dir removal | `sudo rm -rf` or chown | Helper container runs as root inside, matches Phase 2/6 pattern, works in UAT (isolated HOME); sudo requires interactive prompt + isn't available in all CI |

## Architecture Patterns

### System Architecture Diagram

```
dcontext activate <name>        dcontext deactivate <name>      dcontext remove <name>
    │                                │                             │
    ▼                                ▼                             ▼
┌───────────┐    ┌──────────────┐   ┌───────────┐   ┌──────────────┐  ┌───────────┐
│ Guard D-37│    │ Guard D-37   │   │ Guard D-37│   │ Guard D-37   │  │ Guard D-37│
│ DOCKER_*  │    │ DOCKER_*     │   │ DOCKER_*  │   │ DOCKER_*     │  │ DOCKER_*  │
└─────┬─────┘    └──────┬───────┘   └─────┬─────┘   └──────┬───────┘  └─────┬─────┘
      │                 │                 │               │                │
      ▼                 ▼                 ▼               ▼                ▼
┌────────────────────────┐  ┌──────────────────────┐  ┌──────────────────────┐
│ [A9] already running?  │  │ read previousContext │  │ [A11] running? BLOCK │
│  YES → no-op success   │  │ from env.json        │  │  (unless --force)    │
└──────────┬─────────────┘  └──────────┬───────────┘  └──────────┬───────────┘
           │                           │                           │
           ▼                           ▼                           ▼
┌──────────────────────┐  ┌──────────────────────┐  ┌──────────────────────┐
│ Start container if   │  │ docker context use     │  │ if running: stop      │
│ stopped (moby SDK    │  │ <previousContext>      │  │ (ContainerStop 10s)   │
│ ContainerStart)      │  │ (re-exec, D-36)      │  │ (no-op if exited,    │
│ WaitReady TLS ping   │  │ verify config.json   │  │  D-40)                │
└──────────┬───────────┘  └──────────┬───────────┘  └──────────┬───────────┘
           │                          │                          │
           ▼                          ▼                          ▼
┌──────────────────────┐  ┌──────────────────────┐  ┌──────────────────────┐
│ Record previousCtx   │  │ Stop container       │  │ if current: context  │
│ (config.json →       │  │ (ContainerStop 10s,  │  │ use --force or switch│
│  env.json, D-36)     │  │  no-op if exited)    │  │  away first)         │
│ docker context use   │  │ env.json: stopped    │  │ docker context rm    │
│ dcontext-<name>      │  │                      │  │ (idempotent,          │
│ verify currentCtx    │  │                      │  │  contextops.Remove)  │
└──────────────────────┘  └──────────────────────┘  └──────────┬───────────┘
                                                              │
                                                              ▼
                                                ┌────────────────────────┐
                                                │ Helper container: rm  │
                                                │ -rf <env>/data        │
                                                │ (root-owned, 0700 ok) │
                                                │ env.json: removed     │
                                                └────────────────────────┘

external actors:  host daemon (pinned socket SEC-03) │ docker CLI context store (re-exec) │ ~/.dcontext/ (plugin-owned) │ ~/.docker/config.json (currentContext)
```

### Recommended Project Structure

No changes to the existing Phase 1/2 structure. Add:

```
internal/
├── lifecycle/               # NEW package — phase 3 orchestration (framework-free)
│   ├── lifecycle.go         # RunOptions + shared interfaces (HostOps, CtxOps, StateOps)
│   ├── activate.go          # Activate(ctx, root, name, opts) → verify→use→record
│   ├── deactivate.go        # Deactivate(ctx, root, name, opts) → restore→stop
│   ├── remove.go            # Remove(ctx, root, name, force, opts) → stop→ctxrm→dir rm
│   ├── stop.go              # StopContainer helper (exists-check + no-op on stopped)
│   ├── prevctx.go           # PreviousContext record/restore logic
│   ├── guard.go             # EnvVarGuard() — D-37 (or in contextops/guard.go)
│   └── lifecycle_test.go    # unit tests w/ fakes
├── contextops/              # existing — ADD:
│   ├── use.go               # Use(ctx, name) — re-exec docker context use + config.json verify
│   └── guard.go             # Guard() — check DOCKER_HOST/CONTEXT/TLS_VERIFY/CERT_PATH
├── dockerops/               # existing — ADD to Host facade:
│   ├── stop.go              # StopContainer(ctx, name, timeoutSec) → ContainerStop
│   └── ... (existing)
└── registry/                # existing — no changes needed (Env PreviousContext exists, WriteEnv exists)
cmd/dcontext/                # existing — ADD:
├── activate.go              # dcontext activate <name>
├── deactivate.go            # dcontext deactivate <name>
└── remove.go                # dcontext remove <name> [--force]
```

### Pattern 1: Guard → Verify → Switch (D-36/D-37)

**What:** Every context switch is preceded by an env-var guard (D-37) and followed by a config.json read-back verification. The guard checks all four variables; the verification reads `config.Load(config.Dir()).CurrentContext` and confirms it matches the target.

**When to use:** `activate` and `deactivate` (every context use). `remove` also guards because it may switch context away.

**Verified live this session:**
- `docker context use default` under `DOCKER_HOST=unix:///var/run/docker.sock` → exit 0, writes config.json, BUT `docker context ls` warning: "DOCKER_HOST environment variable overrides the active context" ([VERIFIED: live probe, docker 29.7.2])
- `DOCKER_CONTEXT=test-fabio docker context show` → returns "test-fabio" (env var wins over config.json) ([VERIFIED: live probe])
- `config.Load(config.Dir()).CurrentContext` → returns context NAME (e.g. `"test-fabio"`), `""` when default is active ([VERIFIED: Go program via `config.Load`])

**Example:**
```go
// internal/contextops/guard.go
// Guard blocks mutating context-switch commands when DOCKER_HOST/DOCKER_CONTEXT/
// DOCKER_TLS_VERIFY/DOCKER_CERT_PATH are set (D-37). All four override
// docker context use at runtime (verified live: DOCKER_HOST > DOCKER_CONTEXT >
// config.json currentContext), so even a successful context use would be
// silently overridden — the guard makes the failure explicit.
func Guard() error {
	var set []string
	if v := os.Getenv("DOCKER_HOST"); v != "" {
		set = append(set, fmt.Sprintf("DOCKER_HOST=%q", v))
	}
	if v := os.Getenv("DOCKER_CONTEXT"); v != "" {
		set = append(set, fmt.Sprintf("DOCKER_CONTEXT=%q", v))
	}
	if v := os.Getenv("DOCKER_TLS_VERIFY"); v != "" {
		set = append(set, fmt.Sprintf("DOCKER_TLS_VERIFY=%q", v))
	}
	if v := os.Getenv("DOCKER_CERT_PATH"); v != "" {
		set = append(set, fmt.Sprintf("DOCKER_CERT_PATH=%q", v))
	}
	if len(set) > 0 {
		return fmt.Errorf("environment variables override docker context — activate/deactivate/remove would have no effect\nOffending: %s\nFix: unset %s",
			strings.Join(set, ", "),
			strings.Join(envVarNames(set), " "))
	}
	return nil
}
```

```go
// internal/contextops/use.go
// Use switches to the named context via re-exec, then verifies by reading
// config.json currentContext back (Pattern Guard→Verify, D-36).
func Use(ctx context.Context, name string) error {
	if _, err := reexec(ctx, "context", "use", name); err != nil {
		return fmt.Errorf("context use %s: %w", name, err)
	}
	// Verify: read back currentContext from config.json.
	cur, err := CurrentContext()
	if err != nil {
		return fmt.Errorf("context use %s: verify: %w", name, err)
	}
	if cur != name {
		return fmt.Errorf("context use %s: verification failed (currentContext=%q)", name, cur)
	}
	return nil
}
```

### Pattern 2: Stop with Existence Check + No-op on Exited (D-40)

**What:** Before `ContainerStop`, check if the container exists via `ContainerByName`. If it doesn't exist → skip (no error, D-38 handles status=creating). If it exists → `ContainerStop` which is a no-op if already exited (SDK returns nil on exited container).

**When to use:** `deactivate` and `remove`.

**Verified live this session (moby client v0.5.1 SDK):**
- `ContainerStop` on exited container → returns `(ContainerStopResult{}, nil)` — no-op ([VERIFIED: live Go SDK probe])
- `ContainerStop` on non-existent container → returns error "No such container: …" ([VERIFIED: live Go SDK probe])
- `ContainerStop` accepts container NAME (not just ID) — `trimID` only trims whitespace ([VERIFIED: moby/client@v0.5.1/utils.go:28-35])
- `ContainerStopOptions{Timeout: &t}` maps to docker CLI `-t` flag / API query param `t` ([VERIFIED: container_stop.go:10-40])
- `docker stop` CLI on exited container → exit 0 ([VERIFIED: live CLI probe])

**Example:**
```go
// internal/dockerops/stop.go
// StopContainer stops a container by name with the given timeout (D-40).
// It is a no-op if the container is already exited (verified: SDK returns
// nil on exited containers). Callers must check existence before stopping if
// a non-existent container should be treated as success (D-38).
func StopContainer(ctx context.Context, c *client.Client, name string, timeoutSec int) error {
	_, err := c.ContainerStop(ctx, name, client.ContainerStopOptions{Timeout: &timeoutSec})
	return err
}
```

### Pattern 3: Remove with Context-Aware Teardown (D-38/D-39/D-40)

**What:** Remove follows a strict order: stop (if running, with 10s timeout) → switch context away from dcontext-<name> (required because `docker context rm` fails on the current context without `--force`) → `docker context rm dcontext-<name>` (idempotent on missing) → helper-container delete of root-owned data dir → env.json status `removed`.

**When to use:** `remove` (all paths: normal, --force, broken/partial).

**Verified live this session:**
- `docker context rm <current>` without `--force` → exit 1, "context is in use, set -f flag to force remove" ([VERIFIED: live CLI probe])
- `docker context rm --force <current>` → exit 0, falls back to `default` ([VERIFIED: live CLI probe])
- `docker context rm <dead-endpoint>` → exit 0, succeeds ([VERIFIED: live CLI probe])
- `docker context rm <nonexistent>` → exit 1, "context does not exist" (already idempotently handled by `contextops.Remove`) ([VERIFIED: live CLI probe])
- User `rm -rf` fails on 0700 root-owned subdirs; helper container `docker run --rm -v <dir>:/mnt alpine rm -rf /mnt/...` succeeds ([VERIFIED: live probe])

**Example (remove flow for an active env):**
```go
func removeActive(ctx context.Context, opts RemoveOptions, envDir, ctxName, envID string) error {
	// 1. Stop container (D-40: no-op on exited, 10s timeout)
	if envID != "" {
		if err := opts.Host.StopContainer(ctx, envID, 10); err != nil {
			return fmt.Errorf("stop container: %w", err)
		}
	}
	// 2. Switch context AWAY from dcontext-<name> (required before rm)
	if current, _ := contextops.CurrentContext(); current == ctxName {
		if err := contextops.Use(ctx, "default"); err != nil {
			// Fall back to --force (D-39: best-effort)
		}
	}
	// 3. Remove context (idempotent — ignores "does not exist")
	if err := opts.Ctx.Remove(ctx, ctxName); err != nil {
		return fmt.Errorf("context rm: %w", err)
	}
	// 4. Remove root-owned data dir via helper container (Pitfall 7)
	if err := removeDataDir(envDir); err != nil {
		return fmt.Errorf("remove data dir: %w", err)
	}
	// 5. Update env.json status
	return registry.WriteEnv(filepath.Join(envDir, "env.json"), registry.Env{
		SchemaVersion: registry.EnvSchemaVersion,
		Name:          opts.Name,
		// ... other fields preserved
		Status: "removed",
	})
}
```

### Pattern 4: previousContext Capture/Restore (D-36)

**What:** At activate time, capture `config.Load(config.Dir()).CurrentContext` (the active context NAME before switching) and store it as `env.json.previousContext`. At deactivate time, restore it via `docker context use <previousContext>`. If `previousContext` is `""` or no longer exists, use `default` (A12).

**When to use:** `activate` (capture) and `deactivate` (restore).

**Verified live:**
- `config.Load(config.Dir()).CurrentContext` returns the context NAME or `""` for default ([VERIFIED: Go program])
- `docker context use default` when currentContext was a named context → removes the field (→ `""`) ([VERIFIED: live probe])
- `docker context use <dead-endpoint-context>` succeeds even if the endpoint is unreachable ([VERIFIED: live probe — `test-dead-ctx2` was used successfully])

**Example:**
```go
// internal/lifecycle/prevctx.go
// Record previousContext at activation time (D-36).
func recordPreviousContext() (string, error) {
	cur, err := contextops.CurrentContext()
	if err != nil {
		return "", fmt.Errorf("read current context: %w", err)
	}
	// "" means "default" is current — record "default" (A12).
	if cur == "" {
		cur = "default"
	}
	return cur, nil
}

// Restore previousContext at deactivation time (D-36, A10).
// If the previous context no longer exists, fall back to "default" + warn.
func restorePreviousContext(ctx context.Context, prev string) error {
	target := prev
	if target == "" || target == "default" {
		target = "default"
	}
	if err := contextops.Use(ctx, target); err != nil {
		// A10: if previous context doesn't exist, warn and fall back to default.
		fmt.Fprintf(os.Stderr, "warning: previous context %q not found — falling back to default\n", target)
		if err := contextops.Use(ctx, "default"); err != nil {
			return fmt.Errorf("restore default context: %w", err)
		}
	}
	return nil
}
```

### Pattern 5: Broken-Env Reconstruction (D-39)

**What:** `remove --force` on a partial/broken env scans for three resources by the `dcontext-<name>` namespace: a container with name `dcontext-<name>`, a docker context named `dcontext-<name>`, and the env dir at `~/.dcontext/environments/<name>/`. It cleans up whatever exists, without requiring a parseable env.json.

**When to use:** `remove --force` when env.json is corrupt, missing, or the env is in a partial state.

**Verified:** The `ContainerByName` function (existing in dockerops/container.go) already does exact-name container lookup with anchored regex. `contextops.ContextExists` already does context-name lookup. `registry.Scan` already handles missing/corrupt env.json → `Entry.Err`. All building blocks exist.

```
Break: `docker run --rm -v <dir>:/mnt alpine rm -rf /mnt/data`
    ↑ works on 0700 root-owned dirs
    ↑ already in scripts/uat/lib.sh as root_clean — reuse the pattern
```

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Env-var detection | `strings.Contains` on `os.Environ()` | `os.Getenv("DOCKER_HOST")` etc. (4 explicit calls) | Precise, clear error messages per variable; `Environ()` scan is fragile and harder to test |
| Container stop | `exec docker stop -t 10 <name>` | SDK `client.ContainerStop` with `ContainerStopOptions{Timeout: &10}` | SDK is env-immune (pinned host client SEC-03); accepts container names; returns nil on already-stopped (D-40); exec adds parsing + DOCKER_HOST influence |
| Context store writes | Editing `~/.docker/config.json` directly | re-exec `docker context use`/`rm` | Config.json schema evolves; concurrent writers lose updates (no locking); CLI is the supported writer |
| Context currentContext read | Hand-parsed JSON of config.json | `config.Load(config.Dir()).CurrentContext` (existing `contextops.CurrentContext()`) | DOCKER_CONFIG-aware typed loading; handles missing field as `""`; already in codebase |
| Root-owned dir removal | `os.RemoveAll` or `sudo rm` | Helper container `docker run --rm -v <dir>:/mnt alpine rm -rf /mnt/*` | User rm fails on 0700 root dirs (verified); sudo is non-automatable; helper matches Phase 2/6 pattern + lib.sh root_clean |
| Context existence check | Parsing `docker context ls` output or reading context store | `contextops.ContextExists` (re-exec `docker context ls --format json`) | Already implemented + verified; stream-decoded JSON with correct field names |
| Container existence check | `docker inspect` parsing | `dockerops.ContainerByName` (SDK ContainerList with name filter) | Already implemented + verified; returns `ContainerState{Exists, Running, ...}` |
| Status value mapping | Custom strings like "stopped" from container.State.Status | Map `State.Running` bool → `exists/running/stopped/missing` | ContainerState struct already exists; status vocab locked by D-02/D-11 |

## Common Pitfalls

### Pitfall 1: Env-var guard placed too late (after state mutation begins)
**What goes wrong:** Guard runs after `docker context use` → context is already switched, but the switch is silently overridden by DOCKER_HOST → user thinks env is active but commands hit the wrong daemon.
**Why it happens:** Guard check is an afterthought; or guard checks `DOCKER_HOST` only (not all 4 D-37 variables).
**How to avoid:** Guard is the FIRST step in activate/deactivate/remove, BEFORE reading env.json, BEFORE any context op. Check all 4 variables (D-37). The command layer calls `contextops.Guard()` before touching anything ([VERIFIED: live probe — DOCKER_HOST silently overrides context use]).
**Warning signs:** `docker context show` != `dcontext list` ACTIVE marker while env appears active; `docker context ls` shows "DOCKER_HOST overrides active context" warning.

### Pitfall 2: `docker context rm` fails silently on the current context
**What goes wrong:** `remove` calls `docker context rm dcontext-<name>` but that context is the active `currentContext` → exit 1 "context is in use" → remove aborts, leaving the env dir + context orphaned.
**Why it happens:** Docker CLI refuses to remove the current context without `--force`. The user activated the env (so its context is current), then tries to remove it.
**How to avoid:** Before `docker context rm`, ensure `currentContext` is NOT `dcontext-<name>`. Either (a) `docker context use default` first, or (b) use `docker context rm --force`. Approach (a) is preferred (cleaner, no force semantics) but must handle the case where the context itself is broken (D-39 falls back to `--force`). Verified: `docker context rm --force <current>` succeeds (exit 0) ([VERIFIED: live CLI probe]).
**Warning signs:** `remove` exits 1 with "context is in use" after a successful stop.

### Pitfall 3: `docker stop` on non-existent container errors (not no-op)
**What goes wrong:** `deactivate` calls `docker stop dcontext-<name>` but the container was already removed (crash, `docker rm`, etc.) → error "No such container" → deactivate fails.
**Why it happens:** D-40 says stop is a no-op on EXITED containers, but the SDK returns an error on NON-EXISTENT containers ([VERIFIED: live SDK probe — `ContainerStop` returns error "No such container" for missing containers, but nil for exited ones]).
**How to avoid:** Check `ContainerState.Exists` first via `ContainerByName` (already in dockerops). If `!Exists` → skip stop (no error). If `Exists` → call `ContainerStop` (which handles the already-exited case as no-op). This also distinguishes D-38 (status=creating, no container → skip rm step silently).
**Warning signs:** `deactivate` fails with "No such container" on an env that was externally cleaned up.

### Pitfall 4: Removing root-owned data dir as the user (Permission denied)
**What goes wrong:** `remove` calls `os.RemoveAll(envDir)` but dind created 0700 root-owned subdirs (e.g. `/var/lib/docker/<layer>`) → "Permission denied" → partial deletion, orphaned context, unrecoverable half-state.
**Why it happens:** Bind mounts share the container's UID namespace; dind runs as root. `rm -rf` fails when it can't traverse 0700 dirs it doesn't own. ([VERIFIED: live probe — user rm fails on 0700 root subdir, succeeds on user-owned parent with root-owned files]).
**How to avoid:** Use the helper container pattern already in `scripts/uat/lib.sh` `root_clean`: `docker run --rm -v "${envDir}:/mnt" alpine rm -rf /mnt/data`. Root in the container can delete root-owned files. Verify dir is gone after; on failure, leave status as `partial` + hint.
**Warning signs:** `remove` exits 1 with "Permission denied" midway; `list` shows orphan context after "successful" remove.

### Pitfall 5: previousContext captured too late (after context switch)
**What goes wrong:** `activate` calls `docker context use dcontext-<name>` BEFORE reading the current context → captures `dcontext-<name>` as previousContext → `deactivate` restores `dcontext-<name>` instead of the real previous context → context switch loop.
**Why it happens:** Order matters — currentContext must be read before the switch.
**How to avoid:** Capture `config.Load(config.Dir()).CurrentContext` BEFORE any `docker context use`. If `""` → record `"default"` (A12). This is the same read as Phase 1's ACTIVE check (`contextops.CurrentContext()`).
**Warning signs:** `deactivate` switches back to the same dcontext env instead of the previous context.

### Pitfall 6: Manual context switch detection not surfaced (D-36)
**What goes wrong:** User runs `docker context use other-env` manually after activation, then `dcontext deactivate` restores the old previousContext — silently discarding the user's choice.
**Why it happens:** D-36 says "warn but proceed" — if the warning is omitted, the user's action is silently overwritten.
**How to avoid:** Before restoring, check if the current context is still `dcontext-<name>` (the activation target). If it's something else → print a warning to stderr: "warning: current context was manually changed from 'dcontext-<name>' (was '<other>') — restoring the activation-time previous context". Restore proceeds regardless ([VERIFIED: behavior from D-36]).
**Warning signs:** No warning printed when deactivate overrides a manual context switch.

### Pitfall 7: `docker context use` verification not reading config.json back
**What goes wrong:** `activate` calls `docker context use` and assumes success → but `docker context use` wrote currentContext to config.json while DOCKER_HOST overrides at runtime → user's next `docker` command goes to the wrong daemon.
**Why it happens:** Not distinguishing between "context use succeeded (config.json written)" and "context is actually active for docker CLI commands (DOCKER_HOST overrides)".
**How to avoid:** After `docker context use`, read `config.Load(config.Dir()).CurrentContext` — but ALSO warn if `DOCKER_HOST`/`DOCKER_CONTEXT` is set (the guard should have blocked this already). The guard is the primary defense; the config.json read-back is defense-in-depth verifying the write succeeded ([VERIFIED: config.Load returns context NAME, live Go probe]).
**Warning signs:** `docker context show` returns something other than `dcontext-<name>` after activate.

### Pitfall 8: Remove on `status:creating` env skips context rm incorrectly
**What goes wrong:** `remove` on a partially-created env (env.json says `creating`, no context created yet) tries to `docker context rm dcontext-<name>` → errors → remove aborts.
**Why it happens:** D-38 says "stops the context rm step silently if no context" — but the idempotency of `contextops.Remove` (which returns nil on "does not exist") already handles this. The issue is if remove uses a different code path that doesn't tolerate the missing context.
**How to avoid:** Always use `contextops.Remove` (which is idempotent — returns nil on "does not exist") for context removal. Do NOT check `contextops.Exists` first — just call `Remove` and let it handle the missing case. This also handles D-39's broken-env path where the context was never created. ([VERIFIED: `docker context rm nonexistent` → exit 1 "does not exist", handled by contextops.Remove]).
**Warning signs:** `remove` on a `creating` env errors with "context does not exist" instead of succeeding.

## Code Examples

### 1. Env-var guard (D-37) — checked first in every mutating command
```go
// internal/contextops/guard.go — all four D-37 variables checked
func Guard() error {
	var set []string
	for _, kv := range [4][2]string{
		{"DOCKER_HOST", os.Getenv("DOCKER_HOST")},
		{"DOCKER_CONTEXT", os.Getenv("DOCKER_CONTEXT")},
		{"DOCKER_TLS_VERIFY", os.Getenv("DOCKER_TLS_VERIFY")},
		{"DOCKER_CERT_PATH", os.Getenv("DOCKER_CERT_PATH")},
	} {
		if kv[1] != "" {
			set = append(set, fmt.Sprintf("%s=%q", kv[0], kv[1]))
		}
	}
	if len(set) > 0 {
		var names []string
		for _, kv := range [4][2]string{
			{"DOCKER_HOST", ""}, {"DOCKER_CONTEXT", ""},
			{"DOCKER_TLS_VERIFY", ""}, {"DOCKER_CERT_PATH", ""},
		} {
			names = append(names, kv[0])
		}
		return fmt.Errorf("environment variables override docker context — "+
			"activate/deactivate/remove would have no effect.\n"+
			"Offending: %s\n"+
			"Fix: unset %s",
			strings.Join(set, ", "),
			strings.Join(names, " "))
	}
	return nil
}
```

### 2. Context Use with config.json verification (Pattern 1)
```go
// internal/contextops/use.go — re-exec + read-back verify
func Use(ctx context.Context, name string) error {
	if _, err := reexec(ctx, "context", "use", name); err != nil {
		return fmt.Errorf("context use %s: %w", name, err)
	}
	cur, err := CurrentContext()
	if err != nil {
		return fmt.Errorf("context use %s: verify: %w", name, err)
	}
	if cur != name {
		return fmt.Errorf("context use %s: verification failed (currentContext=%q)", name, cur)
	}
	return nil
}
```

### 3. Stop with existence check (Pitfall 3)
```go
// internal/lifecycle/stop.go — D-40 compliant
func stopEnv(ctx context.Context, host HostOps, containerName string) error {
	st, err := host.ContainerState(ctx, containerName)
	if err != nil {
		return err
	}
	if !st.Exists {
		return nil // D-38/D-40: no container → no-op (not an error)
	}
	// ContainerStop is no-op on already-exited (verified via SDK).
	return host.StopContainer(ctx, containerName, 10) // D-40: 10s timeout
}
```

### 4. Activate flow
```go
// internal/lifecycle/activate.go
func Activate(ctx context.Context, root, name string, opts RunOptions) error {
	if err := contextops.Guard(); err != nil {
		return err
	}
	envPath := filepath.Join(root, name, "env.json")
	env, err := registry.ReadEnv(envPath) // existing pattern
	if err != nil {
		return err
	}

	ctxName := "dcontext-" + name
	containerName := ctxName

	// A9: already running → no-op success
	st, err := opts.Host.ContainerState(ctx, containerName)
	if err != nil {
		return err
	}
	if st.Running {
		// Verify context is already set
		if cur, _ := contextops.CurrentContext(); cur == ctxName {
			fmt.Fprintf(opts.Stderr, "environment '%s' already active\n", name)
			return nil
		}
	}

	// D-36: capture previousContext BEFORE context use
	prev, err := contextops.CurrentContext()
	if err != nil {
		return err
	}
	if prev == "" {
		prev = "default" // A12
	}

	// Start container if stopped (reuse Phase 2 wait-ready)
	if !st.Running && st.Exists {
		if err := opts.Host.StartContainer(ctx, containerName); err != nil {
			return err
		}
		if err := opts.Waiter.WaitReady(ctx, env.Port, filepath.Join(root, name, "certs")); err != nil {
			return err
		}
	} else if !st.Exists {
		return fmt.Errorf("container '%s' not found — environment may be corrupt (run 'docker dcontext remove %s --force')", containerName, name)
	}

	// Switch context + verify (Pattern 1)
	if err := contextops.Use(ctx, ctxName); err != nil {
		return err
	}

	// Save previousContext + update status
	env.PreviousContext = prev
	env.Status = "running"
	if err := registry.WriteEnv(envPath, env); err != nil {
		return err
	}

	fmt.Fprintf(opts.Stderr, "environment '%s' activated (context: %s)\n", name, ctxName)
	return nil
}
```

### 5. Deactivate flow
```go
// internal/lifecycle/deactivate.go
func Deactivate(ctx context.Context, root, name string, opts RunOptions) error {
	if err := contextops.Guard(); err != nil {
		return err
	}
	envPath := filepath.Join(root, name, "env.json")
	env, err := registry.ReadEnv(envPath)
	if err != nil {
		return err
	}

	ctxName := "dcontext-" + name
	containerName := ctxName

	// D-36: check for manual switch (warn but proceed)
	if cur, _ := contextops.CurrentContext(); cur != ctxName {
		fmt.Fprintf(opts.Stderr, "warning: current context was manually changed from '%s' (now '%s') — restoring activation-time previous context\n", ctxName, cur)
	}

	// Restore previousContext (A10: even if it no longer exists)
	prev := env.PreviousContext
	if prev == "" || prev == "default" {
		prev = "default"
	}
	if err := contextops.Use(ctx, prev); err != nil {
		// A10: previous context doesn't exist → warn, fall back to default
		fmt.Fprintf(opts.Stderr, "warning: previous context '%s' not found — falling back to default\n", prev)
		if err := contextops.Use(ctx, "default"); err != nil {
			return fmt.Errorf("restore default context: %w", err)
		}
	}

	// D-40: stop container (no-op on exited)
	if err := stopEnv(ctx, opts.Host, containerName); err != nil {
		return fmt.Errorf("stop container: %w", err)
	}

	// Update status
	env.Status = "stopped"
	if err := registry.WriteEnv(envPath, env); err != nil {
		return err
	}

	fmt.Fprintf(opts.Stderr, "environment '%s' deactivated (context restored to %s)\n", name, prev)
	return nil
}
```

### 6. Remove flow with --force broken-env recovery (D-38/D-39)
```go
// internal/lifecycle/remove.go
func Remove(ctx context.Context, root, name string, force bool, opts RunOptions) error {
	if err := contextops.Guard(); err != nil {
		return err
	}
	ctxName := "dcontext-" + name
	envDir := filepath.Join(root, name)
	envPath := filepath.Join(envDir, "env.json")

	// A11: blocked if running (unless --force)
	st, _ := opts.Host.ContainerState(ctx, ctxName)
	if st.Running && !force {
		return fmt.Errorf("environment '%s' is active — deactivate it first, or use --force", name)
	}

	// D-40: stop if running (no-op on exited, skip if doesn't exist)
	if st.Exists {
		if err := opts.Host.StopContainer(ctx, ctxName, 10); err != nil {
			if !force {
				return fmt.Errorf("stop container: %w", err)
			}
		}
	}

	// Switch context away (Pitfall 2): if dcontext-<name> is current, switch to default
	if cur, _ := contextops.CurrentContext(); cur == ctxName {
		contextops.Use(ctx, "default")
	}

	// D-39: remove context (idempotent — contextops.Remove handles "does not exist")
	opts.Ctx.Remove(ctx, ctxName)

	// STATE-04: remove root-owned data dir via helper container
	removeDataDirViaHelper(envDir)

	// Update env.json status (D-38: even if creating/partial)
	if env, err := registry.ReadEnv(envPath); err == nil {
		env.Status = "removed"
		registry.WriteEnv(envPath, env)
	}
}
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| Shelling out to `docker stop` | SDK `ContainerStop` with `ContainerStopOptions{Timeout}` | This phase | Env-immune (pinned host client SEC-03); accepts container names; nil on exited (D-40) |
| Reading currentContext via re-exec `docker context show` | `config.Load(config.Dir()).CurrentContext` via sdk | This phase | Typed, DOCKER_CONFIG-aware, no subprocess; `""` means default is current |
| `docker context rm` without checking current | Switch context away first, or `--force` | This phase | Verified: rm on current context fails without --force (exit 1) |
| Editing config.json directly for previousContext restore | `docker context use <prev> --force` | This phase | CLI is the supported writer; avoids config.json races |

**Deprecated/outdated:**
- `docker context rm` without `--force` when the context is the active one — fails; Phase 3 switches away first or uses `--force` for recovery
- Treating "No such container" from `docker stop` as a no-op — verified: only EXITED containers are no-op; NON-EXISTENT containers error. Must check existence first.
- Assuming `rm -rf` works on dind data dirs — verified: fails on 0700 root-owned subdirs; helper container required

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|-------|---------|---------------|
| A8 | Read-only commands (list, info) are NOT env-var-guarded | Standard Stack / Guard | Low — matches user expectation that listing works under DOCKER_HOST; if wrong, only adds an error, no state corruption |
| A9 | `activate` on already-running env = no-op success | Code Example 4 | Low — if the env is already running and context already set, no action needed; if only container is running but context differs, re-switch context |
| A10 | `deactivate` restores previousContext even if it no longer exists | Code Example 5 | Low — falls back to `default` with warning; worst case user gets default context + warning |
| A11 | `remove` on running env = BLOCKED unless `--force` | Code Example 6 | Low — safe failure; user must explicitly choose destruction |
| A12 | previousContext for envs never activated defaults to "default" | Pattern 4 | Low — `default` is always a valid context; safe fallback |
| A13 | `docker context use` writes currentContext atomically to config.json | Pattern 1 | Low — if config.json gets corrupted, `dcontext list` degrades gracefully (D-13/STATE-04); user can `docker context use default` to recover |
| A14 | The helper container pattern (`docker run --rm -v <dir>:/mnt alpine rm -rf /mnt/*`) works for env dir removal | Don't Hand-Roll | Medium — depends on host having the `alpine` image or being able to pull it; the UAT lib.sh `root_clean` already uses this pattern, so it's consistent. Fallback: document `sudo rm -rf` |
| A15 | `ContainerStop` by container name (not ID) works reliably for all Docker versions 27+ | Pattern 2 | Low — verified on 29.7.2; `trimID` only trims whitespace, doesn't validate hex; Docker API has always accepted names for container ops |

## Open Questions

1. **Remove flow: switch context away vs `--force` for context rm**
   - What we know: `docker context rm <current>` fails without `--force` (exit 1, verified). `docker context rm --force <current>` succeeds (verified).
   - What's unclear: Should remove always switch to `default` first (cleaner, preserves user's other contexts), or always use `--force` (simpler, but force-removes the current context)?
   - Recommendation: Try switching to `default` first (if dcontext-<name> is current); fall back to `--force` only if the switch fails (D-39 recovery path). This is the least-surprising path for normal remove, while `--force` covers the broken-state case.

2. **Activate on already-running env where context is NOT set (A9 edge case)**
   - What we know: A9 says activate on running = no-op success (container up, context already set).
   - What's unclear: If container is running but context was manually switched away, should activate re-set the context?
   - Recommendation: Yes — if container is running but `currentContext != dcontext-<name>`, re-run `docker context use dcontext-<name>` (and capture/restore previousContext). The "no-op success" in A9 assumes the normal case where both are already correct.

3. **Remove when env.json is fully missing but container + context + dir exist (D-39)**
   - What we know: D-39 says remove --force reconstructs from `dcontext-<name>` namespace without requiring a parseable env.json.
   - What's unclear: Should `remove` (without --force) also work without env.json? Or should it require --force?
   - Recommendation: `remove` without `--force` reads env.json for status/previousContext → if env.json is missing/unreadable, fall back to --force behavior (scan for resources by name). This makes D-39's reconstruction the natural fallback for all remove paths.

4. **Env-var guard message: list offending vars in fixed order?**
   - What we know: D-37 requires listing offending variables + `unset` instruction.
   - What's unclear: Should the `unset` list always include all 4 vars, or only the ones that are set?
   - Recommendation: List only the offending (set) variables in the "Offending:" line, and always show all 4 in the "Fix: unset" line (so the user can copy-paste). This is what the guard example does.

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|------------|------------|-----------|---------|----------|
| Docker daemon | All lifecycle ops (pinned `unix:///var/run/docker.sock`, SEC-03) | ✓ | 29.7.2, API 1.55 | — |
| Docker CLI | Context ops re-exec (use/rm) | ✓ | 29.7.2 | — |
| Go toolchain | build/unit tests | ✓ | 1.26.1 (≥1.25.9 floor) | — |
| `alpine` image | Helper container for root-owned dir removal | ✓ (cached) | latest | First run may pull ~3MB |
| jq | UAT harness (`need_jq`) | ✓ | — | — |
| Docker CLI plugin metadata subcommand | Plugin discovery | ✓ | — | — |
| `~/.docker/config.json` | currentContext read (`contextops.CurrentContext()`) | ✓ exists, `currentContext` field absent → default current | — | — |
| `~/.dcontext/` | Registry root | ✓ exists (empty `environments/`) | — | Plugin creates on demand |

**Missing dependencies with no fallback:** none.
**Missing dependencies with fallback:** none — all Phase 3 external deps were verified present in Phase 1/2.

## Security Domain

> `security_enforcement: true` in `.planning/config.json` (absent-as-enabled). ASVS L1.

### Applicable ASVS Categories

| ASVS Category | Applies | Standard Control |
|---------------|---------|-----------------|
| V2 Authentication | yes | mTLS to env daemon (established Phase 2 — D-22/TLS certs); Phase 3 does not change TLS settings |
| V3 Session Management | no | Stateless per-invocation |
| V4 Access Control | yes | Env-var guard (D-37) prevents context-switch hijacking; loopback-only binding (D-20, established Phase 2) |
| V5 Input Validation | yes | Env names validated via `create.ValidateName` (Phase 2, D-32); container/context names derived via `dcontext-<name>` prefix; re-exec args as slice (no shell) |
| V6 Cryptography | no | No new crypto in Phase 3 (D-22 Phase 2 concern) |
| V8 Client-side | yes | Atomic env.json writes (temp+fsync+rename, Phase 1 `registry.WriteEnv`); D-13 never destroys corrupt state; previousContext read from config.json via typed loader (not hand-parsed) |

### Known Threat Patterns for {stack}

| Pattern | STRIDE | Standard Mitigation |
|---------|--------|---------------------|
| Env-var context switch hijacking | Spoofing | D-37 guard: check all 4 DOCKER_* vars before any context op ([VERIFIED: live — DOCKER_HOST silently overrides context use]) |
| Removing active context leaves `currentContext` dangling | Tampering | Switch context away from dcontext-<name> before rm, or use `--force` (verified: rm current without force → exit 1) |
| Root-owned data dir partial deletion | Tampering (data) | Helper container `docker run --rm -v <dir>:/mnt alpine rm -rf /mnt/*` ([VERIFIED: live — user rm fails on 0700 root dirs, helper succeeds]) |
| `docker stop` on non-existent container errors | Repudiation (functional) | Check `ContainerState.Exists` before stopping; treat non-existent as no-op (D-38/D-40) ([VERIFIED: SDK returns error on non-existent, nil on exited]) |
| previousContext corruption / wrong restore | Spoofing | Capture previousContext BEFORE context use (Pitfall 5); restore recorded value, not "default" (D-36); warn on manual switch (D-36) |
| Shell injection via env names in exec | Tampering / RCE | `exec.Command` with args slice, never `sh -c` (contextops/reexec.go:25-27, verified from source) |

## Sources

### Primary (HIGH confidence — verified live and/or source-read this session)
- **Live probes on Docker 29.7.2 (this session):**
  - `docker context use test-fabio` → config.json `currentContext` set to `"test-fabio"` (context NAME, not hash); `docker context use default` → field removed ([VERIFIED: live CLI + Go `config.Load` program])
  - `DOCKER_HOST=unix:///var/run/docker.sock docker context use default` → exit 0, BUT `docker context ls` shows warning "DOCKER_HOST overrides active context" ([VERIFIED: live probe])
  - `DOCKER_CONTEXT=test-fabio docker context show` → returns "test-fabio" (env var > config.json) ([VERIFIED: live probe])
  - `docker context rm <current>` → exit 1 "context is in use, set -f flag to force remove"; `docker context rm --force <current>` → exit 0, falls back to default ([VERIFIED: live CLI probe])
  - `docker context rm <dead-endpoint>` → exit 0 ([VERIFIED: live CLI probe])
  - `docker context rm <nonexistent>` → exit 1 "context does not exist" ([VERIFIED: live CLI probe — already handled by `contextops.Remove`])
  - `docker stop <exited>` → exit 0 (no-op); `docker stop <nonexistent>` → exit 1 ([VERIFIED: live CLI probe])
  - `docker context ls --format json` → rows with Go-struct keys: `Current`, `Name`, `DockerEndpoint`, `Description`, `Error` ([VERIFIED: live CLI probe, Phase 1 research])
- **Live Go SDK probes (moby client v0.5.1, this session):**
  - `c.ContainerStop(ctx, "container-name", options{Timeout: &10})` → `(ContainerStopResult{}, nil)` on already-exited container ([VERIFIED: live Go program `/tmp/test_stop.go`])
  - `c.ContainerStop(ctx, "nonexistent-name", options{Timeout: &10})` → error "No such container: ..." ([VERIFIED: live Go program])
  - `c.ContainerStop` accepts container NAMES (not just IDs) — `trimID` only trims whitespace ([VERIFIED: moby/client@v0.5.1/utils.go:28-35])
  - `c.ContainerInspect(ctx, id, options{})` → `ci.Container.State.Status` ("exited"), `ci.Container.State.Running` (false) ([VERIFIED: live Go program])
  - `config.Load(config.Dir()).CurrentContext` → returns context NAME ("test-fabio") or "" for default ([VERIFIED: live Go program `/tmp/check_ctx.go`])
- **Module cache source reads (this session):**
  - `github.com/moby/moby/client@v0.5.1/container_stop.go:10-40` — `ContainerStopOptions{Timeout *int, Signal string}`, `ContainerStopResult{}`; `Timeout` → API query param `t` ([VERIFIED: source read])
  - `github.com/moby/moby/client@v0.5.1/container_inspect.go:13-42` — `ContainerInspectOptions{Size bool}`, `ContainerInspectResult{Container, Raw}` ([VERIFIED: source read])
  - `github.com/moby/moby/client@v0.5.1/utils.go:28-35` — `trimID` only trims whitespace, accepts names ([VERIFIED: source read])
  - `github.com/moby/moby/api@v1.55.0/types/container/container.go:73-84` — `State{Status ContainerState, Running bool, ...}`, status values: "created","running","paused","restarting","removing","exited","dead" ([VERIFIED: source read])
  - `github.com/docker/cli/cli/config/config.go:24,77` — `config.Load(dir)`, `config.Dir()` honors `DOCKER_CONFIG` ([VERIFIED: source read, Phase 1 research])
  - `github.com/docker/cli/cli/config/configfile/file.go:52,73` — `ConfigFile.CurrentContext string` `json:"currentContext,omitempty"` ([VERIFIED: source read, Phase 1 research])
- **Repo source reads (this session):**
  - `internal/contextops/reexec.go:28-33` — `reexec` with `metadata.ReexecEnvvar`, args-slice, no shell
  - `internal/contextops/context.go` — `ContextExists` (stream-decode `docker context ls --format json`), `CurrentContext` (`config.Load`)
  - `internal/contextops/remove.go` — idempotent "does not exist" handling
  - `internal/registry/env.go` — `Env` struct with `PreviousContext` field (D-02)
  - `internal/registry/write.go` — atomic env.json write (temp+fsync+rename)
  - `internal/dockerops/container.go` — `ContainerByName` with anchored regex name filter (handles bootstrap suffix)
  - `internal/dockerops/dockerops.go` — `Host` facade with `ContainerState`, `ContainerExists`, `RemoveContainer`, etc.
  - `internal/create/create.go:22-53` — `RunOptions` + `HostOps`/`CtxOps`/`Waiter`/`Verifier` interface pattern
  - `internal/create/create.go:111-139` — write-ahead order + ownership-aware rollback pattern
  - `scripts/uat/lib.sh:root_clean` — helper container pattern for root-owned dir removal
  - `scripts/uat/run.sh` — pre-flight/post-cleanup filters (`dcontext-*`)
  - `go.mod:3` — `go 1.25.9`, all Phase 3 deps already present

### Secondary (MEDIUM confidence)
- `.planning/research/{ARCHITECTURE,PITFALLS,STACK}.md` — Phase 1/2 milestone research (cross-verified against live probes + source reads above)
- `.planning/phases/01-RESEARCH.md`, `02-RESEARCH.md`, `02-PATTERNS.md` — prior phase research (cross-verified)

### Tertiary (LOW confidence)
- None — all architectural claims verified live or source-read this session.

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH — no new dependencies; all APIs source-read and live-probed
- Architecture: HIGH — activate/deactivate/remove flows verified against live Docker 29.7.2 behaviors; all five locked decisions D-36–D-40 backed by empirical verification
- Pitfalls: HIGH — the top risks (env-var override, context rm on current, stop on non-existent, root-owned dir removal) are observed failures, not hypotheticals

**Research date:** 2026-08-13
**Valid until:** 2026-09-12 (30 days; Docker 29.7.2 behaviors are stable; re-verify on Docker 30+)
