---
phase: 11-curated-image-map-resolution-contract
plan: 01
subsystem: domain
tags: [go, curated-images, distribution-reference, validation, docker, ghcr]

# Dependency graph
requires:
  - phase: 10-helper-isolation-and-help-acceptance
    provides: HLP-06 help contract (help must not contact daemon)
provides:
  - Curated name→ref map (unexported, accessor-only) — single source of truth for help/validation/resolution
  - Exact case-sensitive validation contract with choices-listing error (D-33 shape)
  - distribution/reference grammar tests pinning refs as qualified+tagged+non-latest
  - Digest-pin (CIM-08) + import-substitution (CIM-16) policy records locked for Phase 12
affects: [12-create-pipeline-branch-and-cli-surface, 13-custom-image-uat-and-quality-gates]

# Actuals (#2632) — pairs with the plan's `estimate` (estimateTokens = chars/4 over realized diff)
actuals:
  tokens: 1548    # chars/4 over the realized diff (6192 inserted chars across 2 commits)
  tasks: 2        # tasks completed
  commits: 2      # commits made

# Tech tracking
tech-stack:
  added: [github.com/distribution/reference v0.6.0 (promoted indirect→direct, test-only use; go.sum unchanged)]
  patterns: [accessor-only unexported map (single source of truth), exact case-sensitive validation with choices-listing error]

key-files:
  created: [internal/create/custom.go, internal/create/custom_test.go]
  modified: [go.mod]

key-decisions:
  - "D-42: unexported curatedImages map as single source of truth — accessors only, no exported mutable data"
  - "D-43: two sorted entries; non-empty + unique + sorted tests pin the list"
  - "D-45: exact case-sensitive match; error lists every valid choice derived from CustomImageNames() (can't drift)"
  - "D-40/D-44/D-46..D-48 + CIM-08/CIM-16: versioned-tag 1.0.3 pin, digest-pin + import-substitution policies recorded as Policy Records in PLAN for Phase 12"

patterns-established:
  - "Pattern 1: Accessor-only map — unexported package var + three pure exported accessors; mutation impossible outside package"
  - "Validation error derives from the map via CustomImageNames() — error text can never drift from the source of truth"

requirements-completed: [CIM-02, CIM-03, CIM-08, CIM-16, CIM-17]

# Coverage (#1602) — per-deliverable traceability for verify-work routing
coverage:
  - id: D1
    description: "Curated name→ref map as unexported code constant with accessor-only surface (CIM-02): CustomImageRef exact lookup, CustomImageNames sorted fresh slice, non-empty/sorted/unique/resolution invariants"
    requirement: CIM-02
    verification:
      - kind: unit
        ref: "internal/create/custom_test.go#TestCustomImageNamesNonEmpty"
        status: pass
      - kind: unit
        ref: "internal/create/custom_test.go#TestCustomImageNamesSorted"
        status: pass
      - kind: unit
        ref: "internal/create/custom_test.go#TestCustomImageNamesUnique"
        status: pass
      - kind: unit
        ref: "internal/create/custom_test.go#TestCustomImageRefResolvesAllNames"
        status: pass
    human_judgment: false
  - id: D2
    description: "Exact case-sensitive validation contract (CIM-03): ValidateCustomImage nil on exact match, hard error listing every valid choice from the map on unknown/case-mismatched names"
    requirement: CIM-03
    verification:
      - kind: unit
        ref: "internal/create/custom_test.go#TestValidateCustomImageValid"
        status: pass
      - kind: unit
        ref: "internal/create/custom_test.go#TestValidateCustomImageUnknownListsChoices"
        status: pass
      - kind: unit
        ref: "internal/create/custom_test.go#TestValidateCustomImageCaseSensitive"
        status: pass
    human_judgment: false
  - id: D3
    description: "Digest-pin ref grammar (CIM-08): both curated refs pinned to versioned tag 1.0.3 (never latest), parse with distribution/reference, fully qualified on ghcr.io, explicitly tagged"
    requirement: CIM-08
    verification:
      - kind: unit
        ref: "internal/create/custom_test.go#TestCuratedRefsGrammar"
        status: pass
    human_judgment: false
  - id: D4
    description: "Policy records locked for Phase 12 (CIM-16 import-substitution; digest-pin post-pull capture rule): additive omitempty Image field, import by recorded ref with legacy fallback, fail-closed RepoDigests capture"
    requirement: CIM-16
    verification:
      - kind: other
        ref: "11-01-PLAN.md ## Policy Records + custom.go doc comment"
        status: pass
    human_judgment: true
    rationale: "Policy records are documentation, not executable assertions — the adequacy of the digest-pin/import-substitution rules is judged at Phase 12 implementation and the end-of-phase human check"
  - id: D5
    description: "go.mod direct-block promotion of github.com/distribution/reference v0.6.0 with zero go.sum change and idempotent tidy"
    verification:
      - kind: other
        ref: "go mod tidy && git diff go.sum (empty) && grep distribution/reference go.mod (direct block line 6)"
        status: pass
    human_judgment: false

# Metrics
duration: 12 min
completed: 2026-08-17
status: complete
---

# Phase 11: Curated Image Map and Resolution Contract Summary

**Curated image map + exact case-sensitive validation contract in `internal/create` (accessor-only, single source of truth), pinned by 8 unit tests including distribution/reference ref grammar, with go.mod direct promotion of v0.6.0 and locked digest-pin/import-substitution policy records for Phase 12**

