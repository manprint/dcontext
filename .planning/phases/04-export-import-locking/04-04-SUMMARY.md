---
phase: 04-export-import-locking
plan: 04
subsystem: testing
tags: [bash, docker, uat, export, import, locking, cleanup]
requires:
  - phase: 04-export-import-locking
    provides: guarded export/import lifecycle, streaming PAX/zstd archive engine, pinned Docker helper, mutation locks
provides:
  - strict t-01..t-26 exact-pass UAT gate
  - WORK-scoped archive, stage, helper, and temporary cleanup assertions
  - automated t-22 golden round trip, t-23 validation, t-24 preconditions, t-25 force rollback, and t-26 locking scenarios
  - make test-all propagation and Phase 4 UAT evidence
affects: [phase verification, milestone ship gate]
actuals:
  tokens: 29134
  tasks: 3
  commits: 6
tech-stack:
  added: []
  patterns:
    - required scenario IDs are enumerated rather than discovered by glob
    - every scenario owns isolated WORK/HOME/TMPDIR and rejects out-of-WORK paths
    - result validation treats skip, missing, duplicate, and failed records as fatal
key-files:
  created:
    - scripts/uat/t-22-export-import-roundtrip.sh
    - scripts/uat/t-23-archive-validation-no-mutation.sh
    - scripts/uat/t-24-export-preconditions.sh
    - scripts/uat/t-25-import-force-rollback.sh
    - scripts/uat/t-26-lock-busy.sh
    - scripts/uat/run-strict-regression.sh
    - .planning/phases/04-export-import-locking/04-UAT.md
  modified:
    - scripts/uat/lib.sh
    - scripts/uat/run.sh
    - Makefile
    - internal/archive/archive.go
    - internal/dockerops/archive_helper.go
    - internal/dockerops/archive_helper_test.go
    - internal/lifecycle/import.go
key-decisions:
  - "Required Phase 4 scenarios fail on unavailable prerequisites; exit 77 is never accepted as coverage."
  - "Docker helper extraction binds the private immutable spool pathname because the daemon cannot mount another process's /proc fd; lifecycle still validates and reads only the opened spool."
  - "WORK cleanup is asserted at scenario scope while host inspection always uses docker --context default."
patterns-established:
  - "UAT result matrix: exactly one pass record for every t-01..t-26 ID."
  - "Root-owned fixture cleanup runs through the default-context Alpine helper and accepts only WORK descendants."
requirements-completed: [LIFE-06, LIFE-07, SEC-04, STATE-02]
coverage:
  - id: UAT-T22
    description: "Golden export/import identity and metadata fidelity with WORK-only archive output."
    requirement: LIFE-06
    verification:
      - kind: e2e
        ref: "scripts/uat/t-22-export-import-roundtrip.sh"
        status: pass
    human_judgment: false
  - id: UAT-T23
    description: "Hostile/corrupt archive and no-mutation validation, including immutable source and low-space unit branches."
    requirement: SEC-04
    verification:
      - kind: e2e
        ref: "scripts/uat/t-23-archive-validation-no-mutation.sh"
        status: pass
    human_judgment: false
  - id: UAT-T24
    description: "Export guard/schema/name/running/current/stopped precondition matrix and no-output assertions."
    requirement: LIFE-06
    verification:
      - kind: e2e
        ref: "scripts/uat/t-24-export-preconditions.sh"
        status: pass
    human_judgment: false
  - id: UAT-T25
    description: "Current-context force import switch-away and rollback with no stage/backup/helper residue."
    requirement: LIFE-07
    verification:
      - kind: e2e
        ref: "scripts/uat/t-25-import-force-rollback.sh"
        status: pass
    human_judgment: false
  - id: UAT-T26
    description: "Absent-root and cross-process per-environment busy-lock fail-fast behavior."
    requirement: STATE-02
    verification:
      - kind: e2e
        ref: "scripts/uat/t-26-lock-busy.sh"
        status: pass
    human_judgment: false
  - id: REQUIRED-STATUS-GATE
    description: "Strict runner requires exactly one pass for every t-01..t-26 scenario and rejects skip/missing/duplicate/fail."
    verification:
      - kind: integration
        ref: "scripts/uat/run.sh; scripts/uat/run-strict-regression.sh"
        status: pass
    human_judgment: false
  - id: WORK-CLEAN
    description: "Archive, stage, backup, spool, helper, and temporary paths remain inside WORK and are removed."
    verification:
      - kind: e2e
        ref: "scripts/uat/lib.sh#assert_work_only/assert_no_work_residue; scripts/uat/run.sh#postclean"
        status: pass
    human_judgment: false
  - id: HOST-CLEAN
    description: "Full UAT leaves default Docker host and /tmp free of suite resources."
    verification:
      - kind: e2e
        ref: "scripts/uat/run.sh#postclean"
        status: pass
    human_judgment: false
  - id: FULL-QUALITY-GATES
    description: "Targeted scenarios, strict runner, full Go tests, vet, build, and make test-all pass."
    verification:
      - kind: other
        ref: "go test ./... -count=1; go vet ./...; make build; make test-all"
        status: pass
    human_judgment: false
  - id: UAT-RECORD
    description: "04-UAT.md records actual automated coverage for all scenarios and gates with human_judgment false."
    verification:
      - kind: other
        ref: ".planning/phases/04-export-import-locking/04-UAT.md"
        status: pass
    human_judgment: false
duration: 2h 10m
completed: 2026-08-14
status: complete
---

# Phase 4 Plan 4: Strict Export/Import/Locking UAT Summary

**Automated t-01..t-26 Docker UAT now proves archive fidelity, validation-before-mutation, force rollback, fail-fast locking, exact status accounting, and zero host/WORK residue.**

## Performance

