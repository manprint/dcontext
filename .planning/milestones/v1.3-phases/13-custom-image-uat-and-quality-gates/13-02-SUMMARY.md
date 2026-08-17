---
phase: 13-custom-image-uat-and-quality-gates
plan: 02
subsystem: testing
tags: [uat, bash, docs, custom-image, help-matrix, no-daemon]

# Dependency graph
requires:
  - phase: 13-01
    provides: run.sh PRE-FLIGHT ghcr probe + skip recording, t-31/t-33 custom-image scenarios
provides:
  - t-32-help-matrix.sh — no-daemon UAT certifying help listing, unknown-name error, D-57 ordering, mutation-freedom
  - User-facing docs (GETTING-STARTED, CONFIGURATION, README) matching shipped custom-image surface
  - Testing/architecture docs (TESTING, ARCHITECTURE, PROJECT.md) matching 13-01 runner behavior + Phase 12 implementation
affects: [phase-14, verify-work, gsd-ship, milestone v1.3]

# Actuals (#2632) — pairs with the plan's `estimate` (52000 tokens) on the same chars/4 scale
actuals:
  tokens: 7286
  tasks: 3
  commits: 3

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "No-daemon UAT scenario (HLP-06): source lib.sh only, no need_daemon guard, no network gate, read-only docker baseline diffs"
    - "Baseline-diff mutation-freedom: snapshot container/context sets, assert unchanged after each failed create (t-10 pattern)"
    - "Docs refs copied verbatim from the map (custom.go:17-20) — pinned :1.0.3, never :latest (Pitfall 4)"

key-files:
  created:
    - scripts/uat/t-32-help-matrix.sh
  modified:
    - docs/GETTING-STARTED.md
    - docs/CONFIGURATION.md
    - docs/TESTING.md
    - docs/ARCHITECTURE.md
    - .planning/PROJECT.md
    - README.md

key-decisions:
  - "t-32 replicates unit contracts (help_test.go:60-79, mutation_lock_test.go:248-299) as user-facing UAT with the exact ', '-joined name string (IN-03 anti-substring)"
  - "Docs describe only shipped behavior: 13-01 skip semantics (exit 77 -> recorded skip + non-zero exit, D-60) and Phase 12 custom branch (map refs, RepoDigests digest fail-closed, non-blocking warning, imageReference verbatim)"
  - "PROJECT.md:37 :latest -> :1.0.3 is the only stale shipped-surface ref; historical :latest in REQUIREMENTS.md/ROADMAP.md left untouched"

patterns-established:
  - "No-daemon UAT pattern: help + validation assertions without need_daemon, runnable on daemon-less hosts (HLP-06)"
  - "Exit-77 skip convention documented for ghcr-gated scenarios in writing-new-tests"

requirements-completed: [CIM-18, CIM-20]

