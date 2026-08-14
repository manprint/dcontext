---
gsd_state_version: 1.0
milestone: v1.0
milestone_name: Core dind Environments
current_phase: 04
current_phase_name: export-import-locking
status: verifying
stopped_at: Completed 04-07-PLAN.md
last_updated: "2026-08-14T09:26:26.827Z"
last_activity: 2026-08-14
last_activity_desc: Phase 04 Plan 06 complete — INT-02 concurrent create closure
progress:
  total_phases: 4
  completed_phases: 4
  total_plans: 15
  completed_plans: 15
---

# Project State

## Project Reference

See: .planning/PROJECT.md (updated 2026-08-13)

**Core value:** Switchare avanti e indietro tra ambienti Docker isolati e il demone host in modo affidabile e trasparente, senza mai perdere dati né rompere il puntamento al demone.
**Current focus:** Phase 04 — export-import-locking

## Current Position

Phase: 04 — export-import-locking
Plan: 7 of 7
Status: Phase 04 verification pending
Last activity: 2026-08-14 — Plan 04-06 complete

Progress: [██████████] 100%

## Performance Metrics

**Velocity:**

- Total plans completed: 9
- Average duration: —
- Total execution time: —

**By Phase:**

| Phase | Plans | Total | Avg/Plan |
|-------|-------|-------|----------|
| 02 | 3 | - | - |
| 03 | 3 | - | - |
| 04 | 5 | - | - |

**Recent Trend:**

- Last 5 plans: —
- Trend: —

*Updated after each plan completion*
**Per-Plan Metrics:**

| Plan | Duration | Tasks | Files |
|------|----------|-------|-------|
| Phase 03-activate-deactivate-remove P1 | 10 min | 3 tasks | 12 files |
| Phase 03 P02 | 44 min | 3 tasks | 17 files |
| Phase 03 P03 | 8 min | 3 tasks | 8 files |
| Phase 04 P01 | 27 min | 3 tasks | 8 files |
| Phase 04 P02 | session | 2 tasks | 9 files |
| Phase 04 P03 | 95 min | 3 tasks | 11 files |
| Phase 04 P04 | 2h 10m | 3 tasks | 15 files |
| Phase 04 P05 | 30 min | 2 tasks | 8 files |
| Phase 02 P03 | 14 min | 2 tasks | 4 files |
| Phase 04 P06 | 95 min | 2 tasks | 9 files |
| Phase 04 P07 | 10 min | 2 tasks | 5 files |

## Accumulated Context

### Decisions

Decisions are logged in PROJECT.md Key Decisions table.
Recent decisions affecting current work:

- [Roadmap]: Granularity coarse → 4 fasi (cluster activate/deactivate + remove/orfani compressi; ordine di ricerca preservato)
- [Roadmap]: SEC-01 → Phase 3 (guardia nel primo comportamento user-facing), SEC-03 → Phase 1 (host client nasce qui), STATE-02 → Phase 4 (enforcement pieno; helper lock in Phase 1)
- [Roadmap]: LIFE-08 ancorata a Phase 2 (validazione nomi osservabile solo via create)
- [Phase 2]: Phase 2: create decisions D-20..D-35 (port scan 2375+, dind auto-TLS, wait-ready 500ms/60s, teardown parziale, nomi regex+63+no-dcontext-)
- [Phase ?]: Phase 2 plans approved
- [Phase 2]: Phase 2 complete; INT-01/CR-01 closed by pull-before-bootstrap gap closure with injected cold-host evidence
- [Phase ?]: Phase 3 plan 1: guard Docker context mutations against all four override variables without leaking values
- [Phase ?]: Phase 3 plan 1: use pinned host SDK for container lifecycle and re-exec plus config read-back for context changes
- [Phase ?]: Remove stops and removes environment containers before helper cleanup and context teardown.
- [Phase ?]: Force remove reconstructs broken state from exact dcontext-name resources.
- [Phase ?]: UAT cleanup restores default and uses default host context for inspection.
- [Phase 03]: Normal remove confirmation runs before teardown and zero-value callback fails closed — Prevents destructive direct lifecycle calls without explicit confirmation while preserving force bypass
- [Phase 03]: Force removal skips confirmation and retains existing guards and teardown order — Explicit non-interactive authority must not regress D-37/D-38/D-39/D-40 recovery
- [Phase ?]: Phase 04-01: use short global reservation plus sorted nonblocking per-environment locks; retain only per-environment locks across long mutation work.
- [Phase ?]: Phase 04-01: guard, validate, derive paths, acquire locks, then construct pinned host for all mutators; list remains lock-free.
- [Phase ?]: Phase 04-01 Task 3: user approved github.com/klauspost/compress v1.19.2 provenance; dependency installation remains deferred to Plan 04-02.
- [Phase ?]: Plan 04-02 uses streaming PAX/zstd with complete inspection before staged extraction.
- [Phase ?]: Required Linux xattr/ACL metadata failures are fatal; helper stdout/stderr stay separated with observed-ID cleanup.
- [Phase ?]: Phase 04-03: export validates stopped/non-current state and source identity before durable temp/fsync/rename commit.
- [Phase ?]: Phase 04-03: import uses immutable descriptor spool, image digest preflight, and ownership-aware normal/force rollback.
- [Phase ?]: Phase 04-03: force import switches away from current target context before old teardown and restores it on rollback.
- [Phase ?]: Plan 04-04: required UAT scenarios use exact t-01..t-26 pass matrix; skip, missing, duplicate, and failed statuses are fatal.
- [Phase ?]: Plan 04-04: WORK-scoped archive/stage/helper cleanup and docker --context default host assertions are mandatory.
- [Phase ?]: 04-05: t-25 compares Docker mount records as sorted destination/source pairs while retaining exact security assertions.
- [Phase ?]: 04-05: registered UAT fixtures use exact ownership-scoped EXIT cleanup; run.sh host-clean detection remains unchanged.
- [Phase ?]: Phase 2 Plan 3: approved D-28 pull resolved image after write-ahead state and before bootstrap; cold-host image absence covered by injected HostOps
- [Phase ?]: Phase 2 Plan 3: pull failure retains creating env.json and performs no cleanup of unobserved resources; later rollback remains observed-ID based
- [Phase ?]: Create uses shared global TryRLock only during short per-environment lock acquisition; non-create mutators retain exclusive AcquireMutationLocks semantics.
- [Phase ?]: ReservePort remains separate from global registry locking and retains selected per-port flock through create success or rollback.
- [Phase ?]: t-22 uses semantic mount-pair comparison while keeping image, privileged, network, digest, and metadata assertions exact
- [Phase ?]: t-22 registers exact fixture ownership and uses status-preserving EXIT cleanup; run.sh remains unchanged

### Pending Todos

None yet.

### Blockers/Concerns

- [Phase 2]: Ricerca flag — decisione TLS finale (SAN entrypoint dind), allocazione porta, storage driver: serve spike su dind reale in planning
- [Phase 4]: Ricerca flag — cleanup stale-state containerd post-import (confidenza MEDIUM), golden test cross-version
- [Phase 1]: Gap ricerca — floor Go ≥1.25.9 (CVE-2026-32288) e SDK moby con negoziazione bounded [1.41, 1.51] (host 20.x): da fissare al planning di Phase 1

## Deferred Items

Items acknowledged and carried forward from previous milestone close:

| Category | Item | Status | Deferred At |
|----------|------|--------|-------------|
| *(none)* | | | |

## Session Continuity

Last session: 2026-08-14T09:26:26.817Z
Stopped at: Completed 04-07-PLAN.md
Resume file: None
