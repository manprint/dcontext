# Roadmap: dcontext

## Milestones

- [x] **v1.0 Core dind Environments** — Phases 1-4, shipped 2026-08-14

## Phases

<details>
<summary>v1.0 Core dind Environments — SHIPPED 2026-08-14</summary>

- [x] Phase 1: Scaffold, Registry & List — 2/2 plans, completed 2026-08-13
- [x] Phase 2: Create & Version Pairing — 3/3 plans, completed 2026-08-14
- [x] Phase 3: Activate, Deactivate & Remove — 3/3 plans, completed 2026-08-13
- [x] Phase 4: Export, Import & Locking — 7/7 plans, completed 2026-08-14

</details>

## Backlog

### Phase 999.1: Follow-up — CR-01 fresh-host bootstrap ordering (BACKLOG)

**Goal:** Confirm `dcontext create` succeeds on a host where the resolved dind image is not cached.
**Source phase:** Phase 2 — Create & Version Pairing
**Deferred at:** 2026-08-13 (Phase 2 verification — CR-01)
**Reason:** Superseded by pull-before-bootstrap implementation and deterministic injected cold-image coverage; retained as optional physical-host confirmation.
**Action:** On a host without `docker:29.7.2-dind` cached, run `docker dcontext create env-x`; expect exit 0, `env.json` reaches `running`, context TLS-reachable.

---

For full historical phase details, see `.planning/milestones/v1.0-ROADMAP.md`.