coverage:
  - id: D1
    description: "t-32-help-matrix.sh — daemon-free UAT: create --help lists --custom-image + exact joined names, unknown-name error (custom.go:51) with both names, both-invalid D-57 ordering, mutation-free baseline diff"
    requirement: CIM-18
    verification:
      - kind: e2e
        ref: "bash scripts/uat/t-32-help-matrix.sh (live run: PASS, exit 0)"
        status: pass
      - kind: unit
        ref: "cmd/dcontext/help_test.go#TestCreateHelpListsCustomImageFlagAndNames, cmd/dcontext/mutation_lock_test.go#TestCreateValidatesCustomImageBeforeHostConstruction#TestCreateCustomImageErrorWinsOverNameError"
        status: pass
      - kind: other
        ref: "bash -n scripts/uat/t-32-help-matrix.sh + marker greps (--custom-image, invalid custom image, no need_daemon, no UAT_GHCR_REACHABLE)"
        status: pass
    human_judgment: false
  - id: D2
    description: "GETTING-STARTED.md — Custom images subsection (both names, pinned :1.0.3 refs, digest/version semantics, non-blocking warning) + unknown-name setup-issue entry"
    requirement: CIM-20
    verification:
      - kind: other
        ref: "grep -q -- '--custom-image' docs/GETTING-STARTED.md && ! grep -rn ':latest' docs/GETTING-STARTED.md"
        status: pass
    human_judgment: false
  - id: D3
    description: "CONFIGURATION.md — env.json Image row (custom-path only, D-53), custom image-selection paragraph (map refs, RepoDigests digest fail-closed, env-daemon actual version, non-blocking mismatch warning), create flags row gains --custom-image"
    requirement: CIM-20
    verification:
      - kind: other
        ref: "grep -q '| Image |' docs/CONFIGURATION.md && grep -q -- '--custom-image' docs/CONFIGURATION.md && ! grep -rn ':latest' docs/CONFIGURATION.md"
        status: pass
    human_judgment: false
  - id: D4
    description: "README.md — one --custom-image line after the create demo bullet"
    requirement: CIM-20
    verification:
      - kind: other
        ref: "grep -q -- '--custom-image' README.md && ! grep -rn ':latest' README.md"
        status: pass
    human_judgment: false
  - id: D5
    description: "TESTING.md — PRE-FLIGHT ghcr probe step, exit-77 -> skip with reason + non-zero exit (D-60), owned-marker residue policy via UAT_CLEANUP_TRACE, 30->33 count, t-31/t-32/t-33 entries, skip convention in writing-new-tests"
    requirement: CIM-20
    verification:
      - kind: other
        ref: "grep -q '33 scenarios' docs/TESTING.md && grep -q 'UAT_CLEANUP_TRACE' docs/TESTING.md && ! grep -rn ':latest' docs/TESTING.md"
        status: pass
    human_judgment: false
  - id: D6
    description: "ARCHITECTURE.md — env.json image field (custom path only), create custom branch (map resolution, digest fail-closed, envVersion+image recorded, non-blocking warning), import imageReference verbatim + legacy fallback, custom.go abstractions row"
    requirement: CIM-20
    verification:
      - kind: other
        ref: "grep -q -- '--custom-image' docs/ARCHITECTURE.md && ! grep -rn ':latest' docs/ARCHITECTURE.md"
        status: pass
    human_judgment: false
  - id: D7
    description: "PROJECT.md — stale :latest -> :1.0.3 at line 37 (only stale shipped-surface ref), milestone v1.3 marked shipped, target features checked, v1.3 moved Active -> Validated"
    requirement: CIM-20
    verification:
      - kind: other
        ref: "grep -q '1.0.3' .planning/PROJECT.md && grep -q 'Current Milestone: v1.3 custom-image (shipped)' .planning/PROJECT.md && ! grep -rn ':latest' .planning/PROJECT.md"
        status: pass
    human_judgment: false

# Metrics
duration: 20min
completed: 2026-08-17
status: complete
---

# Phase 13 Plan 2: Custom-Image UAT Help-Matrix + Docs Sweep Summary

**t-32 no-daemon help-matrix UAT certifying the custom-image help/validation surface (HLP-06), plus a full D-61 docs sweep matching every user-facing and testing doc to the shipped custom-image behavior — final stale `:latest` shipped-surface ref removed from PROJECT.md**

## Performance

- **Duration:** 20 min
- **Started:** 2026-08-17T22:19:46Z
- **Completed:** 2026-08-17T22:39:00Z
- **Tasks:** 3
- **Files modified:** 7 (1 created, 6 modified)

## Accomplishments

