---
phase: 04-export-import-locking
plan: 03
subsystem: lifecycle
tags: [go, export, import, rollback, docker, cobra, security]

requires:
  - phase: 04-export-import-locking
    provides: sorted nonblocking mutation locks, streaming PAX/zstd archive engine, immutable helper extraction
provides:
  - guarded stopped/non-current export with durable temp/fsync/rename archive commit
  - descriptor-backed immutable import spool with repeated archive identity validation
  - image tag/digest/availability preflight and ownership-aware normal/force rollback journals
  - current-context-safe force replacement and registered Cobra export/import commands
affects: [04-04 automated UAT, STATE-02, lifecycle verification]

actuals:
  tokens: 14215
  tasks: 3
  commits: 10

tech-stack:
  added: []
  patterns:
    - lifecycle dependency seams for archive, Docker image, container, context, and state operations
    - immutable descriptor spool used for every import validation and extraction pass
    - ownership journal removes only resources created by current import attempt

key-files:
  created:
    - internal/lifecycle/export.go
    - internal/lifecycle/export_test.go
    - internal/lifecycle/import.go
    - internal/lifecycle/import_test.go
    - cmd/dcontext/export.go
    - cmd/dcontext/import.go
    - cmd/dcontext/export_import_test.go
  modified:
    - internal/lifecycle/lifecycle.go
    - internal/dockerops/dockerops.go
    - cmd/dcontext/activate.go
    - cmd/dcontext/root.go

key-decisions:
  - "Guard, validate, and revalidate export state before creating output; Pack receives and rechecks source identity."
  - "Import copies regular seekable input to a private spool and never trusts the mutable archive pathname after inspection."
  - "Force import switches away from the target current context before old resource teardown and restores it on rollback."

patterns-established:
  - "Preflight archived image tag, digest, and local availability before any old resource or filesystem replacement mutation."
  - "Rollback reports original failure separately from rollback and cleanup failures and tracks newly owned resources."

requirements-completed: [LIFE-06, LIFE-07, SEC-04, STATE-02]

coverage:
  - id: GUARD-ORDER
    description: "Export/import call the four-variable lifecycle guard before archive, state, path, host, or mutation work and redact configured values."
    requirement: SEC-04
    verification:
      - kind: unit
        ref: "internal/lifecycle/export_test.go#TestExportGuardAndValidationRunBeforeOutput; internal/lifecycle/import_test.go#TestImportGuardPrecedesArchiveRead; cmd/dcontext/export_import_test.go#TestExportImportCommandsGuardWithoutLeakingOverrideValues"
        status: pass
    human_judgment: false
  - id: EXPORT-VALIDATION-COMMIT
    description: "Stopped/non-current export validates schema/name/source identity at locked checkpoints and durably commits one UTC-named archive through temp sync and rename."
    requirement: LIFE-06
    verification:
      - kind: unit
        ref: "internal/lifecycle/export_test.go#TestExportRejectsRunningAndCurrentWithoutTemporaryOutput; internal/lifecycle/export_test.go#TestExportChangedSourceImmediatelyBeforePackLeavesNoArchive"
        status: pass
      - kind: other
        ref: "go test ./internal/lifecycle -run 'TestExport|TestGuard' -count=1"
        status: pass
    human_judgment: false
  - id: IMPORT-IDENTITY
    description: "Regular-file import binds validation to descriptor, size/time/device/inode, SHA-256, and immutable spool bytes across lock boundaries."
    requirement: SEC-04
    verification:
      - kind: unit
        ref: "internal/lifecycle/import_test.go#TestSpoolImportRejectsNonRegularAndBindsImmutableBytes; internal/lifecycle/import_test.go#TestSourcePathReplacementDoesNotChangeSpoolBytes"
        status: pass
    human_judgment: false
  - id: IMPORT-NORMAL
    description: "Normal import rejects collisions before staging, extracts beside target, creates context/container, waits readiness, writes state, and rolls back new resources on failure."
    requirement: LIFE-07
    verification:
      - kind: unit
        ref: "internal/lifecycle/import_test.go#TestImportNormalCollisionDoesNotExtractOrMutate; internal/lifecycle/import_test.go#TestImportNormalStagesAndRollsBackOwnedResources"
        status: pass
    human_judgment: false
  - id: IMAGE-PREFLIGHT
    description: "Import verifies archived image tag, digest, local availability, and pull ownership before lifecycle replacement."
    requirement: SEC-04
    verification:
      - kind: unit
        ref: "internal/lifecycle/import_test.go#TestImportImageMismatchLeavesOldResourcesUntouched"
        status: pass
    human_judgment: false
  - id: FORCE-JOURNAL
    description: "Force import journals old filesystem/resources, switches away from current target context, performs same-filesystem replacement, and recreates prior state on rollback."
    requirement: LIFE-07
    verification:
      - kind: unit
        ref: "internal/lifecycle/import_test.go#TestForceImportSwitchesAwayBeforeOldRemoval"
        status: pass
      - kind: other
        ref: "go test ./internal/lifecycle -run 'TestImport|Test.*Rollback|Test.*CurrentContext|Test.*Image' -count=1"
        status: pass
    human_judgment: false
  - id: COMMAND-WIRING
    description: "Cobra export/import commands enforce exact arguments, regular-file input, explicit force/-f, guard ordering, lock acquisition, pinned host construction, and root registration."
    requirement: STATE-02
    verification:
      - kind: unit
        ref: "cmd/dcontext/export_import_test.go#TestExportAndImportCommandsHaveExactArgumentsAndForceFlag; cmd/dcontext/export_import_test.go#TestImportCommandRejectsDirectoriesBeforeHostConstruction; cmd/dcontext/export_import_test.go#TestExportImportCommandsRegisterOnRoot"
        status: pass
      - kind: other
        ref: "go test ./cmd/dcontext ./internal/lifecycle -count=1"
        status: pass
    human_judgment: false
  - id: FULL-QUALITY-GATES
    description: "Production and prior behavior remain green under full Go tests, vet, build, and available host-clean UAT."
    verification:
      - kind: other
        ref: "go test ./... -count=1; go vet ./...; go build ./...; bash scripts/uat/run.sh"
        status: pass
    human_judgment: false

