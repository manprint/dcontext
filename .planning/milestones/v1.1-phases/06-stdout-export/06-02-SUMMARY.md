---
phase: 06-stdout-export
plan: 02
subsystem: testing
tags: [go, cobra, stdout, stderr, sigpipe, regression]
requires:
  - phase: 06-stdout-export
    provides: explicit stdout export lifecycle path
provides:
  - command metadata regression coverage
  - writer separation and broken-pipe tests
affects: [phase-07]
actuals:
  tokens: 7600
  tasks: 2
  commits: 1
tech-stack:
  added: []
  patterns: [injected writer fakes, synchronous signal test seams]
key-files:
  created: [cmd/dcontext/export_stdout_test.go]
  modified: [cmd/dcontext/export_import_test.go, internal/lifecycle/export_test.go]
key-decisions:
  - "Command tests assert metadata; lifecycle tests own execution behavior without Docker."
requirements-completed: [EXP-01, EXP-02, EXP-03]
coverage:
  - id: D1
    description: "Export command exposes explicit bool --stdout and exact-one-name contract."
    requirement: EXP-01
    verification:
      - kind: unit
        ref: "cmd/dcontext/export_import_test.go#TestExportAndImportCommandsHaveExactArgumentsAndForceFlag"
        status: pass
    human_judgment: false
  - id: D2
    description: "Archive bytes and status diagnostics remain on separate writers."
    requirement: EXP-02
    verification:
      - kind: unit
        ref: "internal/lifecycle/export_test.go#TestExportToStdoutUsesConfiguredWritersAndNoFile"
        status: pass
    human_judgment: false
  - id: D3
    description: "EPIPE, SIGPIPE, stale notifications, and unrelated errors are covered."
    requirement: EXP-03
    verification:
      - kind: unit
        ref: "internal/lifecycle/export_test.go#TestPackWithSIGPIPEClassificationAndCleanup"
        status: pass
    human_judgment: false
duration: 8min
completed: 2026-08-14
status: complete
---

# Phase 6 Plan 2 Summary

**Regression suite locks explicit stdout metadata, byte-pure archive routing, stderr diagnostics, no-file behavior, and selective broken-pipe success.**

## Accomplishments

- Added command-level `--stdout` metadata coverage.
- Added lifecycle writer separation and no-file tests.
- Added synchronous EPIPE/SIGPIPE classification coverage.

## Task Commits

1. **Test export command contract and stream separation** - `6567427`
2. **Test broken-pipe exit semantics and full Phase 6 suite** - `6567427`

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

Full suite remains blocked by pre-existing listener on `127.0.0.1:2375`, causing `internal/create/TestAllocatePortAscending` failure. Focused Phase 6 tests, build, and vet pass.

## Next Phase Readiness

Phase 6 implementation and automated coverage complete. Rerun `make test-all` after clearing port 2375; Phase 7 owns Dockerized rclone UAT.

## Self-Check: PASSED

- Test files exist.
- Commit `6567427` exists.
- Focused command/lifecycle tests pass.
