---
phase: 12-create-pipeline-branch-and-cli-surface
plan: 01
subsystem: create-pipeline
tags: [docker, custom-image, env-schema, registry, digest, cobra-flag-surface-pending]

# Dependency graph
requires:
  - phase: 11-curated-image-map-resolution-contract
    provides: curatedImages map, CustomImageRef/ValidateCustomImage/CustomImageNames accessors
provides:
  - custom-image branch through create.Run (exclusive custom XOR default path)
  - post-pull RepoDigests digest capture with fail-closed rollback (D-49/D-41)
  - env.json Env.Image additive omitempty field (D-53)
  - non-blocking version-mismatch warning, fails-safe on unreadable host (D-51/D-52)
  - Run top-of-function CustomImage re-validation before ValidateName (D-56/D-57)
affects: [12-create-pipeline-branch-and-cli-surface (plan 12-02: import honoring, CLI flag, help)]

actuals:
  tokens: 4420 # chars/4 over realized diff (17,683 diff chars)
  tasks: 2
  commits: 2

tech-stack:
  added: []
  patterns:
    - "exclusive branch (custom XOR default) at step 3/6/11 — default path byte-identical (D-50)"
    - "post-pull digest capture via PullImageState + repoDigestOf (strings.Cut at @) with fail-closed rollback (D-49/D-41)"
    - "immediate digest-persisting WriteEnv while still 'creating' (D-28/D-41 crash-window resolution)"
    - "best-effort host read at step 11 with err==nil guard — warning omit + proceed (D-52)"

key-files:
  created: []
  modified:
    - internal/registry/env.go — Env.Image field (additive omitempty, D-53)
    - internal/create/create.go — RunOptions.CustomImage, HostOps.PullImageState, step-3/5/6/11 branches, repoDigestOf
    - internal/create/create_test.go — fakeHost.PullImageState + 6 new tests

key-decisions:
  - "D-49/D-50: custom path captures digest POST-pull from RepoDigests via PullImageState; default keeps pre-pull DistributionInspect digest byte-identical"
  - "D-51/D-52: warning preserved on custom path; host-version read failure omits warning and proceeds (never aborts)"
  - "D-53: env.Image stores the full curated ref, written on custom path only"
  - "D-56/D-57: Run re-validates CustomImage at top, before ValidateName and before any daemon event"

patterns-established:
  - "Pattern 1: compile-enforced HostOps seam addition (PullImageState) — direct interface method, not type assertion"
  - "Pattern 3: post-pull digest capture with fail-closed — repoDigestOf ok=false → rollback before any container mutation"
  - "Pattern 4: unified step-11 warning block — recordedVersion=envVersion first; default overrides with tag"

requirements-completed: [CIM-04, CIM-05, CIM-06, CIM-07, CIM-10, CIM-11, CIM-14, CIM-15, CIM-17]

coverage:
  - id: D1
    description: "Custom-image create path end-to-end: pure ref resolution (no daemon), PullImageState pull of full curated ref, post-pull digest persisted while creating, Image + actual env version in env.json, success line on stderr"
    requirement: CIM-04
    verification:
      - kind: unit
        ref: "internal/create/create_test.go#TestRunCustomImageSuccess"
        status: pass
    human_judgment: false
  - id: D2
    description: "Default path byte-identical: PullImageState never invoked, env.Image empty, DistributionInspect digest, tag-paired version"
    requirement: CIM-14
    verification:
      - kind: unit
        ref: "internal/create/create_test.go#TestRunDefaultPathNeverUsesPullImageState"
        status: pass
    human_judgment: false
  - id: D3
    description: "Fail-closed on empty RepoDigests: rollback before any container/context mutation, env.json stays creating without digest key"
    requirement: CIM-05
    verification:
      - kind: unit
        ref: "internal/create/create_test.go#TestRunCustomImageEmptyRepoDigestsFailsClosed"
        status: pass
    human_judgment: false
  - id: D4
    description: "Warning fails safe on unreadable host (omitted, create proceeds, actual version recorded) and shows exact text on mismatch"
    requirement: CIM-07
    verification:
      - kind: unit
        ref: "internal/create/create_test.go#TestRunCustomImageHostVersionUnreadableOmitsWarning"
        status: pass
      - kind: unit
        ref: "internal/create/create_test.go#TestRunCustomImageWarningOnMismatch"
        status: pass
    human_judgment: false
  - id: D5
    description: "Run re-validates CustomImage at top with zero daemon events / zero mutations before validation"
    requirement: CIM-10
    verification:
      - kind: unit
        ref: "internal/create/create_test.go#TestRunRevalidatesCustomImageAtTop"
        status: pass
    human_judgment: false

