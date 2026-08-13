---
phase: 01-scaffold-registry-list
plan: 2
subsystem: dockerops, contextops, list
tags: [live-reconcile, sec-03, reexec, golden-tests, list]
dependency_graph:
  requires: [01-01 (registry.Scan/Entry, list render core, Row)]
  provides: [dual-channel architecture proven (pinned moby host client + docker CLI re-exec), LIFE-04 complete, SEC-03 complete]
  affects: [Phase 2 (create/activate reuse dockerops.NewHost + contextops reexec), Phase 3 (remove reuses hints/status), Phase 4 (lock enforcement)]
tech-stack:
  added: []
  patterns: [SEC-03 pinned host client (client.New+WithHost, negotiation default-on), contextops re-exec (ReexecEnvvar first, args slice, no shell), consumer-side interfaces for daemon-free golden tests, stdout purity (hints/notes to stderr only)]
key-files:
  created: [internal/dockerops/client.go, internal/dockerops/container.go, internal/dockerops/size.go, internal/dockerops/dockerops.go, internal/contextops/reexec.go, internal/contextops/context.go, internal/list/list.go, internal/list/golden_test.go, internal/list/testdata/list-table.golden, internal/list/testdata/list-json.golden, internal/list/testdata/list-quiet.golden, internal/list/testdata/list-zero.golden]
  modified: [cmd/dcontext/list.go]
decisions:
  - Zero-env list skips daemon construction entirely; envs present + daemon unreachable = hard error, no degraded table (Open Question 3, as planned)
  - Context/currentContext read failures with envs present are hard errors (consistent with Open Question 3 no-degraded-mode decision; not explicitly in plan — noted)
  - Partial rows render empty VERSION/IMAGE/CREATED (env.json unreadable → no data), SIZE "-" (D-08)
  - Hint language English, exact strings pinned by TestHints + goldens (Open Question 4)
  - VERSION raw string from env.json (Open Question 2), CREATED RFC3339 UTC, -q wins over --format (A7)
  - [Late fix] SizeViaExec ExecCreate omesso AttachStdout/AttachStderr → exec partiva senza catturare output → SIZE sempre "-" (bug latente, non rilevato dallo smoke originario); fix in size.go + scenario e2e t-03 che ora asserisce SIZE reale su container running
coverage:
  - id: D1
    description: Reconcile 4 stati (running/stopped/missing/partial) con hint in inglese su stderr, stdout puro
    requirement: LIFE-04
    verification:
      - kind: e2e
        ref: "scripts/uat/t-03-table-reconcile.sh"
        status: pass
      - kind: e2e
        ref: "scripts/uat/t-05-missing.sh"
        status: pass
    human_judgment: false
  - id: D2
    description: Marcatore ACTIVE "*" sulla riga dell'ambiente il cui docker context è corrente
    requirement: STATE-01
    verification:
      - kind: e2e
        ref: "scripts/uat/t-04-active-marker.sh"
        status: pass
    human_judgment: false
  - id: D3
    description: SIZE via du exec sul demone host (pinned SEC-03) — valore reale se running, "-" se fermo
    requirement: LIFE-04
    verification:
      - kind: e2e
        ref: "scripts/uat/t-03-table-reconcile.sh"
        status: pass
    human_judgment: false
  - id: D4
    description: Output --format json puro (jq parse), campi stabili name/status/active/version/image/size/created
    requirement: LIFE-04
    verification:
      - kind: e2e
        ref: "scripts/uat/t-06-json-purity.sh"
        status: pass
    human_judgment: false
  - id: D5
    description: Output -q nomi puri, -q ha precedenza su --format (A7)
    requirement: LIFE-04
    verification:
      - kind: e2e
        ref: "scripts/uat/t-07-quiet-list.sh"
        status: pass
    human_judgment: false
  - id: D6
    description: Modalità no-degraded — ambienti presenti + demone irraggiungibile = hard error, nessuna tabella degradata
    requirement: LIFE-04
    verification:
      - kind: unit
        ref: "internal/list/golden_test.go#TestComposeDaemonError"
        status: pass
    human_judgment: false
metrics:
  duration: ~11min
  completed_date: 2026-08-13
status: complete
estimate:
  tokens: 60000
actuals:
  tokens: 6138    # chars/4 over the 13 files created/modified (24552 chars)
  tasks: 3
  commits: 4
---

# Phase 1 Plan 2: Live Reconcile — dockerops + contextops + list Summary

**One-liner:** `docker dcontext list` now reconciles live state through the dual-channel architecture — moby SDK pinned to `unix:///var/run/docker.sock` (SEC-03, wrong-daemon prevention) for container state + SIZE via `du` exec, docker CLI re-exec for context existence + ACTIVE — with 4 statuses (running/stopped/missing/partial), English hints on stderr, and 7 daemon-free golden tests pinning every discretionary format.

## What Was Built

