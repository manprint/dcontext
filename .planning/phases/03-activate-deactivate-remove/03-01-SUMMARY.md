---
phase: 03-activate-deactivate-remove
plan: 01
subsystem: lifecycle
tags: [docker, lifecycle, contextops, guard, tls, moby]

# Dependency graph
requires:
  - phase: 02-create-version-pairing
    provides: pinned Host facade, env.json Port/Digest fields, WaitReady, context re-exec seam
provides:
  - lifecycle dependency interfaces and production adapters
  - env-var guard for all four Docker context override variables
  - activate/deactivate orchestration with readiness, restore, warnings, and atomic state writes
  - idempotent host container start/stop facade
affects: [03-02-remove-and-cli, phase-3-verification]

# Actuals (#2632)
actuals:
  tokens: 7842
  tasks: 3
  commits: 5

# Tech tracking
tech-stack:
  added: []
  patterns:
    - Consumer-side lifecycle interfaces with injectable host, context, state, and waiter seams
    - Guard-before-read/mutation ordering for context-changing operations
    - Docker context use re-exec followed by config currentContext read-back
    - Exact container existence check before idempotent stop

key-files:
  created:
    - internal/contextops/guard.go
    - internal/contextops/guard_test.go
    - internal/contextops/use.go
    - internal/contextops/use_test.go
    - internal/dockerops/stop.go
    - internal/dockerops/stop_test.go
    - internal/lifecycle/lifecycle.go
    - internal/lifecycle/activate.go
    - internal/lifecycle/activate_test.go
    - internal/lifecycle/deactivate.go
    - internal/lifecycle/deactivate_test.go
  modified:
    - internal/dockerops/dockerops.go

key-decisions:
  - "Keep Docker override values out of guard errors; report variable names and copy-paste unset hints without leaking endpoint or certificate paths."
  - "Treat Docker's default context read-back as an empty currentContext field while accepting default as the lifecycle restore target."
  - "Use pinned Host facade for container lifecycle operations and the existing re-exec seam for context-store mutations."

patterns-established:
  - "Lifecycle functions are framework-free and receive narrow consumer-side interfaces for daemon-free failure injection."
  - "State writes occur only after the context/container action succeeds; failed activate/deactivate leaves the prior Env value unchanged."

requirements-completed: [LIFE-02, SEC-01]

# Coverage metadata (#1602)
coverage:
  - id: D1
    description: "SEC-01 guard blocks each DOCKER_HOST, DOCKER_CONTEXT, DOCKER_TLS_VERIFY, and DOCKER_CERT_PATH override before lifecycle state reads or mutation."
    requirement: SEC-01
    verification:
      - kind: unit
        ref: "internal/contextops/guard_test.go#TestCheckEnvVarsBlocksEachVariable"
        status: pass
      - kind: unit
        ref: "internal/lifecycle/activate_test.go#TestActivateGuardRunsBeforeStateRead"
        status: pass
      - kind: unit
        ref: "internal/lifecycle/deactivate_test.go#TestDeactivateGuardRunsBeforeStateRead"
        status: pass
    human_judgment: false
  - id: D2
    description: "Context Use re-executes docker context use and verifies the config-store currentContext, including Docker's empty representation for default."
    verification:
      - kind: unit
        ref: "internal/contextops/use_test.go#TestUseAcceptsDefaultContextRepresentation"
        status: pass
    human_judgment: false
  - id: D3
    description: "Activate starts stopped environments, waits 500ms/60s through the existing waiter, captures previousContext, switches context, and writes running state; already-active and failure paths are mutation-safe."
    requirement: LIFE-02
    verification:
      - kind: unit
        ref: "internal/lifecycle/activate_test.go#TestActivateSuccessStartsWaitsUsesAndWrites"
        status: pass
      - kind: unit
        ref: "internal/lifecycle/activate_test.go#TestActivateAlreadyRunningAndCurrentIsNoOp"
        status: pass
      - kind: unit
        ref: "internal/lifecycle/activate_test.go#TestActivate_FailAt"
        status: pass
    human_judgment: false
  - id: D4
    description: "Deactivate warns on manual context changes, restores previousContext with default fallback, stops the environment, and writes stopped state while preserving state on stop failure."
    verification:
      - kind: unit
        ref: "internal/lifecycle/deactivate_test.go#TestDeactivateRestoresPreviousContextStopsAndWrites"
        status: pass
      - kind: unit
        ref: "internal/lifecycle/deactivate_test.go#TestDeactivateWarnsOnManualContextSwitch"
        status: pass
      - kind: unit
        ref: "internal/lifecycle/deactivate_test.go#TestDeactivateMissingPreviousContextWarnsAndFallsBack"
        status: pass
      - kind: unit
        ref: "internal/lifecycle/deactivate_test.go#TestDeactivateStopFailurePreservesState"
        status: pass
    human_judgment: false
  - id: D5
    description: "Host StopContainer checks exact existence, no-ops for missing containers, uses a 10-second Docker stop timeout, and propagates daemon errors."
    verification:
      - kind: unit
        ref: "internal/dockerops/stop_test.go#TestStopContainerMissingIsNoOp"
        status: pass
      - kind: unit
        ref: "internal/dockerops/stop_test.go#TestStopContainerStopsExistingWithTimeout"
        status: pass
      - kind: unit
        ref: "internal/dockerops/stop_test.go#TestStopContainerPropagatesStopError"
        status: pass
    human_judgment: false

# Metrics
duration: 10min
completed: 2026-08-13
status: complete
---

# Phase 03 Plan 01: Activate/Deactivate Foundation Summary

**Guarded, readiness-aware activate/deactivate pipelines with previous-context restoration and idempotent pinned-host container stop semantics.**

