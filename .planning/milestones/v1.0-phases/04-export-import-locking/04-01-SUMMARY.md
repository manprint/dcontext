---
phase: 04-export-import-locking
plan: 01
subsystem: concurrency
tags: [go, flock, cobra, lifecycle, locking]

requires:
  - phase: 03-activate-deactivate-remove
    provides: guarded lifecycle commands, pinned host client, atomic registry state writes
provides:
  - short nonblocking global reservation at ~/.dcontext/.lock
  - sorted nonblocking per-environment locks under ~/.dcontext/locks/
  - canonical mutation-lock command adapter and guard-first mutator enforcement
  - subprocess evidence for global release, fail-fast contention, cleanup, and absent-root safety
affects: [04-02 archive export, 04-03 import, STATE-02]

actuals:
  tokens: 6051
  tasks: 3
  commits: 9

tech-stack:
  added: []
  patterns:
    - global TryLock reservation released immediately after sorted per-environment acquisition
    - reverse-order per-environment unlock cleanup
    - guard, validate, derive paths, lock, then construct pinned host

key-files:
  created:
    - cmd/dcontext/mutation_lock.go
    - cmd/dcontext/mutation_lock_test.go
    - internal/registry/lock_test.go
  modified:
    - internal/registry/lock.go
    - cmd/dcontext/create.go
    - cmd/dcontext/activate.go
    - cmd/dcontext/deactivate.go
    - cmd/dcontext/remove.go

key-decisions:
  - "Keep global reservation short; retain only sorted per-environment locks across long Docker and lifecycle work."
  - "Create only state-root lock artifacts during acquisition; never create environments root as a lock side effect."
  - "Use one command adapter and pinned-host seam for all mutators; list remains lock-free."

patterns-established:
  - "Mutation path: lifecycle.Guard, name validation, path derivation, lock acquisition, pinned host construction, lifecycle operation."
  - "Busy contention returns exact environment '<name>' is busy without host construction or environment-root mutation."

requirements-completed: [STATE-02]
# STATE-02 is shared with 04-04; global REQUIREMENTS.md remains pending until
# every declaring plan completes, per the shared-ID gate.

