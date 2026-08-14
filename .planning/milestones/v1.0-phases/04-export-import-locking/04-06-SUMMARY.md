---
phase: 04-export-import-locking
plan: 06
subsystem: concurrency
tags: [go, flock, subprocess, ports, cobra, uat]

gap_closure: true
gap_ids: [INT-02, LIFE-01, STATE-02]

requires:
  - phase: 04-export-import-locking
    provides: short global/per-environment mutation locking and durable ReservePort handoff
provides:
  - create-specific shared global lock acquisition with exact same-name fail-fast semantics
  - subprocess proof for independent lock overlap and cross-process port reservation
  - observable, ownership-scoped concurrent-create UAT with three-round repeated probe
affects: [phase-04-verification, LIFE-01, STATE-02]

actuals:
  tokens: 197
  tasks: 2
  commits: 18

tech-stack:
  added: []
  patterns:
    - shared TryRLock reserved only through create per-environment lock handoff
    - bounded 2-second shared-global retry at 5ms intervals for transient exclusive reservation
    - per-port flock retained across create.Run and released on success or rollback
    - exact owned UAT fixture registration with captured child diagnostics

key-files:
  created:
    - scripts/uat/test-t12-repeated.sh
    - .planning/phases/04-export-import-locking/04-06-SUMMARY.md
  modified:
    - internal/registry/lock.go
    - internal/registry/lock_test.go
    - cmd/dcontext/mutation_lock.go
    - cmd/dcontext/mutation_lock_test.go
    - cmd/dcontext/create.go
    - scripts/uat/t-12-create-concurrent.sh
    - .planning/phases/04-export-import-locking/04-UAT.md

key-decisions:
  - "Create uses shared global TryRLock only during short per-environment lock acquisition; non-create mutators retain exclusive AcquireMutationLocks semantics."
  - "Create validates one environment lock name through the canonical path validator, releases global before host construction and create.Run, and retains only the per-environment lock."
  - "ReservePort remains independent from global registry locking; each candidate flock is held from bind-test through create success or rollback."

patterns-established:
  - "Independent creates may overlap in image pull, bootstrap, readiness, and Docker lifecycle work while distinct environment locks remain owned."
  - "UAT children write stdout/stderr below WORK; assertions reject registry-busy, port-bind, readiness, and TLS diagnostics before state/resource checks."

requirements-completed: [LIFE-01, STATE-02]

coverage:
  - id: INT-02-LOCK-DESIGN
    description: "Create-specific shared global reservation, canonical per-environment TryLock, exact busy text, and absent-root safety are covered without changing non-create mutation locking."
    requirement: STATE-02
    verification:
      - kind: unit
        ref: "internal/registry/lock_test.go#TestCreateMutationLocksAbsentRootCreatesNoEnvironmentRoot"
        status: pass
      - kind: unit
        ref: "cmd/dcontext/mutation_lock_test.go#TestCreateMutationAdapterIndependentNamesAndBusyText"
        status: pass
    human_judgment: false
  - id: INT-02-PROCESS
    description: "Separate processes hold env-a through long-work simulation while env-b acquires and env-a returns exact busy text within bounded time."
    requirement: STATE-02
    verification:
      - kind: integration
        ref: "internal/registry/lock_test.go#TestCreateMutationLocksIndependentNames"
        status: pass
    human_judgment: false
  - id: INT-02-PORT
    description: "Independent processes receive distinct reserved ports and released port locks are reusable."
    requirement: LIFE-01
    verification:
      - kind: integration
        ref: "internal/registry/lock_test.go#TestReservePortAcrossProcesses"
        status: pass
      - kind: unit
        ref: "internal/registry/lock_test.go#TestReservePortUsesDistinctLocksAndReleases"
        status: pass
    human_judgment: false
  - id: INT-02-UAT
    description: "Concurrent t-12 creates capture diagnostics, produce distinct ports and TLS-reachable running environments, and remove exact owned resources."
    requirement: LIFE-01
    verification:
      - kind: e2e
        ref: "scripts/uat/t-12-create-concurrent.sh"
        status: pass
      - kind: e2e
        ref: "scripts/uat/test-t12-repeated.sh"
        status: pass
    human_judgment: false
  - id: INT-02-QUALITY
    description: "Production, subprocess, command-adapter, full Go, vet, build, strict-runner regression, and unchanged verification-file checks pass."
    requirement: STATE-02
    verification:
      - kind: other
        ref: "make build && go test ./... -count=1 && go vet ./..."
        status: pass
      - kind: other
        ref: "bash scripts/uat/run-strict-regression.sh"
        status: pass
      - kind: other
        ref: "git diff --exit-code -- .planning/phases/04-export-import-locking/04-VERIFICATION.md"
        status: pass
    human_judgment: false