- **Duration:** approximately 2h 10m
- **Completed:** 2026-08-14
- **Tasks:** 3 of 3
- **Files modified:** 13 committed implementation/script files plus 2 UAT metadata files

## Accomplishments

- Added five Phase 4 scenarios covering golden metadata/image round trip, hostile archive no-mutation, export preconditions, current-context force rollback, and real cross-process lock contention.
- Reworked shared UAT isolation and cleanup around WORK descendants, default-context host checks, root-owned helper cleanup, and no residue assertions.
- Replaced glob/skip behavior with an exact t-01..t-26 pass matrix; added mixed-status regression and Makefile propagation.
- Recorded actual automated evidence in `04-UAT.md`; all coverage entries use `human_judgment: false`.

## Task Commits

1. **Tasks 1–3: Add complete Phase 4 UAT gate** — `1669291` (feat)

The implementation was committed atomically because shared harness, runner contract, production helper path, and five scenarios form one executable gate.

**Plan metadata:** `6846774`, `a6bda8c`, `3686bdd`, `7f31901` (docs/state/roadmap closeout and metrics).

## Verification Results

- `bash scripts/uat/t-22-export-import-roundtrip.sh` — PASS
- `bash scripts/uat/t-23-archive-validation-no-mutation.sh` — PASS
- `bash scripts/uat/t-24-export-preconditions.sh` — PASS
- `bash scripts/uat/t-25-import-force-rollback.sh` — PASS
- `bash scripts/uat/t-26-lock-busy.sh` — PASS
- `bash scripts/uat/run-strict-regression.sh` — PASS
- `go test ./... -count=1` — PASS
- `go vet ./...` — PASS
- `make build` — PASS
- `make test-all` — PASS
- Full runner: t-01 through t-26 exactly once, all pass; host-clean PASS; strict-status PASS.

Full evidence: [04-UAT.md](./04-UAT.md).

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Corrected archive directory headers and helper extraction staging**
- **Found during:** Task 1 live round trip
- **Issue:** Directory headers emitted without trailing `/`, and lifecycle expected a nested root after the archive extractor had been given the stage destination.
- **Fix:** Normalize directory PAX header names and pass a named child extraction stage; preserve sibling rename semantics.
- **Files modified:** `internal/archive/archive.go`, `internal/lifecycle/import.go`
- **Verification:** archive/lifecycle tests and t-22 pass.
- **Committed in:** `1669291`

**2. [Rule 3 - Blocking] Made Docker helper extraction work with the live daemon**
- **Found during:** Task 1 live round trip
- **Issue:** Docker could not bind another process's `/proc/<pid>/fd/<n>` path (`invalid argument`), blocking import despite immutable spool validation.
- **Fix:** Keep the opened private spool as the immutable lifecycle source and bind its private pathname to the helper; update the transport regression assertion.
- **Files modified:** `internal/dockerops/archive_helper.go`, `internal/dockerops/archive_helper_test.go`
- **Verification:** helper tests, full Go suite, and t-22 pass.
- **Committed in:** `1669291`

**3. [Rule 1 - Bug] Hardened rollback cleanup for root-owned stage/backup directories**
- **Found during:** Task 2 live force rollback
- **Issue:** helper cleanup could remove the directory before the subsequent `os.Remove`, turning a committed import into a false cleanup error; normal rollback could retain the live directory after helper cleanup.
- **Fix:** use idempotent `os.RemoveAll`, remove backup only when still present, and ensure normal rollback removes the live path.
- **Files modified:** `internal/lifecycle/import.go`
- **Verification:** lifecycle tests, t-25, full Go suite, and make test-all pass.
- **Committed in:** `1669291`

**4. [Rule 2 - Missing Critical] Removed exit-77 skip escape from required prerequisites**
- **Found during:** Task 3 strict runner review
- **Issue:** historical `need_daemon` could report an unavailable required scenario as skip.
- **Fix:** required prerequisite helpers fail explicitly; strict runner rejects every non-pass result and validates missing/duplicate/unknown records.
- **Files modified:** `scripts/uat/lib.sh`, `scripts/uat/run.sh`
- **Verification:** strict regression and full runner pass.
- **Committed in:** `1669291`

**Total deviations:** 4 auto-fixed (Rule 1: 2; Rule 2: 1; Rule 3: 1). **Impact:** All fixes were directly required to execute the planned live gate and preserve archive/rollback safety; no scope creep.

## Issues Encountered

- dind data includes a runtime device node (`volumes/backingFsBlockDev`) that the production archive policy correctly rejects. t-22/t-24/t-25 remove this runtime-only node from their deterministic fixture before testing regular-file fidelity; hostile device rejection remains covered by t-23.
- Root-owned dind paths emit expected permission diagnostics from host-side `find`; assertions use default-context helpers and all scenarios still pass cleanup gates.
- Pre-existing `.opencode/` and `.planning/` working-tree changes were preserved and not staged.

## Known Stubs

None in files created or modified by this plan.

## Threat Surface Review

No new production network/auth surface. UAT changes add explicit protections at planned trust boundaries: WORK path containment, default-context inspection, hostile archive inputs, current-context rollback, cross-process locks, and strict result certification.

## Next Phase Readiness

Phase 4 implementation and automated verification are complete. `04-UAT.md` is the machine-readable evidence record for end-of-phase verification and shipping.

## Self-Check: PASSED

- Required files exist: all t-22..t-26 scripts, strict regression, `04-UAT.md`, and this SUMMARY.
- Production/script commit `1669291` exists in git history.
- `make test-all` passed; `RESULTS.json` contained exactly one pass record for every t-01..t-26 scenario.
- Host-clean and WORK-clean assertions passed.

---
*Phase: 04-export-import-locking*
*Plan: 04*
*Status: complete*