coverage:
  - id: LOCK-API
    description: "Registry lock API uses exact state-root paths, 0700 parent directories, 0600 lock files, lexical deduplication, nonblocking acquisition, and reverse release."
    requirement: STATE-02
    verification:
      - kind: unit
        ref: "internal/registry/lock_test.go; go test ./internal/registry -run 'Test.*Lock' -count=1"
        status: pass
    human_judgment: false
  - id: LOCK-ADAPTER
    description: "Command adapter owns per-environment locks while global reservation is released."
    requirement: STATE-02
    verification:
      - kind: unit
        ref: "cmd/dcontext/mutation_lock_test.go#TestMutationAdapterReleasesGlobalAfterPerEnvironmentAcquire"
        status: pass
    human_judgment: false
  - id: MUTATOR-CREATE
    description: "Create uses guard-first canonical mutation locking before pinned host construction."
    requirement: STATE-02
    verification:
      - kind: unit
        ref: "cmd/dcontext/mutation_lock_test.go#TestMutatingCommandsFailAtBusyEnvironmentBeforeHostConstruction/create"
        status: pass
    human_judgment: false
  - id: MUTATOR-ACTIVATE
    description: "Activate uses guard-first canonical mutation locking before pinned host construction."
    requirement: STATE-02
    verification:
      - kind: unit
        ref: "cmd/dcontext/mutation_lock_test.go#TestMutatingCommandsFailAtBusyEnvironmentBeforeHostConstruction/activate"
        status: pass
    human_judgment: false
  - id: MUTATOR-DEACTIVATE
    description: "Deactivate uses guard-first canonical mutation locking before pinned host construction."
    requirement: STATE-02
    verification:
      - kind: unit
        ref: "cmd/dcontext/mutation_lock_test.go#TestMutatingCommandsFailAtBusyEnvironmentBeforeHostConstruction/deactivate"
        status: pass
    human_judgment: false
  - id: MUTATOR-REMOVE
    description: "Remove uses guard, validation, canonical locking, and long-lived per-environment ownership."
    requirement: STATE-02
    verification:
      - kind: unit
        ref: "cmd/dcontext/mutation_lock_test.go#TestRemoveBusyLockFailsBeforeHostConstruction"
        status: pass
    human_judgment: false
  - id: GUARD-ORDER
    description: "All mutators guard before path creation, resource/state reads, and host construction; diagnostics redact override values."
    verification:
      - kind: unit
        ref: "cmd/dcontext/mutation_lock_test.go#TestMutatingCommandsGuardBeforePathsOrHost"
        status: pass
    human_judgment: false
  - id: SUBPROCESS-CONTENTION
    description: "A second process acquires global reservation while same-name per-environment lock remains held, then fails fast with exact busy text."
    requirement: STATE-02
    verification:
      - kind: integration
        ref: "internal/registry/lock_test.go#TestAcquireMutationLocksSubprocessReleasesGlobalBeforeEnvironmentLock"
        status: pass
    human_judgment: false
  - id: ABSENT-ROOT
    description: "Absent state and environments roots receive only lock-parent artifacts; busy acquisition creates no environments root or child."
    requirement: STATE-02
    verification:
      - kind: unit
        ref: "cmd/dcontext/mutation_lock_test.go#TestRemoveBusyLockFailsBeforeHostConstruction"
        status: pass
    human_judgment: false
  - id: LIST-LOCK-FREEDOM
    description: "List remains lock-free while a mutation lock is held."
    verification:
      - kind: unit
        ref: "cmd/dcontext/mutation_lock_test.go#TestListDoesNotAcquireMutationLock"
        status: pass
    human_judgment: false
  - id: CHECKPOINT-PROVENANCE
    description: "Human approved github.com/klauspost/compress v1.19.2 provenance before any archive dependency installation."
    verification:
      - kind: other
        ref: "test -f go.mod && go version"
        status: pass
    human_judgment: false

duration: 27 min
completed: 2026-08-14
status: complete
---

# Phase 4 Plan 1: Locking Enforcement Summary

**Fail-fast state-root locking now protects every existing mutator while preserving guard-first ordering and lock-free list reads.**

## Performance

- **Duration:** 27 min
- **Started:** 2026-08-13T23:07:00Z (approximate; executor start timestamp was not persisted)
- **Completed:** 2026-08-13T23:35:15Z
- **Tasks:** 3 of 3
- **Files modified:** 8 production/test files

## Accomplishments

- Replaced blocking global-only enforcement with a short global `TryLock` reservation and sorted, nonblocking per-environment lock set.
- Added exact path/mode, lexical ordering, reverse cleanup, global release, subprocess fail-fast, and absent-root tests.
- Enforced guard → validation/path derivation → mutation locks → pinned host ordering in create, activate, deactivate, and remove; list remains lock-free.

## Task Commits

1. **Task 1: Trace fail-fast locking through remove** - `bd004a1` (feat)
2. **Task 2: Apply canonical locks and guard ordering to existing mutators** - `8844d3d` (feat)
3. **Task 2 correction: enforce lock file permissions** - `3afa8c5` (fix)
4. **Task 3: Approve zstd module provenance before archive implementation** - approved by user; no production commit

**Plan metadata:** final closeout recorded in separate metadata commit.

Metadata commits: `f91f951` (initial checkpoint summary), `573aed9` (closeout), `5ec6b1e` (shared requirement gate), `2ed2ec0` (state metadata repair documentation), `746e9c3` (summary metrics), plus final metadata closeout commit.

## Files Created/Modified

- `internal/registry/lock.go` - global reservation and per-environment lock set.
- `internal/registry/lock_test.go` - API, subprocess, ordering, cleanup, and absent-root coverage.
- `cmd/dcontext/mutation_lock.go` - canonical command adapter and pinned-host seam.
- `cmd/dcontext/mutation_lock_test.go` - command ordering, guard redaction, busy, and list lock-free tests.
- `cmd/dcontext/create.go` - guard-first per-environment locking.
- `cmd/dcontext/activate.go` - guard-first per-environment locking.
- `cmd/dcontext/deactivate.go` - guard-first per-environment locking.
- `cmd/dcontext/remove.go` - guard-first per-environment locking.

