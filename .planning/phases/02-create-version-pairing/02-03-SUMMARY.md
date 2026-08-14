---
phase: 02-create-version-pairing
plan: 03
subsystem: create
tags: [create, dind, image-pull, cold-host, rollback, write-ahead, tls]

# Dependency graph
requires:
  - phase: 02-create-version-pairing
    provides: create orchestration, resolved tag/digest pairing, TLS bootstrap, port reservation, observed-resource rollback
provides:
  - pull-before-bootstrap create ordering under approved D-28
  - deterministic injected cold-host image-absence and pull-failure regression coverage
  - refreshed Phase 2 verification evidence closing INT-01
affects: [phase-2-verification, LIFE-01, VER-01, STATE-03]

# Actuals (#2632) — chars/4 over the realized diff
actuals:
  tokens: 6295
  tasks: 2
  commits: 7

# Tech tracking
tech-stack:
  added: []
  patterns:
    - Injected HostOps image availability state proves pull-before-first-bootstrap without deleting host images.
    - Pull failure assertions inspect write-ahead pairing fields and require zero unobserved-resource cleanup.

key-files:
  created:
    - .planning/phases/02-create-version-pairing/02-03-SUMMARY.md
  modified:
    - internal/create/create.go
    - internal/create/create_test.go
    - .planning/phases/02-create-version-pairing/02-VERIFICATION.md

key-decisions:
  - "Approved D-28 order is authoritative: write-ahead env.json creating, resolved image pull, bootstrap cert generation, context creation, remaining environment pipeline."
  - "Cold-host behavior is simulated through fake HostOps state; no physical image deletion or daemon reset is used."

requirements-completed: [LIFE-01, VER-01, STATE-03]

gap_closure: true
gap_ids: [INT-01, LIFE-01, VER-01, STATE-03]

coverage:
  - id: INT-01-ORDER
    description: "Resolved dind image pull completes after write-ahead state and before first bootstrap mutation; injected absent-image create succeeds only after pull, using docker:29.7.2-dind and no latest fallback."
    requirement: LIFE-01
    verification:
      - kind: unit
        ref: "internal/create/create_test.go#TestRunMissingImagePullsBeforeBootstrap"
        status: pass
    human_judgment: false
  - id: INT-01-ROLLBACK
    description: "Pull failure leaves env.json creating with resolved version/digest and retained directory, performs no unobserved cleanup, while later failures retain observed bootstrap/environment/context reverse-order rollback."
    requirement: STATE-03
    verification:
      - kind: unit
        ref: "internal/create/create_test.go#TestRunFailPull"
        status: pass
      - kind: unit
        ref: "internal/create/create_test.go#TestRunFailEnvContainerCreate"
        status: pass
      - kind: unit
        ref: "internal/create/create_test.go#TestRunFailWaitReady"
        status: pass
    human_judgment: false
  - id: INT-01-E2E
    description: "Real create reaches running state with resolved version/digest, generated TLS materials, loopback host-network daemon, and TLS-reachable context under isolated self-cleaning UAT."
    requirement: VER-01
    verification:
      - kind: e2e
        ref: "scripts/uat/t-09-create-basic.sh"
        status: pass
      - kind: other
        ref: "go test ./... -count=1"
        status: pass
      - kind: other
        ref: "go vet ./..."
        status: pass
      - kind: other
        ref: "make build"
        status: pass
    human_judgment: false

# Metrics
duration: 14min
completed: 2026-08-14
status: complete
---

# Phase 2 Plan 3: Pull-Before-Bootstrap Gap Closure Summary

**Resolved dind image pull now precedes bootstrap image use, with deterministic cold-host ordering, pull-failure write-ahead rollback, and targeted t-09 evidence.**

## Performance

- **Duration:** 14 min
- **Started:** 2026-08-14T06:55:12Z
- **Completed:** 2026-08-14T07:02:00Z
- **Tasks:** 2
- **Files modified:** 3 production/test/verification files plus this summary

## Accomplishments

- Moved `PullImage` immediately after atomic `env.json` `creating` write and before any bootstrap `RunContainer`, preserving resolved `docker:<tag>-dind` identity and no `latest` fallback.
- Extended fake HostOps with deterministic absent-image state and event ordering; `TestRunMissingImagePullsBeforeBootstrap` proves pull precedes bootstrap without destructive Docker daemon changes.
- Updated pull-failure and later rollback assertions, then passed targeted create tests, full Go tests, vet, build, and isolated self-cleaning t-09.

## Task Commits

Each task was committed atomically:

1. **Task 1: Pull resolved dind image before bootstrap mutation** - `1b02ece` (fix)
2. **Task 2: Add deterministic cold-host image-absence regression and closeout coverage** - `1ef5915` (test), `19ab8fd` (test assertion), `e8c274e` (test ownership assertion), `158c75f` (verification metadata)

**Plan metadata:** `b222abc` (docs: complete pull ordering gap closure); state/roadmap finalization: `0c3c7ac`

## Files Created/Modified

- `internal/create/create.go` - Pull-before-bootstrap production orchestration.
- `internal/create/create_test.go` - Cold-host event injection, resolved-reference checks, pull-failure state, and later rollback coverage.
- `.planning/phases/02-create-version-pairing/02-VERIFICATION.md` - Fresh automated evidence and closed INT-01 status.
- `.planning/phases/02-create-version-pairing/02-03-SUMMARY.md` - Gap-closure coverage matrix.

## Decisions Made

- D-28 approved addendum remains authoritative: write-ahead → resolve/pull → bootstrap → certs → context → remaining pipeline.
- Image absence is simulated through injected HostOps rather than physical image-cache deletion; this is deterministic and preserves developer Docker state.

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

None blocking. Existing test expectations required updating because pull now correctly occurs before bootstrap/context creation.

## Authentication Gates

None.

## Known Stubs

None.

## Threat Flags

None. Changes implement threat-model mitigations already declared in PLAN.md; no new endpoint, auth path, file trust boundary, or dependency was introduced.

## Verification Evidence

- `go test ./internal/create -run 'TestRun(Success|MissingImagePullsBeforeBootstrap|FailPull|FailBootstrapCreate|FailEnvContainerCreate|FailWaitReady)' -count=1` — PASS
- `go test ./... -count=1` — PASS
- `go vet ./...` — PASS
- `make build` — PASS
- `bash scripts/uat/t-09-create-basic.sh` — PASS
- Cold-host evidence is injected simulation, not physical image deletion.

## Next Phase Readiness

Phase 2 create ordering and INT-01 evidence are complete. No Phase 4 plan was executed.

---
*Phase: 02-create-version-pairing*
*Completed: 2026-08-14*

## Self-Check: PASSED

Summary, production/test changes, verification metadata, and all task commits are present; coverage entries INT-01-ORDER, INT-01-ROLLBACK, and INT-01-E2E each have passing automated references and `human_judgment: false`.
