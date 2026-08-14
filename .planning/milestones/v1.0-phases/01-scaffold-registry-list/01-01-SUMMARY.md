---
phase: 01-scaffold-registry-list
plan: 1
subsystem: plugin-contract, registry, list
tags: [tracer, plugin, registry, atomic-write, cobra]
dependency_graph:
  requires: []
  provides: [plugin.Run entrypoint + metadata contract (VER-02), registry package (STATE-01 read path + D-05 infra), list zero-env render (LIFE-04 partial)]
  affects: [01-02 (live reconcile), Phase 2 (create/port/digest), Phase 4 (lock enforcement STATE-02)]
tech-stack:
  added: [Go 1.25.9, docker/cli v29.7.2+incompatible, moby/moby/client v0.5.1, cobra v1.10.2, gofrs/flock v0.13.0, docker/go-units v0.5.0]
  patterns: [plugin.Run entrypoint, atomic write temp+fsync+rename+dir-fsync, flock helper, stdout-purity discipline]
key-files:
  created: [go.mod, go.sum, Makefile, .gitignore, cmd/dcontext/main.go, cmd/dcontext/root.go, cmd/dcontext/list.go, internal/registry/env.go, internal/registry/scan.go, internal/registry/write.go, internal/registry/lock.go, internal/registry/registry_test.go, internal/list/types.go, internal/list/render.go]
  modified: []
decisions:
  - go.mod keeps all 5 pinned requires as direct requires even when a dep has no importer yet in this plan (plan spec mandates the pinned set; moby/client and go-units become direct importers in later plans)
  - standalone plugin invocation requires `./docker-dcontext dcontext list` — framework wraps the plugin root under the `dcontext` subcommand (verified from docker/cli source, newPluginCommand); the contract path `docker dcontext list` is the verified invocation
  - status mapping in list.go is the minimal local version (env.Status / "stopped" / "partial") — replaced by live-reconcile Compose in plan 01-02 per plan
coverage:
  - id: D1
    description: Plugin installabile e discoverable con metadata contract (SchemaVersion 0.1.0, Vendor dcontext, docker help)
    requirement: VER-02
    verification:
      - kind: e2e
        ref: "scripts/uat/t-01-install-discovery.sh"
        status: pass
    human_judgment: false
  - id: D2
    description: Registry env.json — schema 6 campi, scrittura atomica temp+fsync+rename, mode 0600, flock
    requirement: STATE-01
    verification:
      - kind: unit
        ref: "go test ./internal/registry/ -count=1"
        status: pass
    human_judgment: false
  - id: D3
    description: Scan corruption-tolerant — env.json corrotto produce stato partial, nessun crash, nessuna riscrittura
    requirement: STATE-01
    verification:
      - kind: e2e
        ref: "scripts/uat/t-08-corrupt-env.sh"
        status: pass
    human_judgment: false
  - id: D4
    description: List zero-env — header 7 colonne, exit 0, nessun contatto demone
    requirement: LIFE-04
    verification:
      - kind: e2e
        ref: "scripts/uat/t-02-zero-env-list.sh"
        status: pass
    human_judgment: false
metrics:
  duration: ~4min
  completed_date: 2026-08-13
status: complete
estimate:
  tokens: 55000
actuals:
  tokens: 9727    # chars/4 over the 14 created files (38906 chars)
  tasks: 3
  commits: 4
---

# Phase 1 Plan 1: Scaffold, Registry & List — Summary

**One-liner:** Installable docker-dcontext plugin (plugin.Run + contract-exact metadata "0.1.0") with a corruption-tolerant, atomically-written env.json registry (`~/.dcontext/environments/<name>/env.json`) and a zero-environment `list` render path (table/json/-q) — 5 registry unit tests green.

## What Was Built

- **Plugin contract (VER-02):** `plugin.Run` entrypoint with `metadata.Metadata{SchemaVersion:"0.1.0", Vendor:"dcontext"}`; hidden metadata subcommand framework-owned (not hand-rolled). `docker help` lists dcontext, `docker info` reports no invalid plugins, metadata emits pure 5-space-indented JSON.
- **Registry (STATE-01 read path + D-05 infra):** `Env` struct with exactly the 6 D-02 fields (snake_case tags, no port/digest), `EnvSchemaVersion="1"` (D-06), documented schema in package doc; `Scan` tolerates missing root (zero envs, nil error), skips non-dirs, maps per-dir read/decode failures to `Entry.Err` (D-13 partial, never fatal); `WriteEnv` atomic write Pattern 3 verbatim (same-dir temp 0600 + fsync + rename + dir fsync); `AcquireGlobalLock` flock helper on `~/.dcontext/.lock` (no Phase 1 callers — enforcement Phase 4).
- **List (LIFE-04 zero-env):** `NewListCommand` with `--format table|json` (validated) + `-q` (wins over format, A7); registry root = `~/.dcontext/environments` (D-01, not DOCKER_CONFIG-derived); render via `internal/list` (RenderTable exact 7-column header `NAME STATUS ACTIVE VERSION IMAGE SIZE CREATED`, RenderJSON stable D-09 field names with `[]` for zero rows, RenderQuiet names-only); stdout reserved for render, diagnostics → stderr (Pitfall 3).
- **Makefile (D-15/D-16):** build (`CGO_ENABLED=0 go build -trimpath`), install (`install -m 755` → `~/.docker/cli-plugins/`), test.

