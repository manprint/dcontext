---
phase: 03-activate-deactivate-remove
plan: 02
subsystem: lifecycle
tags: [docker, lifecycle, remove, cobra, uat, root-cleanup]

# Dependency graph
requires:
  - phase: 03-activate-deactivate-remove
    provides: guarded activate/deactivate orchestration, pinned host lifecycle facade, context use/remove seams
provides:
  - safe remove lifecycle with stop, context switch-away, context removal, helper cleanup, and terminal state handling
  - activate, deactivate, and remove Cobra command wiring with global locking
  - automated UAT scenarios t-15 through t-20 with host-clean enforcement
affects: [phase-3-verification, phase-4-export-import]

# Actuals (#2632)
actuals:
  tokens: 7234
  tasks: 3
  commits: 9

# Tech tracking
tech-stack:
  added: []
  patterns:
    - Remove root-owned bind-mounted data through a pinned-host helper container
    - Stop and remove environment container before context/data teardown
    - Lifecycle command adapters reuse global flock, guard-first execution, and stderr diagnostics

key-files:
  created:
    - internal/dockerops/remove_dir.go
    - internal/lifecycle/remove.go
    - internal/lifecycle/remove_test.go
    - cmd/dcontext/activate.go
    - cmd/dcontext/deactivate.go
    - cmd/dcontext/remove.go
    - scripts/uat/t-15-activate.sh
    - scripts/uat/t-16-deactivate.sh
    - scripts/uat/t-17-remove.sh
    - scripts/uat/t-18-env-var-guard.sh
    - scripts/uat/t-19-broken-state.sh
    - scripts/uat/t-20-remove-force-current-context.sh
  modified:
    - cmd/dcontext/root.go
    - internal/dockerops/dockerops.go
    - internal/lifecycle/lifecycle.go
    - internal/lifecycle/activate_test.go
    - scripts/uat/lib.sh

key-decisions:
  - "Remove stops and removes the environment container before helper cleanup, guaranteeing no bind mount remains during directory deletion."
  - "Force reconstruction derives targets from the validated dcontext-name namespace and tolerates unreadable env.json."
  - "UAT cleanup explicitly restores default context and uses --context default for host daemon inspection."

patterns-established:
  - "Terminal remove writes removed state only after external teardown succeeds, then deletes env.json and its registry directory."
  - "All lifecycle commands acquire the global registry lock for their complete mutation pipeline."

requirements-completed: [LIFE-02, LIFE-03, LIFE-05, SEC-01, STATE-04]