duration: 103 min
completed: 2026-08-14
status: complete
---

# Phase 4 Plan 6: Independent Concurrent Create Summary

**Independent creates now share only short global acquisition, retain exact per-environment fail-fast locks, reserve distinct ports across processes, and pass repeated TLS-backed t-12 UAT with owned cleanup.**

## Performance

- **Duration:** approximately 103 min, including implementation, Docker timing investigation, repeated UAT, and full Go quality gates.
- **Started:** 2026-08-14T07:27:00Z
- **Completed:** 2026-08-14T09:10:29Z
- **Tasks:** 2 of 2
- **Files modified:** 8 production/test/UAT/metadata files plus this summary

## Accomplishments

- Added `registry.AcquireCreateMutationLocks`, using shared `TryRLock` with bounded retry, one nonblocking per-environment `TryLock`, exact `environment '<name>' is busy`, and immediate global release. Existing `AcquireMutationLocks` remains unchanged for activate, deactivate, remove, export, and import.
- Routed only `create` through the create-specific adapter. Host construction, image pull, bootstrap, readiness, and Docker lifecycle remain outside global lock scope; per-environment ownership remains until completion or rollback.
- Proved process-level lock overlap, same-name bounded failure, absent-root behavior, and durable cross-process port handoff. `d6e88e5` `ReservePort` remains the second safety boundary and was not replaced by global locking.
- Updated t-12 to capture child stdout/stderr, reject registry/port/readiness/TLS failures, register exact resources before launch, and clean via the shared ownership-scoped EXIT trap. Added three-round isolated `test-t12-repeated.sh` probe outside strict t-01..t-26 matrix.
- Refreshed `04-UAT.md` with INT-02/LIFE-01/STATE-02 evidence and marker `PHASE-04-06-T12-REPEATED-PASS`; left `04-VERIFICATION.md` unchanged for downstream re-verification.

## Task Commits

1. **Task 1: Give create shared global acquisition and durable port handoff** — `c193cc8` (feat)
2. **Task 2: Make t-12 observable, failure-safe, and repeatable** — `20d523d` (test), `d176f40` (test), `ebc3f70` (fix), `628c97d` (fix)

**Plan metadata:** `ba01e96`, `b22973f`, `ebe9d60`, `7dfddf9`, `a849419`, `045650c`, `426d323`, `96b96cd`, `2dfccdb`, `05bc54f`, `cbe7fc3`, `4a46aa6`.

## Verification Results

- `go test ./internal/registry ./cmd/dcontext -run 'Test(CreateMutationLocks|MutationAdapter|ReservePort|.*Lock)' -count=1` — PASS.
- `bash -n scripts/uat/t-12-create-concurrent.sh scripts/uat/test-t12-repeated.sh` — PASS.
- `make build` — PASS.
- `go test ./... -count=1` — PASS.
- `go vet ./...` — PASS.
- `bash scripts/uat/run-strict-regression.sh` — PASS.
- `git diff --exit-code -- .planning/phases/04-export-import-locking/04-VERIFICATION.md` — PASS; file not edited.
- Direct `bash scripts/uat/t-12-create-concurrent.sh` — PASS; latest output `ports=2375,2376 versions=29.7.2,29.7.2`.
- Required `bash scripts/uat/test-t12-repeated.sh` — PASS:
  - Round 1: ports `2375,2376`; versions `29.7.2,29.7.2`.
  - Round 2: ports `2376,2375`; versions `29.7.2,29.7.2`.
  - Round 3: ports `2376,2375`; versions `29.7.2,29.7.2`.