## Verification Evidence (all green)

| Check | Result |
|-------|--------|
| `make build` → ./docker-dcontext | ✓ |
| `./docker-dcontext docker-cli-plugin-metadata` → pure JSON, `"SchemaVersion": "0.1.0"`, Vendor dcontext | ✓ |
| `make install` → mode 0755; `docker help` lists dcontext | ✓ |
| `docker info` → no invalid plugins | ✓ |
| `docker dcontext list` → header only, exit 0 (zero envs) | ✓ |
| `--format json` → `[]`; `-q` → nothing; stdout parses as JSON (purity) | ✓ |
| `go build ./... && go vet ./...` | ✓ |
| `go test ./internal/registry/ -count=1 -v` — all 5 tests PASS | ✓ |
| `go test ./... -count=1` | ✓ |
| go.mod: go 1.25.9 + exactly the 5 pinned requires | ✓ |

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 - Blocking] `go mod tidy` dropped 3 of the 5 pinned requires** (`gofrs/flock`, `moby/moby/client`, `docker/go-units`) because no code imports them yet at tidy time. Plan mandates the full pinned set in go.mod (must_haves artifact). Re-added all 5 as direct requires; `go get github.com/gofrs/flock@v0.13.0` restored the go.sum entry after lock.go imported it. moby/client and go-units gain direct importers in plans 01-02/01-03 — go.mod spec remains exactly as planned. No functionality affected.

**2. [Rule 2 - Missing functionality] No .gitignore in repo.** Build artifact `./docker-dcontext` (25 MB) would be left untracked at repo root. Added `.gitignore` with `/docker-dcontext`. Committed with task 1.

**3. [Plan-script deviation] `./docker-dcontext list` does not reach the list command.** docker/cli's `newPluginCommand` (plugin.go:150-192, read from module source) wraps the plugin root as subcommand `dcontext` of a top-level `docker [OPTIONS] dcontext [ARG...]` wrapper in standalone mode. Direct standalone invocation is `./docker-dcontext dcontext list`. The plan's overall `<verification>` section specifies `docker dcontext list` — that path works (verified, exit 0, header-only). The per-task verify line (`./docker-dcontext list`) is inconsistent with the framework; the contract path is the one asserted. No code change made — framework behavior is authoritative.

**4. [Tracer gate] Tracer verified end-to-end before expansion.** All tracer `<verify>` items passed (build → install → discovery → metadata purity → zero-env list). Executed as planned in a single wave per plan `autonomous: true` + orchestrator `human_verify_mode: end-of-phase`; no foundation issue to halt on. Standalone-invocation nuance in deviation 3.

## Auth Gates

None.

## Known Stubs

None — every file is a real implementation with data flow wired. The local status mapping in list.go (env.Status / "stopped" / "partial") is a deliberate plan-specified placeholder for the live-reconcile Compose in plan 01-02, not a stub.

## Threat Flags

None — all introduced surface is covered by the plan's threat register: T-01-01 (atomic write + no-auto-rewrite + 0600), T-01-02 (stdout purity, diagnostics to stderr), T-01-03 (filepath.Join only), T-01-04 (install -m 755, overwrite-on-update). No new network/auth/schema surface beyond env.json D-02 schema as planned.

## TDD Gate Compliance

Gate sequence verified in git log: `test(01-01)` (a300396, RED — build failed on undefined WriteEnv) precedes `feat(01-01)` (c1bafce, GREEN — all 5 tests pass). No refactor commit needed (clean implementation).

## Commits

- `eee68f3` feat(01-01): scaffold module, plugin entrypoint, list command
- `1d6339e` feat(01-01): registry read path and list render core
- `a300396` test(01-01): registry unit tests for scan and atomic write (D-19)
- `c1bafce` feat(01-01): atomic env.json write and flock helper (D-05)

## Self-Check: PASSED

All 13 created files present; all 4 commits found in git log.
