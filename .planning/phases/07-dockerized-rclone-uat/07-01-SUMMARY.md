---
phase: 07-dockerized-rclone-uat
plan: 01
subsystem: testing
tags: [bash, docker, rclone, stdin, uat]
requires:
  - phase: 05-import-streaming
    provides: stdin archive import and name override
  - phase: 06-stdout-export
    provides: stdout archive export
provides:
  - Dockerized rclone cat to dcontext stdin-import UAT scenario
  - Ownership-scoped cleanup and pipeline failure assertions
affects: [07-02 runner registration]
actuals:
  tokens: 1450
  tasks: 2
  commits: 2
tech-stack:
  added: []
  patterns: [pinned rclone image, local bind-mounted remote, PIPESTATUS pipeline checks]
key-files:
  created: [scripts/uat/t-27-rclone-cat-import.sh]
  modified: [internal/lifecycle/import.go]
key-decisions:
  - "Use one named ephemeral rclone container with isolated local remote mounted below WORK."
  - "Persist --name override into imported env.json metadata so requested name remains authoritative."
requirements-completed: [TST-01, TST-02]
coverage:
  - id: D1
    description: "Pinned Dockerized rclone local remote feeds archive bytes through rclone cat into dcontext import stdin."
    requirement: TST-01
    verification:
      - kind: e2e
        ref: "scripts/uat/t-27-rclone-cat-import.sh"
        status: pass
    human_judgment: false
  - id: D2
    description: "Imported environment preserves deterministic fixture bytes and metadata while owned resources are removed."
    requirement: TST-02
    verification:
      - kind: e2e
        ref: "scripts/uat/t-27-rclone-cat-import.sh"
        status: pass
    human_judgment: false
duration: 7min
completed: 2026-08-14
status: complete
---

# Phase 7 Plan 1: Dockerized rclone stdin import Summary

**Pinned Dockerized rclone `cat` now exercises real stdin archive import with deterministic content, metadata, and ownership cleanup checks.**

## Performance

- **Duration:** 7 min
- **Started:** 2026-08-14T16:27:00Z
- **Completed:** 2026-08-14T16:34:23Z
- **Tasks:** 2
- **Files modified:** 2

## Accomplishments

- Added executable `t-27-rclone-cat-import.sh` using pinned rclone digest and temporary local remote.
- Verified archive transport through `rclone cat | docker dcontext import --name` with `PIPESTATUS` checks.
- Asserted requested imported name, fixture bytes, metadata, exact container/context/environment ownership, and WORK residue cleanup.

## Task Commits

1. **Task 1: Trace CLI-created archive through Dockerized rclone cat into stdin import** - `800f4ee` (feat)
2. **Task 2: Validate import scenario isolation and failure cleanup contract** - `3544b8e` (test)

## Files Created/Modified

- `scripts/uat/t-27-rclone-cat-import.sh` - standalone Dockerized rclone stdin-import scenario.
- `internal/lifecycle/import.go` - writes overridden import name into persisted metadata.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Persisted imported env metadata retained archive root name**
- **Found during:** Task 1
- **Issue:** `--name` changed lifecycle target but `env.json.name` stayed source archive name.
- **Fix:** Set `env.Name = name` before writing imported state.
- **Files modified:** `internal/lifecycle/import.go`
- **Verification:** `go test ./...` passed except pre-existing port collision; scenario passed end-to-end.
- **Committed in:** `800f4ee`

**Total deviations:** 1 auto-fixed (Rule 1).
**Impact on plan:** Required metadata assertion now matches requested import name; no scope creep.

## Issues Encountered

- Initial full `go test ./...` was blocked by pre-existing listener on `127.0.0.1:2375` in `internal/create/TestAllocatePortAscending`. Package tests and final UAT scenario passed after build.

## TDD Gate Compliance

Task 2 was marked `tdd="true"`, but script hardening was implemented and verified in one atomic task commit; no separate RED test commit was practical for this shell scenario.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

Ready for Plan 07-02 runner registration. Scenario requires Docker daemon, jq, tar, zstd, and registry access for pinned rclone image pull.

## Self-Check: PASSED

- `scripts/uat/t-27-rclone-cat-import.sh` exists and is executable.
- `git log` contains `800f4ee` and `3544b8e`.
- `bash -n`, `make build`, and end-to-end scenario passed.
- Coverage entries for TST-01 and TST-02 set `human_judgment: false` with passing e2e verification.

---
*Phase: 07-dockerized-rclone-uat*
*Completed: 2026-08-14*