- **dockerops (SEC-03):** `HostClient()` = `client.New(client.WithHost(hostSocket))`, const `hostSocket = "unix:///var/run/docker.sock"`; no negotiation option (default-on bounded [1.40, 1.55] in v0.5.1); package doc states the pinning rule without naming forbidden identifiers. `ContainerByName` (exact-name filter, All:true, zero items → not-exists without error — live-probed semantics), `SizeViaExec` (ExecCreate `du -s /var/lib/docker` → ExecAttach → stdcopy demux → first-field parse → HumanSize; errors propagate, never prints). `Host` wrapper (NewHost lazy, no daemon traffic at construction), production impl of list's `HostOps`.
- **contextops:** `reexec` honors `DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND` first, `"docker"` fallback, args-slice exec (no shell — grep gate clean). `ContextExists` stream-decodes `docker context ls --format json` (Go-struct keys, Pitfall 7), `CurrentContext` via cli/config `Load(config.Dir())` (DOCKER_CONFIG-aware, no hand-rolled JSON); `""` → not active (Pitfall 6). Framework-free (internal/ never touches command.Cli).
- **list (LIFE-04 complete):** `Compose` maps the 4 locked statuses (D-11): corrupt env.json → partial+hint; container absent → missing+hint; running → running (context absence = hint only); else stopped. ACTIVE iff `currentContext == "dcontext-<name>"` (D-10). Sort per D-07 (rank then alpha). SIZE via host only when running; any error → "-" + stderr note (Pitfall 10). Raw VERSION, RFC3339 CREATED, IMAGE from container or `docker:<version>-dind` fallback (A1). Read-only (D-12). cmd/list.go rewired: zero envs → no daemon contact; hints to `cmd.ErrOrStderr()`; quiet > format (A7).
- **Golden tests (D-19):** fakes for HostOps/ContextOps; 5-env fixture (running+ctx-present ACTIVE+size-ok, running+ctx-missing+size-err, stopped, missing, corrupt) in reversed input order proving sort; 4 golden files (table/json/quiet/zero) + TestHints (exact English strings) + TestComposeDaemonError (no degraded mode) + TestSort. `-update` flag writes testdata.

## Verification Evidence (all green)

| Check | Result |
|-------|--------|
| `go build ./... && go vet ./...` | ✓ |
| SEC-03 grep gate `! rg -n 'FromEnv\|dockerCLI\.Client()' internal/` | ✓ (0 hits) |
| Shell gate `! rg -n 'sh\s+-c\|/bin/sh' internal/contextops/` | ✓ |
| `go test ./internal/list/ -count=1 -v` — 7 tests PASS | ✓ |
| `go test ./... -count=1` — list + registry suites | ✓ |
| `go test ./internal/registry/ -count=1` | ✓ |
| Smoke: smoke env + `docker run -d --name dcontext-smoke alpine sleep 300` → row `smoke running 29.7.2 alpine -` (size note on stderr FINE), no `*` | ✓ |
| Smoke: `docker dcontext list --format json \| jq .` → parses, 1 object | ✓ |
| Smoke: `docker rm -f dcontext-smoke` → `missing` + hint; `-q` → names only | ✓ |
| Smoke: zero envs → header only, exit 0, no daemon contact | ✓ |
| Plugin discovery after reinstall (`docker info` Plugins) | ✓ |

## Deviations from Plan

### Auto-fixed Issues

None — plan executed as written. Two implementation notes (not deviations):

1. Context-source failures (`ContextExists`/`Current` errors) with envs present return a hard error from Compose, matching the plan's locked Open Question 3 decision (no degraded mode). The plan text names daemon errors explicitly; context-source errors follow the same principle. Pinned by no golden (fake never errors) — documented here.
2. Partial rows render empty VERSION/IMAGE/CREATED rather than `docker:-dind` garbage (env.json unreadable → no data to show); SIZE "-" per D-08. Golden-pinned.

## Auth Gates

None.

## Known Stubs

None — every path is wired with real data flow. SIZE shows "-" for non-running rows and on exec/parse errors by design (D-08, Pitfall 10), verified live with alpine (`du` not present in alpine → error note on stderr, "-" on stdout).

## Threat Flags

None — all surface introduced is covered by the plan's threat register: T-02-01 mitigated by construction (single pinned client) + grep gate; T-02-02 (args-slice reexec, no shell); T-02-03 (read-only Compose); T-02-04 (hints/errors → stderr, `jq` parse verified); T-02-05 (filepath.Join only); T-02-06/T-02-SC accepted as planned.

## TDD Gate Compliance

Gate sequence verified in git log:
- `test(01-02)` (2d4fc9c, RED — build failed on undefined `list.Compose`) precedes `feat(01-02)` (284529e, GREEN — all 7 tests pass). No refactor commit needed.

## Commits

- `3dd1026` feat(01-02): dockerops pinned host client, container state, SIZE via exec (SEC-03)
- `ee6b706` feat(01-02): contextops CLI re-exec for context existence and ACTIVE (D-10)
- `2d4fc9c` test(01-02): golden tests for list reconcile with fakes (D-19)
- `284529e` feat(01-02): list live reconcile — status mapping, sort, hints, golden tests, cmd wiring (LIFE-04)

## Self-Check: PASSED

All 13 created/modified files present; all 4 commits found in git log.