# Coverage metadata (#1602)
coverage:
  - id: D1
    description: "Activate starts a stopped environment, waits through the existing readiness seam, switches to dcontext-name, persists running state, and exposes an idempotent command surface."
    requirement: LIFE-02
    verification:
      - kind: unit
        ref: "internal/lifecycle/activate_test.go#TestActivateSuccessStartsWaitsUsesAndWrites"
        status: pass
      - kind: e2e
        ref: "scripts/uat/t-15-activate.sh"
        status: pass
    human_judgment: false
  - id: D2
    description: "Deactivate restores activation-time previousContext, stops the environment, persists stopped state, and handles manual context switches with a warning."
    requirement: LIFE-03
    verification:
      - kind: unit
        ref: "internal/lifecycle/deactivate_test.go#TestDeactivateRestoresPreviousContextStopsAndWrites"
        status: pass
      - kind: unit
        ref: "internal/lifecycle/deactivate_test.go#TestDeactivateWarnsOnManualContextSwitch"
        status: pass
      - kind: e2e
        ref: "scripts/uat/t-16-deactivate.sh"
        status: pass
    human_judgment: false
  - id: D3
    description: "Remove safely tears down running or stopped environments: stop, remove container, switch away from current context, idempotently remove context, helper-clean root-owned data, and remove registry state."
    requirement: LIFE-05
    verification:
      - kind: unit
        ref: "internal/lifecycle/remove_test.go#TestRemoveForceStopsSwitchesRemovesDataAndWrites"
        status: pass
      - kind: unit
        ref: "internal/lifecycle/remove_test.go#TestRemoveFailureInjectionPreservesOrdering"
        status: pass
      - kind: e2e
        ref: "scripts/uat/t-17-remove.sh"
        status: pass
      - kind: e2e
        ref: "scripts/uat/t-20-remove-force-current-context.sh"
        status: pass
    human_judgment: false
  - id: D4
    description: "Force removal reconstructs broken or partial environments without parseable env.json and cleans any matching container, context, and registry directory."
    requirement: STATE-04
    verification:
      - kind: unit
        ref: "internal/lifecycle/remove_test.go#TestRemoveForceReconstructsBrokenState"
        status: pass
      - kind: e2e
        ref: "scripts/uat/t-19-broken-state.sh"
        status: pass
    human_judgment: false
  - id: D5
    description: "All four Docker override variables block activate, deactivate, and remove before state mutation while read-only list remains usable."
    requirement: SEC-01
    verification:
      - kind: unit
        ref: "internal/lifecycle/remove_test.go#TestRemoveGuardRunsBeforeStateRead"
        status: pass
      - kind: e2e
        ref: "scripts/uat/t-18-env-var-guard.sh"
        status: pass
    human_judgment: false
  - id: D6
    description: "Full automated gate passes unit tests, build, vet, UAT t-01 through t-20, and host-clean post-cleanup."
    verification:
      - kind: unit
        ref: "go build ./..."
        status: pass
      - kind: unit
        ref: "go vet ./..."
        status: pass
      - kind: e2e
        ref: "scripts/uat/run.sh"
        status: pass
      - kind: e2e
        ref: "make test-all"
        status: pass
    human_judgment: false

# Metrics
duration: 44min
completed: 2026-08-13
status: complete
---

# Phase 03 Plan 02: Remove Lifecycle and Command Wiring Summary

**Safe dind removal with force reconstruction, current-context protection, guard-first Cobra commands, and automated t-15..t-20 UAT coverage.**

## Performance

- **Duration:** 44 min
- **Started:** 2026-08-13T18:23:02Z
- **Completed:** 2026-08-13T19:07:47Z
- **Tasks:** 3
- **Files modified:** 17 plan deliverable files

## Accomplishments

- Implemented ordered remove teardown with stop/remove container, switch-away before context removal, root helper cleanup, force broken-state reconstruction, and terminal registry deletion.
- Wired activate, deactivate, and remove Cobra commands with guard-first execution, pinned host access, global locking, and `--force/-f` removal.
- Added six automated UAT scenarios proving activation, restoration, removal, env-var guard coverage, broken-state recovery, and current-context safety.

## Task Commits

Each task was committed atomically:

1. **Task 1: Remove lifecycle + Cobra remove wiring** - `8dda9d2` (feat)
2. **Task 2: Activate/deactivate commands + e2e t-15..t-20** - `5995f4a` (test), `8b43d99` (feat), `465219d` (fix), `4358568` (fix), `521a28f` (fix), `4407edf` (test)
3. **Task 3: SUMMARY coverage wiring + full gate** - `a4b24f9` (fix; final lifecycle ordering correction and verification)

Additional task-related fix commits: `4a1074a` (fix; terminal state ordering).

## Files Created/Modified

- `internal/lifecycle/remove.go` - ordered, guarded remove orchestration and force reconstruction.
- `internal/lifecycle/remove_test.go` - success, blocked, creating, broken-state, guard, and per-step failure tests.
- `internal/dockerops/remove_dir.go` - root helper container data-directory cleanup.
- `cmd/dcontext/{activate,deactivate,remove}.go` - lifecycle command adapters.
- `scripts/uat/t-15-activate.sh` through `t-20-remove-force-current-context.sh` - end-to-end scenarios.
- `scripts/uat/lib.sh` - context-safe host cleanup for active environment tests.

## Decisions Made