- `scripts/uat/t-32-help-matrix.sh` — network-free (no `need_daemon`, no ghcr gate) scenario replicating the Phase 12 unit contracts as user-facing UAT: `create --help` exit 0 with `--custom-image` + the exact `, `-joined names (IN-03), unknown-name error (custom.go:51 format, both names), both-invalid ordering (D-57), and mutation-freedom proven by container/context/env-dir baseline diffs. **Ran live: PASS, exit 0.** Unit suite green (`go test ./...` all packages pass; product code untouched).
- GETTING-STARTED.md — "Custom images" subsection after the first-create paragraph (both curated names, pinned `:1.0.3` refs, env.json image ref + post-pull sha256 digest + env-daemon actual version, non-blocking version-mismatch warning) + unknown-name setup-issue entry.
- CONFIGURATION.md — env.json `Image` row (custom path only, `omitempty`, D-53), custom image-selection paragraph (map resolution, RepoDigests digest captured fail-closed, host-version pairing skipped, non-blocking warning), create flags row gains `--custom-image string`.
- README.md — one `--custom-image dind-official-full demo` line after the create demo bullet.
- TESTING.md — PRE-FLIGHT ghcr probe step (probe never pulls, D-60), exit 77 → recorded `"status":"skip","reason":"ghcr unreachable"` + non-zero exit, owned-marker residue policy via `cleanup_marker` → `$UAT_CLEANUP_TRACE` + leak checks, scenario count 30→33 with t-31/t-32/t-33 entries (new Help/CLI group), exit-77 skip convention in writing-new-tests.
- ARCHITECTURE.md — env.json `image` field, create custom branch (steps 3/6/11 divergence), import `imageReference` verbatim + legacy `docker:<version>-dind` fallback, custom.go abstractions row.
- `.planning/PROJECT.md` — line 37 `:latest` → `:1.0.3` (the only stale shipped-surface ref), milestone "v1.3 custom-image (shipped)", target features checked, v1.3 moved Active → Validated.
- Zero `:latest` in docs/ or PROJECT.md shipped surface (Pitfall 4); `--custom-image` present in all five docs describing create.

## Task Commits

Each task was committed atomically:

1. **Task 1: t-32-help-matrix.sh** - `043aadf` (feat)
2. **Task 2: User-facing docs (GETTING-STARTED, CONFIGURATION, README)** - `14f29a8` (docs)
3. **Task 3: Testing/architecture docs (TESTING, ARCHITECTURE, PROJECT.md)** - `ed82f91` (docs)

**Plan metadata:** (committed after this summary)

## Files Created/Modified

- `scripts/uat/t-32-help-matrix.sh` - Created. No-daemon UAT scenario (ID `t-32-help-matrix`): help contract, unknown-name error, D-57 both-invalid, mutation-free baseline diffs.
- `docs/GETTING-STARTED.md` - Custom images subsection + unknown-name setup-issue entry.
- `docs/CONFIGURATION.md` - env.json Image row, custom image-selection paragraph, create flags row `--custom-image`.
- `docs/TESTING.md` - PRE-FLIGHT step, skip semantics, residue policy, 30→33 count, t-31/t-32/t-33 entries.
- `docs/ARCHITECTURE.md` - env.json image field, create custom branch, import imageReference, custom.go abstractions row.
- `.planning/PROJECT.md` - `:1.0.3` refs, milestone shipped, features checked, Active→Validated.
- `README.md` - one `--custom-image` line in Usage/Lifecycle.

## Decisions Made

- t-32 hardcodes the exact `, `-joined name string (IN-03 anti-substring) and the custom.go:51 error pieces — the map is a compile-time constant, so hardcoding matches the unit contracts verbatim (no daemon, deterministic).
- Docs describe only shipped behavior: 13-01 runner semantics (pre-flight, skip recording, non-zero exit) and Phase 12 implementation (map, digest fail-closed, non-blocking warning, imageReference). No `:latest` re-introduced anywhere.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] t-32 comment text tripped the plan's verify greps**
- **Found during:** Task 1 (t-32-help-matrix.sh)
- **Issue:** The header comment literally mentioned `need_daemon` and `UAT_GHCR_REACHABLE` ("NO need_daemon and NO UAT_GHCR_REACHABLE gate"), so the plan's own verify commands (`! grep -q 'need_daemon' …` / `! grep -q 'UAT_GHCR_REACHABLE' …`) matched the comment and failed — the script itself was clean.
- **Fix:** Reworded the comment to describe the property without the literal tokens ("no daemon guard, no ghcr-reachability gate").
- **Files modified:** scripts/uat/t-32-help-matrix.sh
- **Verification:** Verify grep chain passes; `bash -n` clean; live run PASS.
- **Committed in:** 043aadf (Task 1 commit)