duration: 15min
completed: 2026-08-17
status: complete
---

# Phase 12 Plan 01: Create Pipeline Custom-Image Branch Summary

**Custom-image create path wired through create.Run: exclusive branch resolves the curated ref with zero daemon contact, captures the post-pull RepoDigests digest with fail-closed rollback, records Env.Image + actual daemon version, and keeps the default path byte-identical (D-50)**

## Performance

- **Duration:** 15 min
- **Started:** 2026-08-17T00:00:00Z
- **Completed:** 2026-08-17
- **Tasks:** 2
- **Files modified:** 3

## Accomplishments
- `create.Run` branches on `opts.CustomImage != ""`: custom arm resolves via pure `CustomImageRef` (zero daemon calls at step 3), default arm keeps the `ServerVersion` + `ResolveTag` chain verbatim (byte-identical, D-50)
- Post-pull digest capture: `PullImageState` → `repoDigestOf(RepoDigests)` (stdlib `strings.Cut` at `@`, suffix form matches import's `verifyImageState` contract) → fail-closed rollback on empty BEFORE any container/context mutation (D-41); immediate `WriteEnv` persists the digest while still `"creating"` (D-28 crash-window resolution)
- `Env.Image string \`json:"image,omitempty"\`` added (D-53, additive, schema stays "1"); written on the custom path only — default env.json byte-identical
- Step-11 version semantics: `recordedVersion = envVersion` always; default overrides with `tag`; custom warns iff best-effort host read succeeded AND differs (D-52: read failure omits warning and proceeds)
- `Run` re-validates `CustomImage` at top-of-function before `ValidateName` (D-56/D-57) — zero daemon events on bad input
- 6 new tests pin the locked behaviors: custom success, default byte-identity, fail-closed, warning-omit, warning-on-mismatch, re-validation

## Task Commits

Each task was committed atomically:

1. **Task 1: End-to-end custom-image create path — Env.Image field + HostOps seam + step-3/6/11 branches in create.Run** - `0ad5c9c` (feat)
2. **Task 2: Fail-closed, warning-failsafe, Run re-validation, and default byte-identity regression tests** - `bf66ed6` (test)

**Plan metadata:** (pending final docs commit)

## Files Created/Modified
- `internal/registry/env.go` - `Env.Image` additive omitempty field (D-53); field-set doc comment updated
- `internal/create/create.go` - `RunOptions.CustomImage`, `HostOps.PullImageState` seam, top-of-Run validation, step-3 resolution branch, step-5 env construction, step-6 pull branch + `repoDigestOf`, step-11 warning block
- `internal/create/create_test.go` - `fakeHost` `pullState`/`pullStateSeen` fields + `PullImageState` method, `testOpts` digest-carrying default, 6 new tests

## Decisions Made
- Followed plan as specified. All decisions D-49/D-50/D-51/D-52/D-53/D-56/D-57 implemented exactly per RESEARCH Patterns 2/3/4 (exclusive branch, post-pull digest with fail-closed, unified step-11 warning).
- `tag`/`hostVersion` declared at function scope inside the branch's default arm assignments — required because steps 5 and 11 reference them on the default arm only (RESEARCH Pattern 2 sample scoped them inside the else block; function-scope declaration is the compile-correct realization of the same shape).

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered
- None.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness
- Plan 12-02 builds on this branch: `cmd/dcontext/create.go` `--custom-image` flag + help (D-55/D-58), import `imageReference` honoring `env.Image` verbatim (D-54), cmd-layer validation-order tests (CIM-09/CIM-10).
- `repoDigestOf` suffix output matches import's `verifyImageState` `HasSuffix(candidate, "@"+digest)` contract (import.go:630-634) — the D-54 import path can consume it unchanged.

---
*Phase: 12-create-pipeline-branch-and-cli-surface*
*Completed: 2026-08-17*

## Self-Check: PASSED
- SUMMARY file exists: confirmed
- Commit 0ad5c9c (Task 1): confirmed in git log
- Commit bf66ed6 (Task 2): confirmed in git log