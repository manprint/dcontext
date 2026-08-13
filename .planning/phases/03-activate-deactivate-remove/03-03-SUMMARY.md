---
phase: 03-activate-deactivate-remove
plan: 03
subsystem: lifecycle
tags: [docker, lifecycle, remove, confirmation, cobra, uat]

# Dependency graph
requires:
  - phase: 03-activate-deactivate-remove
    provides: guarded remove orchestration, ordered teardown, force recovery, and UAT harness
provides:
  - fail-closed normal remove confirmation contract
  - unit and end-to-end regression coverage for confirmation, EOF, and force bypass
  - updated Phase 3 UAT record ready for re-verification
affects: [phase-3-verification, LIFE-05]

# Actuals (#2632)
actuals:
  tokens: 3338
  tasks: 3
  commits: 6

# Tech tracking
tech-stack:
  added: []
  patterns:
    - Consumer-provided name-aware lifecycle confirmation callback with fail-closed zero value
    - stderr-only prompt and exact affirmative token parsing
    - Self-cleaning UAT coverage for negative, EOF, confirmed, and force removal paths

key-files:
  created:
    - cmd/dcontext/remove_test.go
    - scripts/uat/t-21-remove-confirmation.sh
    - .planning/phases/03-activate-deactivate-remove/03-03-SUMMARY.md
  modified:
    - cmd/dcontext/remove.go
    - internal/lifecycle/lifecycle.go
    - internal/lifecycle/remove.go
    - internal/lifecycle/remove_test.go
    - .planning/phases/03-activate-deactivate-remove/03-UAT.md

key-decisions:
  - "Normal removal confirms immediately after read-only validation and active-state blocking, before stop, container removal, context changes, data cleanup, or state writes."
  - "The zero-value lifecycle confirmation callback fails closed; --force skips callback invocation and preserves existing teardown/recovery behavior."

patterns-established:
  - "Prompt exactly `Remove environment '<name>'? [y/N] ` on stderr; accept only trimmed case-insensitive y or yes."
  - "Return exact cancellation text `remove cancelled: confirmation required; answer 'yes' or use --force` for negative, invalid, blank, or EOF input."

requirements-completed: [LIFE-05]
gap_closure: true
gap_ids: [remove-confirmation-contract]
human_judgment: false

coverage:
  - id: D7
    description: "Normal remove requires explicit stderr confirmation, fails closed without mutation for rejected/EOF input, completes on y/yes, and force bypasses stdin."
    requirement: LIFE-05
    verification:
      - kind: unit
        ref: "cmd/dcontext/remove_test.go#TestConfirmRemoveTokens"
        status: pass
      - kind: unit
        ref: "cmd/dcontext/remove_test.go#TestConfirmRemoveWritesOnlyToStderr"
        status: pass
      - kind: unit
        ref: "internal/lifecycle/remove_test.go#TestRemoveRequiresConfirmationBeforeMutation"
        status: pass
      - kind: unit
        ref: "internal/lifecycle/remove_test.go#TestRemoveForceSkipsConfirmationCallback"
        status: pass
      - kind: e2e
        ref: "scripts/uat/t-21-remove-confirmation.sh"
        status: pass
      - kind: unit
        ref: "go build ./..."
        status: pass
      - kind: unit
        ref: "go vet ./..."
        status: pass
      - kind: unit
        ref: "go test ./... -count=1"
        status: pass
      - kind: e2e
        ref: "scripts/uat/run.sh"
        status: pass
      - kind: e2e
        ref: "make test-all"
        status: pass
    human_judgment: false

# Metrics
duration: 8min
completed: 2026-08-13
status: complete
---

# Phase 03 Plan 03: Remove Confirmation Contract Summary

**Fail-closed normal `remove` confirmation with stderr-only parsing, mutation-safety tests, and t-21 end-to-end coverage while preserving `--force` teardown semantics.**

## Performance

- **Duration:** 8 min
- **Started:** 2026-08-13T19:36:57Z
- **Completed:** 2026-08-13T19:44:37Z
- **Tasks:** 3
- **Files modified:** 8 plan deliverable files

## Accomplishments

- Added `RunOptions.Confirm` and lifecycle fail-closed default. Normal remove invokes confirmation only after guard, name/state read, and active-state checks, before first destructive operation. Force bypasses callback entirely.
- Wired Cobra stdin/stderr confirmation: exact prompt, trimmed case-insensitive `y`/`yes`, exact cancellation error, no stdout contamination.
- Added unit coverage for accepted/rejected/EOF tokens, stderr prompt stream, no-mutation refusal, confirmed teardown fixtures, and force callback bypass.
- Added `t-21-remove-confirmation.sh` covering negative, EOF, affirmative, and closed-stdin force removal; updated UAT totals and evidence.

