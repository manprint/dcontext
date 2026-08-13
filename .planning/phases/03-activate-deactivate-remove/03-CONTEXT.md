---
phase: 03
name: activate-deactivate-remove
status: discussed
mode: standard
depends_on: [02-create-version-pairing]
requirements: [LIFE-02, LIFE-03, LIFE-05, SEC-01, STATE-04]
discovered_by: gsd:progress --next → /gsd-discuss-phase 03
updated: 2026-08-13T14:45:00Z
---

# Phase 3: Activate, Deactivate & Remove — Discussion Context

**Goal:** The user reliably switches between an environment and the host daemon (env-var guard, restore of the previously-active context), and removes environments safely — including those in partial/broken states. Core user-facing value: the context switch that "actually works". Pattern: Guard → Verify → Activate.

**Requirements:** LIFE-02, LIFE-03, LIFE-05, SEC-01, STATE-04

## Locked Decisions (D-36..D-40)

| ID  | Decision | Source |
|-----|----------|--------|
| D-36 | `deactivate` ALWAYS restores `previousContext` registered at activation. If the current docker context differs from the activation target (manual `docker context use` detected), a warning is printed to stderr but restore proceeds regardless — deterministic per SC5. | Gray area 1 → A (+warning) |
| D-37 | Context-switch env-var guard covers **all four** variables: `DOCKER_HOST`, `DOCKER_CONTEXT`, `DOCKER_TLS_VERIFY`, `DOCKER_CERT_PATH`. `activate`, `deactivate`, and `remove` ALL block with a clear error listing the offending variable(s) + `unset` instruction. No state mutation. | Gray area 2 → A |
| D-38 | `remove` handles `status: creating` environments (no env container yet): stops the context rm step silently if no context, removes the data dir via helper, records env.json status `removed`. Never fails just because the container was never created. | Gray area 3 → A |
| D-39 | `remove --force` on a broken/partial env reconstructs targets from the `dcontext-<name>` namespace: scans for a container with that exact name, the matching docker context, and the env dir — cleans up whatever exists. Does NOT require a parseable env.json. | Gray area 4 → A |
| D-40 | `deactivate` uses `docker stop dcontext-<nome>` with default 10s timeout (SIGTERM → SIGKILL). If the container is already stopped/exited (crash, killed externally), stop is a no-op (not an error). Context rm only after stop succeeds or no-container. | Gray area 5 → A |

## Open Concerns (carry to research)

- **SEC-01 (env-var guard):** `dcontext list` / `dcontext info` (read-only) are NOT blocked by the env-var guard — only mutating commands. Confirm this is the desired UX (read-only works under DOCKER_HOST set? or also blocked?). **Assumption A8: read-only commands are not env-var-guarded.**
- **STATE-04 (safe remove):** The helper container for root-owned file removal — reuse Phase 6's dind helper pattern or a separate `alpine` privileged helper? Defer to research.
- **Context persistence:** `docker context use` writes `~/.docker/config.json` (`currentContext` field). `previousContext` stored in env.json. Recovery: if `config.json` is corrupt, `dcontext list` should still work (degrade gracefully).
- **Activate idempotency (SC1):** `activate` on an already-running env — restart the container? error? Assumption A9: activate on running env = no-op success (container already up, context already set).

## Decisions from Phase 1/2 (carry-forward)

- D-13: env dir is never auto-deleted; user must explicitly remove → `dcontext remove` is the only path.
- D-20/D-22: port + TLS certs already established by Phase 2 create → activate reuses them (no re-bootstrap).
- D-31: name validation reused by remove (reject invalid names before any mutation).
- A2 (existing env → hard error): applies to activate too — activating an env whose `status != running` or whose container is gone → clear error, not a silent create.
- D-02: status field values extend to Phase 3 vocabulary: `running`, `stopped`, `creating`, `partial`, `missing`, `removed`.

## Reused Artifacts (from Phase 2)

- `internal/create/{name,tag}.go` validators
- `internal/registry/env.go` (Env with Port, Digest, PreviousContext)
- `internal/dockerops/` Host facade (pinned socket SEC-03), EnvClient/TLS patterns
- `internal/contextops/{create,remove,reexec}.go` (re-exec seam)
- `scripts/uat/lib.sh` harness (need_daemon, need_jq, make_env, assert helpers, root_clean)
- `internal/registry/lock.go` AcquireGlobalLock (reuse for remove serialization)
- Phase 2 e2e scenarios t-01..t-14 (regression baseline for Phase 3)

## Gray Areas Resolved

1. **Context-switch restore target** → D-36 (restore previousContext, ignore manual switch, warn)
2. **Env-var guard scope** → D-37 (all 4 variables, all mutating commands)
3. **remove on partial env** → D-38 (remove handles status=creating)
4. **Broken-env recovery** → D-39 (remove --force reconstructs from dcontext-<name>)
5. **Stop grace** → D-40 (docker stop 10s default, no-op on already-stopped)

## Assumptions

- A8: read-only commands (list, info, ls) are NOT env-var-guarded
- A9: activate on already-running env = no-op success (not an error)
- A10: `deactivate` restores previousContext even if that context no longer exists (warns, sets currentContext=null or removes the field)
- A11: `remove` on a `running` env = BLOCKED (SC4), requires `deactivate` first or `--force`
- A12: previousContext for Phase 1 envs (created but never activated) = "default" (set at first activate)