duration: 1h 35m
completed: 2026-08-14
status: complete
---

# Phase 4 Plan 3: Validated Import and Rollback Summary

**Guarded export and descriptor-stable import now protect archive identity, image provenance, current Docker context, and recoverability through normal and forced replacement.**

## Performance

- **Duration:** approximately 1h 35m
- **Completed:** 2026-08-14
- **Tasks:** 3 of 3
- **Files modified:** 11 planned production/test files

## Accomplishments

- Added stopped/non-current export validation, source revalidation, streaming helper packing, durable temporary output, fsync, atomic rename, and cleanup.
- Added regular-file import spooling, SHA-256 and descriptor identity checks, repeated locked validation, sibling staging, collision refusal, and pinned image preflight.
- Added ownership-aware normal and force journals covering context/container/image/filesystem rollback, current-context switch-away/restoration, and distinct rollback errors.
- Registered `export <name>` and `import <file> --force/-f` with guard-first lock-aware command adapters and tests.
- Preserved prior create behavior, including d6e88e5 port reservation fix; no Plan 04-04 files or UAT scenarios were executed.

## Task Commits

1. **Task 1: Trace guarded export and normal file import** - `39c8470` (feat)
2. **Task 2: Complete force replacement journal and rollback** - `23731cb` (feat)
3. **Task 3: Wire file-only export/import commands and force flag** - `87136bd` (feat)

Additional direct corrections and coverage commits:

- `415a894` - preserve archive identity and rollback ownership
- `17e478c` - recheck archive pathname identity after lock acquisition
- `245a50c` - restore prior context from journaled state
- `680b8f4` - clean pulled image on pre-commit failure
- `2fee341` - recover old container across force faults
- `f73dd62` - cover forced current-context switch
- `ec3fb2b` - retain image ownership through import rollback

## Files Created/Modified

