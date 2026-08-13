---
gsd_state_version: 1.0
milestone: v1.0
milestone_name: Core dind Environments
current_phase: 1
current_phase_name: Scaffold, Registry & List
status: planning
stopped_at: Phase 1 executed (2/2 plans, all green)
last_updated: "2026-08-13T09:50:12.286Z"
last_activity: 2026-08-13
last_activity_desc: Phase 1 plans creati (01-01 tracer contract+registry, 01-02 list reconcile live)
progress:
  total_phases: 1
  completed_phases: 1
  total_plans: 2
  completed_plans: 2
---

# Project State

## Project Reference

See: .planning/PROJECT.md (updated 2026-08-13)

**Core value:** Switchare avanti e indietro tra ambienti Docker isolati e il demone host in modo affidabile e trasparente, senza mai perdere dati né rompere il puntamento al demone.
**Current focus:** Phase 1 — Scaffold, Registry & List

## Current Position

Phase: 1 of 4 (Scaffold, Registry & List)
Plan: — (planning not started)
Status: Ready to plan
Last activity: 2026-08-13 — Roadmap v1.0 creato (4 fasi, 18/18 requisiti mappati)

Progress: [██████████] 100%

## Performance Metrics

**Velocity:**

- Total plans completed: 0
- Average duration: —
- Total execution time: —

**By Phase:**

| Phase | Plans | Total | Avg/Plan |
|-------|-------|-------|----------|
| - | - | - | - |

**Recent Trend:**

- Last 5 plans: —
- Trend: —

*Updated after each plan completion*

## Accumulated Context

### Decisions

Decisions are logged in PROJECT.md Key Decisions table.
Recent decisions affecting current work:

- [Roadmap]: Granularity coarse → 4 fasi (cluster activate/deactivate + remove/orfani compressi; ordine di ricerca preservato)
- [Roadmap]: SEC-01 → Phase 3 (guardia nel primo comportamento user-facing), SEC-03 → Phase 1 (host client nasce qui), STATE-02 → Phase 4 (enforcement pieno; helper lock in Phase 1)
- [Roadmap]: LIFE-08 ancorata a Phase 2 (validazione nomi osservabile solo via create)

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

Last session: 2026-08-13T09:50:12.279Z
Stopped at: Phase 1 executed (2/2 plans, all green)
Resume file: .planning/phases/01-scaffold-registry-list/01-02-SUMMARY.md
