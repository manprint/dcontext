---
phase: 06-stdout-export
subsystem: cli-lifecycle
tags: [go, cobra, stdout, stderr, sigpipe]
requires: [05-import-streaming]
provides: [stdout-export, pipe-safe-export]
affects: [07-dockerized-rclone-stdin-stdout-uat]
tech-stack:
  added: []
  patterns: [injectable writers, scoped SIGPIPE handling]
key-files:
  created: [cmd/dcontext/export_stdout_test.go]
  modified: [cmd/dcontext/export.go, internal/lifecycle/export.go, internal/lifecycle/lifecycle.go, internal/lifecycle/export_test.go]
decisions:
  - Explicit `--stdout` selects byte-pure streaming; normal export remains timestamped-file based.
  - Only EPIPE or in-call SIGPIPE with successful packing maps to success.
metrics:
  duration: 20min
  completed: 2026-08-15
status: complete
actuals:
  tokens: 16800
  tasks: 4
  commits: 2
---

# Phase 6: Stdout Export Summary

Explicit stdout export streams archive bytes through injectable writers, keeps diagnostics on stderr, preserves file mode, and handles broken pipes selectively.

## Plans

- `06-01`: production stdout lifecycle and SIGPIPE path — `e1e9a45`
- `06-02`: command/lifecycle regression coverage — `6567427`

## Verification

- `go test ./... -count=1` — pass
- `go vet ./...` — pass
- `go build ./cmd/dcontext/` — pass
- `make test-all` — blocked by missing `scripts/uat/run-strict-regression.sh` referenced by Makefile; documented in `06-VERIFICATION.md`.

## Deviations from Plan

None in implementation. Full Make gate remains blocked by repository test-runner mismatch.

## Self-Check: PASSED

Summary, verification report, implementation files, and referenced commits exist.