## Performance

- **Duration:** 12 min
- **Started:** 2026-08-17T19:08:23Z
- **Completed:** 2026-08-17T19:20:00Z
- **Tasks:** 2
- **Files modified:** 3

## Accomplishments
- `internal/create/custom.go` — unexported `curatedImages` map (2 entries pinned to `ghcr.io/manprint/*:1.0.3`, never `latest`) + three pure accessors (`CustomImageRef`, `CustomImageNames`, `ValidateCustomImage`); stdlib imports only (fmt/sort/strings); no runtime `distribution/reference` use
- 8 unit tests in `internal/create/custom_test.go` — 7 stdlib contract/invariant tests (non-empty, sorted, unique, resolution round-trip, valid names, choices-listing error, case-sensitivity) + `TestCuratedRefsGrammar` (ParseNormalizedNamed, Domain==ghcr.io, NamedTagged, Tag()!=latest)
- go.mod: `github.com/distribution/reference v0.6.0` promoted indirect→direct (line 6); go.sum byte-identical; `go mod tidy` idempotent
- Policy Records (digest-pin CIM-08, import-substitution CIM-16) locked in PLAN.md + custom.go doc comment for Phase 12 — import-substitution, digest capture, and default-path changes explicitly deferred
- No production code outside `internal/create/custom.go` touched — `create.go`, `env.go`, `import.go`, `cmd/dcontext` untouched (verified: diff shows exactly custom.go, custom_test.go, go.mod)

## Task Commits

Each task was committed atomically:

1. **Task 1: Curated map + accessor/validation contract in internal/create/custom.go with invariant tests** - `78fc5a4` (feat)
2. **Task 2: Ref-grammar test with distribution/reference and go.mod direct promotion** - `c771cac` (test)

**Plan metadata:** pending final docs commit

## Files Created/Modified
- `internal/create/custom.go` - NEW: unexported `curatedImages` map (2 entries, tag pin 1.0.3), `CustomImageRef` (exact case-sensitive lookup), `CustomImageNames` (sorted fresh slice), `ValidateCustomImage` (D-33 error shape listing choices from the map)
- `internal/create/custom_test.go` - NEW: 8 same-package tests — map invariants (CIM-02), validation contract (CIM-03), ref grammar (CIM-08)
- `go.mod` - MODIFIED: `github.com/distribution/reference v0.6.0` moved from indirect block (line 27) to direct require block (line 6); go.sum unchanged

## Decisions Made
- Plan implemented exactly as specified; no new decisions beyond the locked CONTEXT decisions the plan already encoded (D-42, D-43, D-45, D-40 as code; D-36..D-48 as Policy Records)

## Deviations from Plan

None - plan executed exactly as written.

## Verification Results

| Check | Result |
|-------|--------|
| `go test ./internal/create/...` (8 Phase 11 tests) | PASS |
| `go vet ./internal/create/...` | PASS |
| `go build ./...` | PASS |
| `go test ./...` (full suite, all packages) | PASS |
| `go mod tidy` idempotent (2nd run: no further diff) | PASS |
| `git diff go.sum` empty | PASS |
| `grep -n "distribution/reference" go.mod` → line 6, direct block, no `// indirect` | PASS |
| `grep -c "latest" internal/create/custom.go` → 1 | NOTE |
| Default-path safety: `git diff --name-only` = custom.go, custom_test.go, go.mod | PASS |

**Note on the `latest` grep gate:** the plan's negative gate expects 0 occurrences, but the plan's own Task 1 action mandates the doc comment state "never `latest`" (CIM-08 digest-pin rationale, planner-discipline-allow). The single occurrence is that prose mention in the doc comment — no ref/tag value in code contains `latest` (verified: map values end `:1.0.3`; `TestCuratedRefsGrammar` fatals on any `latest` tag). This is a plan-internal ambiguity, not an implementation deviation.

**Note on Task 2 tdd flag:** the task carries `tdd="true"`, but executor config `tdd_mode=false` and the plan structures Task 2 as one atomic step (extend test + tidy + verify). RED phase is inapplicable — the grammar test cannot fail-first since the refs it asserts are already valid compile-time constants. Executed as a single `test(...)` commit per plan action block.

## Issues Encountered
- Acceptance-check probe via `/tmp` `go run` rejected — Go forbids importing `internal/` packages from outside the module tree. Resolved by running an ephemeral same-package test (`zz_ac_check_test.go`, removed after pass). Not a code issue.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness
- Phase 12 (`12-create-pipeline-branch-and-cli-surface`) can consume: `CustomImageRef` for the custom resolution path, `CustomImageNames` for flag usage/help (HLP-06 static), `ValidateCustomImage` for cmd pre-check + `create.Run` re-validation (D-31 dual placement)
- Policy records (digest-pin post-pull RepoDigests capture with fail-closed rollback; additive omitempty `Image` field + import by recorded ref with legacy fallback) ready to implement without re-litigation
- No blockers; full suite green

## Self-Check: PASSED

Verified on disk: `internal/create/custom.go`, `internal/create/custom_test.go`, `11-01-SUMMARY.md` all present. Verified in git history: `78fc5a4` (Task 1 feat), `c771cac` (Task 2 test). All plan verification commands pass. No stubs, skipped tests, or unrun verifies — no WINDOWS.md entries appended. No new threat surface beyond the plan's threat model (pure accessor functions, no network/auth/file/schema surface).