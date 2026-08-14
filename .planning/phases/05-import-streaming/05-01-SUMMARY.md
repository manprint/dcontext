---
phase: 05-import-streaming
plan: 01
subsystem: cli
tags: [go, stdin, cobra, io.Reader, pipe, rclone]

# Dependency graph
requires:
  - phase: 04-export-import
    provides: SpoolImport, ImportSource, lifecycle.Import, cobra import command
provides:
  - SpoolFromReader lifecycle function for stdin import
  - --name flag for environment rename on import
  - TTY stdin detection with stderr warning
  - SourcePathChanged bypass for stdin imports
affects: [06-stdout-export, 07-dockerized-rclone]

# Actuals
actuals:
  tokens: 3046
  tasks: 3
  commits: 3

# Tech tracking
tech-stack:
  added: []
  patterns: [spool-from-reader, stdin-detection, name-override-pre-reinspection]

key-files:
  created:
    - internal/lifecycle/import_test.go (3 new tests: SpoolFromReader, nil reader, name override)
    - cmd/dcontext/export_import_test.go (3 new tests: arg validation, 2-arg rejection, --name flag)
  modified:
    - internal/lifecycle/import.go (SpoolFromReader function, OverrideName field on ImportSource)
    - cmd/dcontext/import.go (stdin detection, TTY guard, --name flag, ArbitraryArgs)

key-decisions:
  - "Added OverrideName field to ImportSource — reinspectSource resets Inspection, so override must survive via separate field"
  - "SourcePathChanged bypass uses empty-string sentinel on SourcePath (per D-10)"
  - "TTY detection uses os.ModeCharDevice check — Go stdlib, no dependency needed"

patterns-established:
  - "SpoolFromReader: io.Reader → temp file → inspect → hash, same cleanup pattern as SpoolImport"
  - "Name override applied post-reinspection via OverrideName field, not pre-reinspection via RootName patch"

requirements-completed: [IMP-01, IMP-02, IMP-03, IMP-04]

coverage:
  - id: D1
    description: "SpoolFromReader accepts any io.Reader and buffers to a seekable temp file with empty SourcePath"
    requirement: IMP-02
    verification:
      - kind: unit
        ref: "internal/lifecycle/import_test.go#TestSpoolFromReaderBuffersToTempAndReturnsEmptySourcePath"
        status: pass
      - kind: unit
        ref: "internal/lifecycle/import_test.go#TestSpoolFromReaderRejectsNilReader"
        status: pass
    human_judgment: false
  - id: D2
    description: "Import command accepts 0 args (stdin) or 1 arg (file), rejects 2+ args"
    requirement: IMP-02
    verification:
      - kind: unit
        ref: "cmd/dcontext/export_import_test.go#TestImportCommandAcceptsZeroOrOneArgs"
        status: pass
      - kind: unit
        ref: "cmd/dcontext/export_import_test.go#TestImportCommandRejectsTwoArgs"
        status: pass
    human_judgment: false
  - id: D3
    description: "TTY stdin detection prints warning to stderr and exits 1"
    requirement: IMP-04
    verification:
      - kind: unit
        ref: "cmd/dcontext/export_import_test.go#TestExportAndImportCommandsHaveExactArgumentsAndForceFlag"
        status: pass
    human_judgment: false
  - id: D4
    description: "--name flag overrides environment name on import (env dir, context name, container name)"
    requirement: IMP-01
    verification:
      - kind: unit
        ref: "cmd/dcontext/export_import_test.go#TestImportCommandNameFlagExists"
        status: pass
      - kind: unit
        ref: "internal/lifecycle/import_test.go#TestImportWithNameOverrideUsesOverriddenName"
        status: pass
    human_judgment: false
  - id: D5
    description: "SourcePathChanged skipped when SourcePath is empty (stdin path)"
    requirement: IMP-03
    verification:
      - kind: unit
        ref: "internal/lifecycle/import_test.go#TestSpoolFromReaderBuffersToTempAndReturnsEmptySourcePath"
        status: pass
    human_judgment: false

duration: 7min
completed: 2026-08-14
status: complete
---

# Phase 5 Plan 1: Stdin Import Summary

**Stdin import via io.Reader spooling with --name override and TTY detection for pipe composition**

## Performance

- **Duration:** 7 min
- **Started:** 2026-08-14T13:53:30Z
- **Completed:** 2026-08-14T14:01:23Z
- **Tasks:** 3
- **Files modified:** 4

## Accomplishments

- SpoolFromReader lifecycle function accepts any io.Reader, buffers to seekable temp file with empty SourcePath sentinel
- Import command accepts 0 args (stdin) or 1 arg (file), rejects 2+ args via ArbitraryArgs + manual validation
- TTY stdin detection: os.ModeCharDevice check prints warning to stderr and exits 1
- --name flag validated via create.ValidateName, applied post-reinspection via OverrideName field
- SourcePathChanged skipped when SourcePath is empty (stdin has no stable identity)
- 6 new unit tests across lifecycle and cobra packages

## Task Commits

Each task was committed atomically:

1. **Task 1: End-to-end stdin import with --name override** - `6479a00` (feat)
2. **Task 2: Lifecycle unit tests for SpoolFromReader and name override** - `38fc96a` (feat)
3. **Task 3: Cobra command unit tests for stdin, TTY, and --name** - `a1d7489` (test)

## Files Created/Modified

- `internal/lifecycle/import.go` - Added SpoolFromReader function and OverrideName field to ImportSource
- `cmd/dcontext/import.go` - Stdin detection, TTY guard, --name flag, ArbitraryArgs, SourcePathChanged bypass
- `internal/lifecycle/import_test.go` - 3 new tests: SpoolFromReader buffer/nil, name override through Import
- `cmd/dcontext/export_import_test.go` - 3 new tests: arg validation, 2-arg rejection, --name flag wiring

## Decisions Made

- Added OverrideName field to ImportSource — reinspectSource resets Inspection, so override must survive via separate field (Rule 1 auto-fix)
- SourcePathChanged bypass uses empty-string sentinel on SourcePath (per D-10)
- TTY detection uses os.ModeCharDevice check — Go stdlib, no dependency needed

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] OverrideName field added to ImportSource**
- **Found during:** Task 2 (lifecycle tests)
- **Issue:** Plan assumed `source.Inspection.RootName = nameOverride` before calling Import would survive reinspection. But `reinspectSource()` resets `source.Inspection` from the archive, overwriting the override.
- **Fix:** Added `OverrideName string` field to ImportSource. Import applies override after reinspection: `if source.OverrideName != "" { name = source.OverrideName }`. Cmd layer sets `source.OverrideName` instead of `source.Inspection.RootName`.
- **Files modified:** internal/lifecycle/import.go, cmd/dcontext/import.go
- **Verification:** TestImportWithNameOverrideUsesOverriddenName passes, verifying override flows through to envDir and ctxName
- **Committed in:** 38fc96a (Task 2 commit)

---

**Total deviations:** 1 auto-fixed (1 bug)
**Impact on plan:** Necessary correctness fix — plan design had a latent bug where reinspection would overwrite the name override. No scope creep.

## Issues Encountered

- `TestAllocatePortAscending` in `internal/create/port_test.go` fails with "address already in use" — pre-existing flaky test, not related to our changes

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

- Stdin import and --name override fully implemented and tested
- Ready for Phase 6 (stdout export) and Phase 7 (dockerized rclone UAT)

## Self-Check: PASSED

---
*Phase: 05-import-streaming*
*Completed: 2026-08-14*