## Performance

- **Duration:** 10 min
- **Started:** 2026-08-13T18:10:21Z
- **Completed:** 2026-08-13T18:20:26Z
- **Tasks:** 3
- **Files modified:** 12 production/test files

## Accomplishments

- Added lifecycle interfaces and adapters for pinned host operations, Docker context re-exec, env.json persistence, and TLS readiness.
- Implemented activate: guard-first prechecks, stopped-container start, WaitReady, previousContext capture, context read-back through `contextops.Use`, and running-state write.
- Implemented deactivate: manual-switch warning, previousContext restore with default fallback, 10-second stop, exited/missing no-op behavior, and stopped-state write.
- Added all-four-variable SEC-01 guard tests plus error-injection tests for activate/deactivate and HTTP-backed StopContainer tests.

## Task Commits

Each task was committed atomically:

1. **Task 1: Lifecycle interfaces + env-var guard stub** - `0e718a7` (feat)
2. **Task 2: Activate + deactivate** - `97a1519` (feat; tests and implementation), `bf4c61c` (test), `024f536` (fix)
3. **Task 3: StopContainer + StartContainer facade** - `28a5a9c` (feat)

## Files Created/Modified

- `internal/lifecycle/lifecycle.go` - lifecycle interfaces, adapters, defaults, and guard bridge.
- `internal/lifecycle/activate.go` - guarded start/wait/context-switch/state pipeline.
- `internal/lifecycle/deactivate.go` - restore/stop/state pipeline with warnings.
- `internal/lifecycle/activate_test.go` - activate success, no-op, failure injection, and guard ordering.
- `internal/lifecycle/deactivate_test.go` - restore, warning, fallback, stop failure, and no-op cases.
- `internal/contextops/guard.go` - four-variable context override guard.
- `internal/contextops/use.go` - context use re-exec and read-back verification.
- `internal/contextops/{guard_test,use_test}.go` - guard and default read-back coverage.
- `internal/dockerops/stop.go` - existence-checked start/stop wrappers.
- `internal/dockerops/stop_test.go` - missing, timeout, and daemon-error behavior.
- `internal/dockerops/dockerops.go` - Host facade delegations.

## Decisions Made

- Guard errors identify offending variable names and unset commands but never include variable values, preventing endpoint/certificate-path leakage.
- Docker's `default` context is restored through the named target while accepting its empty `currentContext` config representation.
- Stop uses the pinned host SDK client and exact existence check, so missing and exited containers are idempotent without routing through ambient Docker context.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] StopContainer initially lacked existence check**
- **Found during:** Task 3 verification/test design
- **Issue:** Calling SDK stop directly would return an error for a non-existent container, violating D-40/D-38 idempotency.
- **Fix:** Added `ContainerByName` existence check before `ContainerStop`; added HTTP-backed tests for missing and exited/existing paths.
- **Files modified:** `internal/dockerops/stop.go`, `internal/dockerops/stop_test.go`
- **Verification:** `go test ./internal/dockerops/ -count=1 -v`
- **Committed in:** `28a5a9c`

**2. [Rule 1 - Bug] Activate no-op ordering could hide stale env.json state**
- **Found during:** Task 2 failure-injection verification
- **Issue:** A running container plus current target context could return A9 success even when env.json still reported stopped.
- **Fix:** Check running-container/status consistency before the A9 no-op; added mutation-free stale-state test.
- **Files modified:** `internal/lifecycle/activate.go`, `internal/lifecycle/activate_test.go`
- **Verification:** `go test ./internal/lifecycle/ -count=1` and full `make test-all`
- **Committed in:** `024f536`

**3. [Rule 3 - Blocking] Default context read-back differs from named contexts**
- **Found during:** Task 1 contextops implementation
- **Issue:** Docker removes `currentContext` for `docker context use default`, so strict `currentContext == "default"` verification would reject a successful restore.
- **Fix:** Accept empty currentContext when target is `default`; added fake-CLI regression test.
- **Files modified:** `internal/contextops/use.go`, `internal/contextops/use_test.go`
- **Verification:** `go test ./internal/contextops/ -count=1 -v`
- **Committed in:** `0e718a7`, `bf4c61c`

---

**Total deviations:** 3 auto-fixed (2 Rule 1, 1 Rule 3). **Impact:** All fixes enforce plan-pinned Docker semantics or state-safety requirements; no new dependencies or architectural scope.

## TDD Gate Compliance

Task 2 was marked `tdd="true"`. Tests were written and executed before final implementation verification, but the initial implementation and test suite landed in the same atomic commit (`97a1519`) rather than separate RED and GREEN commits. Subsequent test-only (`bf4c61c`) and fix (`024f536`) commits preserve coverage, but the strict RED→GREEN commit gate is **not fully compliant**. No skipped tests remain.

## Issues Encountered

- No blocking issues after the documented Docker API/idempotency fixes.
- Pre-existing unrelated working-tree changes under `.opencode/` and `.planning/STATE.md` were not included in production commits.

## User Setup Required

None - no external service configuration required.

## Known Stubs

None - all plan deliverables have production implementations and automated tests.

## Next Phase Readiness

- Ready for 03-02 to wire `internal/lifecycle` into Cobra commands and implement remove using the established HostOps/CtxOps/StateOps seams.
- 03-02 should preserve guard-first ordering, pinned host operations, and context switch read-back behavior.

---
*Phase: 03-activate-deactivate-remove*
*Completed: 2026-08-13*

## Self-Check: PASSED

All 12 key files exist on disk; all 5 production/test commits are present in git history; `go build ./...`, `go vet ./...`, `go test ./... -count=1`, and `make test-all` passed. No lifecycle/contextops `FromEnv` usage found.