## Task Commits

Each task was committed atomically:

1. **Task 1: Wire fail-closed normal remove confirmation through CLI and lifecycle** - `aa7736f` (feat)
2. **Task 2: Add end-to-end confirmation and non-interactive regression scenario** - `1bbdaef` (test)
3. **Task 3: Record gap-closure UAT, summary, and verification gates** - `74f9995` (docs; UAT record)

**Plan metadata:** `175f37a`, `739d2be`, and final summary correction commit.

## Files Created/Modified

- `internal/lifecycle/lifecycle.go` - typed confirmation seam, exact fail-closed error, zero-value callback default.
- `internal/lifecycle/remove.go` - confirmation gate before teardown; force path unchanged.
- `internal/lifecycle/remove_test.go` - no-mutation and force-bypass lifecycle regressions.
- `cmd/dcontext/remove.go` - stdin reader and stderr prompt/parser wiring.
- `cmd/dcontext/remove_test.go` - token, EOF, stream, and exact-error contract tests.
- `scripts/uat/t-21-remove-confirmation.sh` - automated Docker confirmation contract and host-clean scenario.
- `.planning/phases/03-activate-deactivate-remove/03-UAT.md` - D7 test record and suite counts through t-21.

## Verification Results

- `go test ./cmd/dcontext ./internal/lifecycle -count=1 -v` — PASS.
- `bash scripts/uat/t-21-remove-confirmation.sh` — PASS.
- `go build ./...` — PASS.
- `go vet ./...` — PASS.
- `go test ./... -count=1` — PASS.
- `bash scripts/uat/run.sh` — PASS: unit suite, t-01 through t-21, `ALL PASS`, host-clean.
- `make test-all` — PASS: Go tests, full UAT with `ALL PASS` and host-clean, vet.

Existing D-36/D-37/D-38/D-39/D-40 behavior remains covered by prior Phase 3 summaries; this gap closure adds only normal remove confirmation coverage. `03-VERIFICATION.md` was not modified and remains for phase re-verification.

## Decisions Made

- Confirmation belongs in lifecycle consumer options so direct callers cannot silently delete: missing callback returns exact cancellation error.
- Force remains explicit and non-interactive, retaining active/broken-state guards and teardown ordering.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 - Blocking] Rebuilt plugin before live UAT**
- **Found during:** Task 2
- **Issue:** First direct `t-21` invocation used stale `docker-dcontext` binary and failed before exercising new behavior.
- **Fix:** Ran `make build` before rerunning UAT; no source change required.
- **Files modified:** None.
- **Verification:** `bash scripts/uat/t-21-remove-confirmation.sh` passed; full UAT and `make test-all` passed.
- **Committed in:** `1bbdaef` task verification.

---

**Total deviations:** 1 auto-fixed (Rule 3 verification prerequisite). **Impact:** No scope change; live UAT ran against current production binary.

## Issues Encountered

- Repository started with pre-existing modified/untracked GSD runtime artifacts and `.opencode/gsd-core/workflows/verify-work.md`; left untouched and excluded from task commits.
- `.planning/WINDOWS.md` was absent, so no broken-windows entry was appended. No stubs, skipped tests, or unrun verification remained.

## Authentication Gates

None.

## Known Stubs

None.

## Threat Flags

| Flag | File | Description |
|------|------|-------------|
| threat_flag: confirmation-tampering | `cmd/dcontext/remove.go` | Untrusted stdin controls destructive removal; parser restricts acceptance to trimmed case-insensitive `y`/`yes` and fails closed before lifecycle mutation. |
| threat_flag: force-bypass | `internal/lifecycle/remove.go` | Explicit `--force` bypasses confirmation while retaining guard, active-state, and existing teardown/recovery semantics. |

## Next Phase Readiness

- Gap `remove-confirmation-contract` has automated unit and UAT evidence.
- Ready for phase re-verification; do not hand-edit `03-VERIFICATION.md`.

## Self-Check: PASSED

- Created files `cmd/dcontext/remove_test.go`, `scripts/uat/t-21-remove-confirmation.sh`, and this SUMMARY exist.
- Task commits `aa7736f`, `1bbdaef`, and `74f9995`, plus metadata commits `175f37a` and `739d2be`, exist in history.
- `03-VERIFICATION.md` unchanged by this plan.
- Targeted tests, build, vet, full Go tests, t-21, full UAT, and `make test-all` passed.

---
*Phase: 03-activate-deactivate-remove*
*Completed: 2026-08-13*