**2. [Rule 2 - Missing Critical] PROJECT.md Active-section coherence for shipped milestone**
- **Found during:** Task 3 (.planning/PROJECT.md)
- **Issue:** After marking "Current Milestone: v1.3 custom-image (shipped)", the "Active" section still listed v1.3 custom-image as an open requirement — internally contradictory shipped-surface state (D-61 spirit: docs match shipped state).
- **Fix:** Moved the v1.3 entry to the Validated checklist (`- ✓ … — v1.3`) and replaced the Active section with "(none — all v1.3 requirements shipped)".
- **Files modified:** .planning/PROJECT.md
- **Verification:** Milestone grep passes; no `:latest` remains.
- **Committed in:** ed82f91 (Task 3 commit)

**3. [Rule 2 - Missing Critical] ARCHITECTURE.md custom.go abstractions row**
- **Found during:** Task 3 (docs/ARCHITECTURE.md)
- **Issue:** The create-pipeline custom branch references `custom.go` (map, names, validation) but the Key abstractions table had no row for it, leaving the new surface undocumented at the abstraction level (plan's read_first pointed at the abstractions table).
- **Fix:** Added `create.CustomImageRef` / `create.CustomImageNames` / `create.ValidateCustomImage` row mirroring the existing `create.ResolveTag` row style.
- **Files modified:** docs/ARCHITECTURE.md
- **Verification:** `--custom-image` grep passes; `:latest` absent.
- **Committed in:** ed82f91 (Task 3 commit)

---

**Total deviations:** 3 auto-fixed (1 bug, 2 missing critical)
**Impact on plan:** All auto-fixes keep docs/scenario consistent with the plan's own verify contracts and shipped state. No scope creep; no product code touched.

## Issues Encountered

None.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

- Phase 13 complete (both plans): t-31/t-32/t-33 scenarios shipped, runner PRE-FLIGHT + skip recording, docs match shipped surface, no stale `:latest` in docs or PROJECT.md.
- Requirements CIM-18 and CIM-20 are covered (CIM-19 was covered by 13-01). Milestone v1.3 custom-image is fully shipped and validated in `REQUIREMENTS.md`.
- Full gate: `go test ./...` green; t-32 live PASS. t-31/t-33 are ghcr-gated (exit 77 → skip when unreachable, still reds the run) — run `make test-e2e` on a ghcr-reachable host for the complete e2e picture.

## Self-Check: PASSED

- Created files verified on disk: `scripts/uat/t-32-help-matrix.sh`, `docs/GETTING-STARTED.md`, `docs/CONFIGURATION.md`, `docs/TESTING.md`, `docs/ARCHITECTURE.md`, `.planning/PROJECT.md`, `README.md` — all FOUND.
- Commits verified in git log: `043aadf`, `14f29a8`, `ed82f91` — all FOUND.
- Plan-level verification: `bash -n scripts/uat/t-32-help-matrix.sh` ✓; `go test ./...` all packages green ✓; `--custom-image` in all five create docs ✓; `grep -rn ':latest' docs/ .planning/PROJECT.md` empty ✓; `33 scenarios` in TESTING.md ✓; `1.0.3` in PROJECT.md ✓.

---
*Phase: 13-custom-image-uat-and-quality-gates*
*Completed: 2026-08-17*