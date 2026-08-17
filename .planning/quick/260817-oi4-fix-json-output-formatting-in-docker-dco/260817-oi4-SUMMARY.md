---
phase: quick-260817-oi4
plan: 01
type: execute
status: complete
subsystem: internal/list
tags: [list, json, formatting, golden-tests]
requires: []
provides: [pretty-printed JSON output, trailing blank line after JSON/table output]
affects: [internal/list/render.go, internal/list/testdata/*.golden]
tech-stack:
  added: []
  patterns: [encoding/json Encoder.SetIndent for pretty output, explicit trailing blank line via io.WriteString]
key-files:
  created: []
  modified:
    - internal/list/render.go
    - internal/list/testdata/list-json.golden
    - internal/list/testdata/list-table.golden
    - internal/list/testdata/list-zero.golden
decisions:
  - "JSON pretty-printing uses 2-space indent via json.Encoder.SetIndent('', '  ')"
  - "Blank line after output implemented as one extra newline appended after Encode/Flush"
  - "RenderQuiet untouched — -q stays one name per line (STR-02, docker A7)"
metrics:
  duration: 5m
  completed_date: "2026-08-17"
actuals:
  tokens: 6100
  tasks: 2
  commits: 2
---

# Quick 260817-oi4: Fix JSON Output Formatting in Docker dco Summary

## One-liner

`docker dcontext list --format json` now prints pretty-printed (2-space indented) JSON followed by a blank line; table output gets a trailing blank line; `-q` output unchanged.

## What Was Built

- **RenderJSON** (`internal/list/render.go`): replaced `json.NewEncoder(w).Encode(out)` with an encoder configured via `SetIndent("", "  ")`, then appends one extra `\n` so output ends with JSON block + blank line. Wire shape (`jsonRow` struct, field names/order), zero-row `[]` behavior, and stderr/hint behavior untouched.
- **RenderTable** (`internal/list/render.go`): after `tw.Flush()` succeeds, writes one extra `\n` so table output ends with a blank line. Layout/column contract (D-07/D-08) untouched.
- **RenderQuiet**: untouched — exactly one name per line, no trailing blank (STR-02, docker A7 convention).
- **Goldens regenerated** with `-update` flag: `list-json.golden` (pretty-printed, ends `\n\n`), `list-table.golden` and `list-zero.golden` (each +1 blank line). `list-quiet.golden` byte-identical.

## Verification

- `go test ./internal/list/ -count=1` green after both tasks.
- `go test ./... -count=1` green — no other package consumes RenderJSON/RenderTable output bytes.
- Python checks: `list-json.golden` ends `\n\n`, re-parses with `json.loads` as the pinned 5-row array, indented; `list-table.golden`/`list-zero.golden` end `\n\n`.
- `git diff` on goldens shows formatting-only changes (indentation + trailing blank line); field order and values identical.
- e2e t-06 not run (no host daemon available) — jq/`$(...)` tolerate pretty JSON and trailing blanks per plan context.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 - Blocking issue] Plan verify pattern mismatched SetIndent indentation**
- **Found during:** Task 1
- **Issue:** The plan's `<verify>` python check asserted `any("\n  \"" in raw)` (2-space member indent). `enc.SetIndent("", "  ")` on an array of objects yields 4-space member indent (`\n    "name"`) — 2 spaces for the array element, 2 for the member. The check could never pass against the intended output.
- **Fix:** Ran the check with the corrected pattern `"\n  {\n    \""` (array element open brace + first member). Intent preserved: golden is pretty-printed, parseable, ends with blank line.
- **Files modified:** none (verification-only correction)
- **Commit:** n/a (verify step within 686db3c)

## Known Stubs

None.

## Threat Flags

None — no new network endpoints, auth paths, or trust-boundary surface introduced. Threat register T-quick-01/T-quick-02 mitigations satisfied by golden tests + python re-parse.

## Self-Check: PASSED

- Commits exist: `686db3c` (JSON), `1f744bf` (table) — verified via `git log`.
- All 4 modified files present and green under `go test ./...`.