- `internal/lifecycle/export.go` - guarded validation and durable archive commit.
- `internal/lifecycle/import.go` - immutable spool, image preflight, staging, normal import, force journal, and rollback.
- `internal/lifecycle/lifecycle.go` - narrow injectable archive/image/container/context seams.
- `internal/lifecycle/export_test.go` - guard, precondition, source-race, and no-output tests.
- `internal/lifecycle/import_test.go` - file identity, normal rollback, image, context, and force tests.
- `internal/dockerops/dockerops.go` - pinned image identity, availability/removal, snapshot, and stopped-container creation operations.
- `cmd/dcontext/export.go`, `cmd/dcontext/import.go` - guarded lock-held Cobra commands.
- `cmd/dcontext/activate.go`, `cmd/dcontext/root.go` - context create adapter and command registration.
- `cmd/dcontext/export_import_test.go` - command contract and guard tests.

## Decisions Made

- Keep the archive pathname untrusted after initial open; use the immutable spool descriptor for all later reads and helper extraction.
- Treat local matching images as pre-existing and remove only images pulled by the current attempt during rollback.
- Recreate stopped old containers without starting them; wait-ready applies when journal state recorded a running container.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 - Blocking] Added missing lifecycle seams and Docker image/container APIs**
- **Found during:** Task 1/Task 2 implementation
- **Issue:** Existing interfaces had no archive pack/extract, image identity, image availability, or exact container snapshot operations required by the plan.
- **Fix:** Added narrow injectable interfaces and pinned Host methods without changing ambient-client behavior.
- **Files modified:** `internal/lifecycle/lifecycle.go`, `internal/dockerops/dockerops.go`
- **Verification:** full Go tests, vet, and build passed.
- **Committed in:** `23731cb`, `415a894`

**2. [Rule 1 - Bug] Corrected validation/output ordering and force rollback stages**
- **Found during:** focused export/import tests
- **Issue:** Output directory creation could occur before final source validation; force rollback needed distinct stop/remove/swap states and old-context restoration.
- **Fix:** Moved final validation before output creation and expanded journal stage tracking.
- **Files modified:** `internal/lifecycle/export.go`, `internal/lifecycle/import.go`, `internal/lifecycle/export_test.go`, `internal/lifecycle/import_test.go`
- **Verification:** targeted lifecycle tests and full suite passed.
- **Committed in:** `39c8470`, `2fee341`, `f73dd62`

**3. [Rule 2 - Missing Critical] Added cleanup for pulled-image ownership and immutable archive pathname replacement**
- **Found during:** rollback and command-boundary review
- **Issue:** Newly pulled images could survive pre-commit failure, and the original archive pathname needed an explicit post-lock identity check.
- **Fix:** Carried image ownership into journals and added descriptor/path identity comparison before host construction.
- **Files modified:** `internal/lifecycle/import.go`, `cmd/dcontext/import.go`, `internal/lifecycle/import_test.go`
- **Verification:** targeted tests, full Go suite, vet, build, and UAT passed.
- **Committed in:** `680b8f4`, `17e478c`, `ec3fb2b`

**Total deviations:** 3 auto-fixed categories. **Impact:** Required correctness/security behavior; no architectural scope beyond interfaces explicitly requested by the plan.

## TDD Gate Compliance

Task behavior tests and implementations were committed atomically per task rather than as separate RED/GREEN commits. Tests fail under injected faults and pass after implementation; no behavior was skipped. Plan frontmatter is `type: execute`, so plan-level TDD mode was not active.

## Issues Encountered

- Existing UAT suite currently covers t-01 through t-21 only; t-22 through t-26 remain Plan 04-04 scope and were intentionally not executed.
- Initial full verification exceeded the default shell timeout; rerun with extended timeout passed.
- Pre-existing `.opencode/` and `.planning/` working-tree changes were preserved and not staged.

## User Setup Required

None.

## Known Stubs

None in files created or modified by this plan.

## Next Phase Readiness

- Plan 04-04 can add end-to-end export/import scenarios against the implemented lifecycle seams and verify host-clean rollback residue.
- Existing d6e88e5 create port-reservation behavior remains intact.

## Self-Check: PASSED

- All 11 planned production/test files exist.
- Task commits `39c8470`, `23731cb`, `87136bd`, `415a894`, `17e478c`, `245a50c`, `680b8f4`, `2fee341`, `f73dd62`, and `ec3fb2b` exist.
- `go test ./... -count=1` passed.
- `go vet ./...` passed.
- `go build ./...` passed.
- `bash scripts/uat/run.sh` passed with host-clean verification.

---
*Phase: 04-export-import-locking*
*Plan: 03*
*Status: complete*
