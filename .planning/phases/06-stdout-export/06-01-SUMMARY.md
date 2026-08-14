---
phase: 06-stdout-export
plan: 01
subsystem: cli-lifecycle
tags: [go, cobra, stdout, stderr, sigpipe]
requires:
  - phase: 05-import-streaming
    provides: streaming archive lifecycle patterns
provides:
  - explicit stdout export command path
  - injectable stdout destination and scoped SIGPIPE handling
affects: [06-02, phase-07]
actuals:
  tokens: 9200
  tasks: 1
  commits: 1
tech-stack:
  added: []
  patterns: [direct io.Writer export, scoped signal.Notify cleanup]
key-files:
  created: []
  modified: [cmd/dcontext/export.go, internal/lifecycle/export.go, internal/lifecycle/lifecycle.go]
key-decisions:
  - "Explicit --stdout selects direct streaming; file export remains unchanged."
  - "Only EPIPE or in-call SIGPIPE with nil pack result is successful."
requirements-completed: [EXP-01, EXP-02, EXP-03]
coverage:
  - id: D1
    description: "Explicit --stdout streams archive bytes through lifecycle writer."
    requirement: EXP-01
    verification:
      - kind: unit
        ref: "go test ./internal/lifecycle/ ./cmd/dcontext/ -count=1"
        status: pass
    human_judgment: false
  - id: D2
    description: "Stdout export routes confirmation to stderr and avoids output files."
    requirement: EXP-02
    verification:
      - kind: unit
        ref: "internal/lifecycle/export_test.go#TestExportToStdoutUsesConfiguredWritersAndNoFile"
        status: pass
    human_judgment: false
  - id: D3
    description: "Broken pipe completion is selective and cleaned up."
    requirement: EXP-03
    verification:
      - kind: unit
        ref: "internal/lifecycle/export_test.go#TestPackWithSIGPIPEClassificationAndCleanup"
        status: pass
    human_judgment: false
duration: 10min
completed: 2026-08-14
status: complete
---

# Phase 6 Plan 1 Summary

**Explicit `--stdout` export now streams archive bytes directly while preserving atomic file export and stderr-only diagnostics.**

## Accomplishments

- Added Cobra `--stdout` flag and lifecycle branch.
- Added `RunOptions.Stdout`, defaulting to `os.Stdout`.
- Added scoped SIGPIPE/EPIPE classification and cleanup.

## Task Commits

1. **End-to-end explicit stdout export path** - `e1e9a45`

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

`make test-all` reached unit tests but `TestAllocatePortAscending` could not bind preoccupied `127.0.0.1:2375`; unrelated host-state blocker remains.

## Next Phase Readiness

Ready for Plan 06-02 test expansion. Full gate requires rerun after port 2375 is available.

## Self-Check: PASSED

- Production files exist.
- Commit `e1e9a45` exists.
- Focused lifecycle and command tests pass.
