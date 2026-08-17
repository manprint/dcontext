---
gsd_state_version: 1.0
milestone: v1.3
milestone_name: custom-image
current_phase: 12
current_phase_name: Create Pipeline Branch and CLI Surface
status: planning
stopped_at: Phase 12 planned (2 plans, waves 1-2)
last_updated: "2026-08-17T20:11:28.058Z"
last_activity: 2026-08-17
last_activity_desc: Phase 11 complete, transitioned to Phase 12
progress:
  total_phases: 2
  completed_phases: 1
  total_plans: 3
  completed_plans: 2
---

Total Phases: 3
---

# State: dcontext

## Project Reference

**Core Value:** Switchare avanti e indietro tra ambienti Docker isolati e il demone host in modo affidabile e trasparente, senza mai perdere dati né rompere il puntamento al demone.

**Current Focus:** Phase 11 — curated-image-map-resolution-contract

## Current Position

Phase: 12 — Create Pipeline Branch and CLI Surface
Plan: Not started
Status: Ready to plan
Last activity: 2026-08-17 — Phase 11 complete, transitioned to Phase 12

## Milestone Progress

| Phase | Status | Plans |
|-------|--------|-------|
| 8. Logging contract and construction | Complete | 1/1 |
| 9. Command/orchestration instrumentation | Complete | 1/1 |
| 10. Helper isolation and help acceptance | Complete | 1/1 |
| 11. Curated Image Map and Resolution Contract | Complete | 1/1 |
| 12. Create Pipeline Branch and CLI Surface | Planned | 0/2 |
| 13. Custom-Image UAT and Quality Gates | Not started | 0/0 |

## Performance Metrics

- Phases completed: 3/3
- Plans completed: 3/3
- Requirements satisfied: 34/34

**Per-Plan Metrics:**

| Plan | Duration | Tasks | Files |
|------|----------|-------|-------|
| Phase 06 P02 | 18 min | 4 tasks | 6 files |
| Phase 06 P02 | 20min | 4 tasks | 7 files |
| Phase 07 P01 | 1 session | 3 tasks | 4 files |
| Phase 11 P01 | 12 min | 2 tasks | 3 files |
| Phase 12 P01 | 15 | 2 tasks | 3 files |

## Accumulated Context

### Decisions

- v1.0 shipped: 4 phases, 15 plans, 31 tasks, 18/18 requirements
- v1.1 phase numbering continues from v1.0 (Phase 5+)
- Research confirmed HIGH confidence — no new dependencies needed
- Existing archive package already handles non-seekable readers via spooling
- [Phase 6]: Phase 6 streams explicit stdout archives through injectable writers and scopes SIGPIPE cleanup.
- [Phase 7]: Stdin import uses zero positional arguments; archive metadata supplies environment name.
- v1.2 phase numbering continues from v1.1 at Phase 8.
- v1.2 uses invocation-scoped stdlib `log/slog` on stderr; helper mode remains protocol-only.
- v1.2 help is declarative Cobra metadata and must not contact Docker or mutate state.
- Roadmap groups contract/configuration, instrumentation/streams, and help/quality gates into Phases 8-10.
- [Phase 11]: Curated image map locked as unexported accessor-only code constant in internal/create/custom.go (single source of truth); exact case-sensitive validation with choices-listing error (CIM-03); refs pinned 1.0.3 (CIM-08); distribution/reference v0.6.0 promoted to direct require (test-only); digest-pin + import-substitution policy records locked for Phase 12.

### Todos

- None.

### Blockers

- None.

### Quick Tasks Completed

| # | Description | Date | Commit | Directory |
|---|-------------|------|--------|-----------|
| 260817-oi4 | Fix JSON output formatting in docker dcontext commands: blank line after command output, pretty-printed JSON, blank line after JSON | 2026-08-17 | 1f744bf | [260817-oi4-fix-json-output-formatting-in-docker-dco](./quick/260817-oi4-fix-json-output-formatting-in-docker-dco/) |
| 260817-ouf | Pretty-print slog JSON log output on stderr with indented formatting and a trailing blank line after each log record | 2026-08-17 | 6289614 | [260817-ouf-pretty-print-slog-json-log-output-on-std](./quick/260817-ouf-pretty-print-slog-json-log-output-on-std/) |
| 260817-pob | Fix duplicated command description in docker dcontext CLI plugin --help output | 2026-08-17 | a8417d9 | [260817-pob-fix-duplicated-command-description-in-do](./quick/260817-pob-fix-duplicated-command-description-in-do/) |

### Roadmap Evolution

- Phase 7 removed: Phase 7 fully reset and replanned from scratch; tST-04 deferral quick task 260814-te0 preserved.
- Phase 7 edited: Phase 7 recreated from scratch: dockerized rclone stdin/stdout UAT; removed stale t-27/t-28/run.sh/run-strict-regression scripts

## Session Continuity

**Last session:** 2026-08-17T20:05:26.646Z
**Stopped at:** Phase 12 planned (2 plans, waves 1-2)
**Resume file:** None

**Last action:** Phase 11 plan 11-01 executed — 2 tasks committed (78fc5a4, c771cac), full suite green
**Next step:** Phase 11 verification, then plan Phase 12 (create pipeline branch + CLI surface)

## Operator Next Steps

- Start the next milestone with /gsd-new-milestone

## Deferred Items

Items acknowledged and deferred at milestone close on 2026-08-15:

| Category | Item | Status |
|----------|------|--------|
| debug | create-concurrent-regression | diagnosed |
| debug | t25-mount-order-cleanup | diagnosed |
| verification | TST-04 clean-host evidence | accepted gap; environment-blocked |