- Remove deletes stopped environment containers before deleting bind-mounted data; this prevents daemon bind mounts from surviving directory cleanup.
- `--force` accepts corrupt or missing env.json and reconstructs cleanup from the exact `dcontext-<name>` namespace.
- UAT fixture cleanup restores `default` and uses the pinned/default host context for inspection, preventing context selection from hiding host resources.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Removed stopped containers as part of successful teardown**
- **Found during:** Task 2 UAT t-17
- **Issue:** Initial remove stopped the container but left it present, violating LIFE-05 container cleanup and host-clean behavior.
- **Fix:** Added `HostOps.RemoveContainer` and remove-by-name after successful stop, with unit failure injection.
- **Files modified:** `internal/lifecycle/lifecycle.go`, `internal/lifecycle/remove.go`, `internal/dockerops/dockerops.go`, lifecycle tests.
- **Verification:** `t-17`, `t-19`, `t-20`, `make test-all`.
- **Committed in:** `4358568`

**2. [Rule 1 - Bug] Made UAT host inspection context-safe**
- **Found during:** Task 2 UAT t-15 and full runner
- **Issue:** Assertions used ambient Docker context after activate, so inspect queried the env context and could not see the host container; cleanup also failed while current context remained active.
- **Fix:** Restore default before cleanup and use `docker --context default` for host inspection/root cleanup.
- **Files modified:** `scripts/uat/lib.sh`, `scripts/uat/t-15-activate.sh`, `scripts/uat/t-16-deactivate.sh`, `scripts/uat/t-17-remove.sh`, `scripts/uat/t-19-broken-state.sh`.
- **Verification:** `scripts/uat/t-15-activate.sh`, `t-16`, `t-17`, `t-19`, `t-20`, `make test-all`.
- **Committed in:** `465219d`, `521a28f`

**3. [Rule 1 - Bug] Preserved broken-state recoverability on helper cleanup failure**
- **Found during:** Task 1 failure-injection review
- **Issue:** Writing `removed` before data cleanup could erase the only state marker when helper cleanup failed.
- **Fix:** Move terminal state write after successful helper cleanup; retain env.json on failure.
- **Files modified:** `internal/lifecycle/remove.go`, `internal/lifecycle/remove_test.go`.
- **Verification:** `go test ./internal/lifecycle/ -count=1`, `make test-all`.
- **Committed in:** `4a1074a`, `a4b24f9`

**4. [Rule 2 - Missing Critical] Expanded UAT guard coverage to all three mutating commands**
- **Found during:** Task 2 SEC-01 verification
- **Issue:** Initial t-18 only exercised remove despite requirement covering activate, deactivate, and remove.
- **Fix:** Matrix test now checks all four variables against all three lifecycle commands and confirms list remains unguarded.
- **Files modified:** `scripts/uat/t-18-env-var-guard.sh`.
- **Verification:** `t-18-env-var-guard.sh`, `make test-all`.
- **Committed in:** `4407edf`

---

**Total deviations:** 4 auto-fixed (3 Rule 1, 1 Rule 2). **Impact:** All fixes were correctness, safety, or required coverage; no new dependencies or architectural scope.

## Issues Encountered

- First full UAT run left active fixtures because assertions queried the activated context instead of the pinned host. Fixed and reran from a clean host; final full gate passed.
- Repository had pre-existing `.opencode/gsd-core/workflows/verify-work.md` modification and ignored/untracked GSD installation artifacts. Left untouched.

## Authentication Gates

None.

## Known Stubs

None — all plan deliverables have production implementations and passing automated verification.

## Threat Flags

| Flag | File | Description |
|------|------|-------------|
| threat_flag: none | — | No security surface beyond planned context mutation, pinned host operations, root helper cleanup, and env-var guard mitigations. |

## Next Phase Readiness

- Phase 3 lifecycle requirements are implemented and fully automated through t-20.
- Ready for phase verification and transition to the next roadmap phase.

## Self-Check: PASSED

- All 17 changed deliverable files exist.
- Task commits `8dda9d2`, `5995f4a`, `8b43d99`, `4a1074a`, `465219d`, `4358568`, `521a28f`, `4407edf`, and `a4b24f9` exist in history.
- `go build ./...`, `go vet ./...`, `go test ./... -count=1`, `bash scripts/uat/run.sh`, and `make test-all` passed.
- UAT reported `ALL PASS` and `host-clean`.