## Decisions Made

- Global reservation ends immediately after per-environment locks are acquired, so unrelated environments can proceed during Docker/lifecycle work.
- Lock initialization creates only `~/.dcontext` and `~/.dcontext/locks`; it never creates `~/.dcontext/environments`.
- All mutators share one adapter; list and registry scan paths do not acquire locks.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 2 - Missing Critical] Harden existing lock file permissions**
- **Found during:** Task 2 verification review
- **Issue:** `flock.SetPermissions(0600)` does not repair permissions on an already-existing lock file, leaving a pre-existing global lock potentially more permissive.
- **Fix:** Explicitly `chmod 0600` after each successful lock acquisition and add a regression test.
- **Files modified:** `internal/registry/lock.go`, `internal/registry/lock_test.go`
- **Verification:** `go test ./... -count=1` and `go vet ./...` passed.
- **Committed in:** `3afa8c5`

**2. [Rule 1 - Test bug] Correct unsupported flags in command guard test**
- **Found during:** Task 2 verification
- **Issue:** Test passed `--force` to create, activate, and deactivate, which do not define that flag.
- **Fix:** Use the shared positional command invocation; retain `--force` only for remove tests.
- **Files modified:** `cmd/dcontext/mutation_lock_test.go`
- **Verification:** `go test ./... -count=1` passed.
- **Committed in:** `8844d3d`

---

**Total deviations:** 2 auto-fixed (1 Rule 1, 1 Rule 2). **Impact:** Both fixes were directly required for reliable test coverage and secure lock operation; no scope creep.

## Issues Encountered

- Initial targeted test invocation exposed unsupported `--force` arguments on create/activate/deactivate test commands; tests were corrected to use only remove's existing flag. Full suite then passed.
- Initial `state.advance-plan` could not parse legacy STATE.md because `Current Plan` and `Total Plans in Phase` fields were absent; GSD state handlers restored the canonical plan position before advancing metadata.
- Pre-existing unrelated worktree changes were preserved and not staged.

## Checkpoint Outcome

Task 3 provenance checkpoint approved. No zstd module was installed and Plan 04-02 was not started.

- **Checkpoint:** Approve `github.com/klauspost/compress` v1.19.2 provenance.
- **Review:** https://pkg.go.dev/github.com/klauspost/compress/zstd and https://github.com/klauspost/compress
- **Automated checkpoint verification:** `test -f go.mod && go version` — PASS (`go1.26.1 linux/amd64`).
- **Human approval:** Received from user in continuation request: `github.com/klauspost/compress` v1.19.2 provenance approved.
- **Approved dependency:** `github.com/klauspost/compress` v1.19.2.
- **Shared requirement note:** `requirements.ready-ids` correctly reports STATE-02 blocked by sibling plan 04-04; REQUIREMENTS.md remains pending globally.

## Known Stubs

None in files created or modified by this plan.

## Next Phase Readiness

Tasks 1–2 are committed and verified; provenance gate is approved. Plan 04-02 may now install the approved dependency, but was intentionally not executed in this continuation. STATE-02 remains globally pending until sibling plan 04-04 completes.

## Self-Check: PASSED

- `internal/registry/lock.go`, `internal/registry/lock_test.go`, `cmd/dcontext/mutation_lock.go`, and `cmd/dcontext/mutation_lock_test.go` exist.
- Commits `bd004a1`, `8844d3d`, `3afa8c5`, and `f91f951` exist in git history.
- `go test ./... -count=1` passed.
- `go vet ./...` passed.
- `go test ./internal/registry ./cmd/dcontext -run 'Test.*Lock|Test.*Mutation' -count=1` passed.
- `test -f go.mod && go version` passed.

---
*Phase: 04-export-import-locking*
*Plan: 01*
*Status: complete*
