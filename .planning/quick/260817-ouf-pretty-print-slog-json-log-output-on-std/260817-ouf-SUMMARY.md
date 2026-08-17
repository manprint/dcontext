---
phase: quick-260817-ouf
plan: 01
subsystem: internal/logging
tags: [slog, json, pretty-print, stderr, formatting]
requires: [quick-260817-oi4]
provides: [pretty-printed slog JSON on stderr]
affects: [cmd/dcontext, internal/logging]
tech-stack:
  added: []
  patterns: [byte-level json.Indent transform, stateless io.Writer wrapper]
key-files:
  created: [internal/logging/pretty.go, internal/logging/pretty_test.go]
  modified: [internal/logging/logging.go, internal/logging/logging_test.go, cmd/dcontext/instrumentation_test.go]
decisions:
  - json.Indent never re-marshals — key order and int64 numeric fidelity preserved (LOG-04)
  - trailing blank line appended after indented record so shell prompt is not glued to JSON
  - non-JSON payloads (cobra usage/errors) pass through byte-identical — no data loss on stderr plane
metrics:
  duration: ~5 min
  completed: 2026-08-17
status: complete
actuals:
  tokens: 1947 # 7789 diff chars / 4, over files actually changed
  tasks: 2
  commits: 2
requirements: [LOG-02, LOG-04, LOG-08]
---

# Quick Task 260817-ouf: Pretty-print slog JSON log output on stderr

## Summary

Pretty-printed slog JSON logs on the stderr plane: 2-space indented multi-line records, each followed by a trailing blank line (`}\n\n`), via a stateless `prettyWriter` in `internal/logging` wired into `New()`. Matches the formatting fix shipped for command output (quick 260817-oi4) while preserving the LOG-04 machine-readable JSON contract, LOG-02 stderr-only routing, and LOG-08 injected-writer testability.

## What Was Built

**Task 1 — `internal/logging/pretty.go` + `pretty_test.go`** (commit `909ed2f`)
- `prettyWriter{ w io.Writer }` — stateless wrapper, no buffer/mutex; stdlib slog delivers each record as one Write call so the wrapper is concurrency-safe.
- `Write`: trims whitespace; empty/whitespace-only payload → returns `len(b)` and writes nothing. Otherwise `json.Indent(&buf, line, "", "  ")` — byte-level transform, never decode/re-marshal, preserving key order and int64 fidelity (`duration_ms` stays int). Appends `\n\n` (record terminator + blank line). Non-JSON payloads (cobra usage text, guard errors) pass through byte-identical. Always returns input length; propagates underlying writer errors.
- TDD RED confirmed (build failure, no `prettyWriter`), then GREEN.

**Task 2 — wire into `New()`** (commit `6289614`)
- `logging.go`: `slog.NewJSONHandler(w, ...)` → `slog.NewJSONHandler(&prettyWriter{w: w}, ...)`. Single change point; `FromContext`, `Resolve`/`ParseLevel`, `Event`, and all callers untouched.
- Test 5 (New + Event integration) added to `pretty_test.go`: indentation, `}\n\n` suffix, `json.Unmarshal` succeeds with full key set (command/operation/environment/result/duration_ms).

## Verification

- `go test ./internal/logging/ -count=1` — green (new pretty tests + pre-existing logging suite).
- `go test ./cmd/dcontext/ -count=1` — green (instrumentation stdout/stderr separation intact).
- `go test ./... -count=1` — all packages green.
- Manual smoke `go run ./cmd/dcontext list --log-level debug` — no stderr records emitted in this environment (no daemon interaction path); format proven by integration tests instead.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 - Blocking] json.Indent emits no trailing newline**
- **Found during:** Task 1 GREEN
- **Issue:** Plan assumed `json.Indent` output ends with `\n`; Go 1.26 `json.Indent` ends with `}`. A single appended `\n` produced `}\n` not the required `}\n\n`.
- **Fix:** Append `"\n\n"` after the indented bytes (record terminator + blank line).
- **Files modified:** `internal/logging/pretty.go`
- **Commit:** `909ed2f`

**2. [Rule 3 - Blocking] Whitespace-only payloads must write nothing**
- **Found during:** Task 1 GREEN
- **Issue:** Plan specified `bytes.TrimRight(b, "\n")`, which leaves `"  \n  \n"` non-empty → json.Indent error → byte pass-through, violating Test 4 ("empty/whitespace-only writes nothing").
- **Fix:** Trim with `bytes.TrimSpace` — still strips the record's trailing `\n`, and whitespace-only payloads return `len(b), nil` without writing.
- **Files modified:** `internal/logging/pretty.go`
- **Commit:** `909ed2f`

**3. [Rule 3 - Blocking] Pre-existing compact-format assertions broke on pretty output**
- **Found during:** Task 2 verification
- **Issue:** `TestDisabledLevelsAndConcurrentIsolation` (`internal/logging/logging_test.go:62`) and both `cmd/dcontext` instrumentation tests asserted compact JSON (`"command":"b"`, `"result":"ok"`); pretty output uses `": "` spacing. Plan demanded these tests stay green — assertions were format-coupled, not behavior-coupled.
- **Fix:** Adapted assertions to `": "` spacing. Isolation/level-filtering/redaction semantics unchanged; stdout byte-purity assertions untouched.
- **Files modified:** `internal/logging/logging_test.go`, `cmd/dcontext/instrumentation_test.go`
- **Commit:** `6289614`

## TDD Gate Compliance

- RED gate: `909ed2f` — `feat(quick-260817-ouf): add pretty writer for slog JSON records` (tests written first, confirmed failing on missing `prettyWriter`, then implementation GREEN).
- GREEN gate: `6289614` — `feat(quick-260817-ouf): pretty-print slog JSON logs with trailing blank line` (wiring + integration test + assertion adaptation).

## Threat Flags

None — no new surface beyond the plan's threat model; mitigations for T-quick-01/02/03 implemented (Unmarshal re-parse tests, pass-through fallback, byte-level Indent, no new deps).

## Known Stubs

None.

## Self-Check: PASSED