- Additional stress: five complete three-round invocations passed, 15/15 rounds, with observed port pairs `2375,2376` or `2376,2375`; no registry-busy, port-bind, readiness, or TLS diagnostics.
- `t-26-lock-busy.sh` — PASS; absent-root and exact same-name busy behavior remain green.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Test/UAT bug] Preserve child diagnostics and reject explicit readiness failures**
- **Found during:** Task 2 repeated UAT.
- **Issue:** Initial repeated probe exposed one transient live Docker startup where one child returned `env not ready after 1m0s`; t-12 logs made failure diagnosable, but assertions did not yet match all readiness text.
- **Fix:** Captured all child logs, added explicit rejection for `env not ready after`, `Cannot connect to the Docker daemon`, `address already in use`, `EADDRINUSE`, and related diagnostics. Re-ran required probe plus 15-round stress proof successfully.
- **Files modified:** `scripts/uat/t-12-create-concurrent.sh`, `scripts/uat/test-t12-repeated.sh`.
- **Verification:** Required three rounds and five additional three-round invocations passed; `go test`, vet, build, and strict regression passed.
- **Committed in:** `20d523d`, `d176f40`, `ebc3f70`.

**2. [Rule 2 - Lock ordering] Keep shared reservation ahead of lock-parent setup**
- **Found during:** Final task review.
- **Issue:** Create-specific path initially created `stateRoot/locks` before taking global reservation, weakening the canonical global-first ordering during initialization.
- **Fix:** Acquire shared global reservation before lock-parent setup, then release it only after per-environment lock ownership is established.
- **Files modified:** `internal/registry/lock.go`.
- **Verification:** Full Go test/vet/build, targeted lock tests, t-12, t-26, and strict regression passed.
- **Committed in:** `628c97d`.

**Impact:** Required lock-order hardening and UAT host-clean assertion; no architectural scope expansion.

**Total deviations:** 2 auto-fixed (Rule 1: 1, Rule 2: 1).

## Issues Encountered

- One early repeated UAT attempt hit a Docker daemon startup timing failure in env-c1 after both containers were later observed running. Captured logs identified it; subsequent required and stress runs passed. No production rollback or cleanup residue remained.
- Working tree contained pre-existing `.opencode/`, `.planning/`, and `scripts/uat/__pycache__/` changes. Only plan-scoped files were staged.

## Auth Gates

None.

## Known Stubs

None in files created or modified by this plan.

## Threat Surface Review

No new network endpoint or authentication path. Lock trust boundary mitigation is implemented with shared-global bounded acquisition, exclusive per-environment ownership, exact busy semantics, canonical lock paths, and reverse release. Port handoff retains selected per-port flock through create completion/rollback. UAT cleanup registers only absent exact resources below isolated `WORK`.

## Next Phase Readiness

Ready for downstream Phase 4 re-verification and Plan 04-07. Do not treat this summary as final Phase 4 certification; `04-VERIFICATION.md` remains intentionally unchanged.

## Self-Check: PASSED

- All seven planned production/test/UAT artifacts and this summary exist.
- Task commits `c193cc8`, `20d523d`, `d176f40`, `ebc3f70`, and `628c97d` exist; metadata commits exist through `045650c`.
- Coverage entries are automated and set `human_judgment: false`.
- Required full Go build/test/vet, lock/process tests, strict regression, direct t-12, and repeated t-12 proof passed.
- `04-VERIFICATION.md` was not edited.

---
*Phase: 04-export-import-locking*
*Plan: 06*
*Status: complete*
