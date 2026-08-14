# Project Retrospective

## Milestone: v1.0 — Core dind Environments

**Shipped:** 2026-08-14
**Phases:** 4 | **Plans:** 15 | **Tasks:** 31

### What Was Built

- Installable Docker CLI plugin with atomic registry and live-reconciled list.
- Version-paired, TLS-secured persistent dind create flow with observed-resource rollback.
- Reliable activate/deactivate/remove lifecycle with env-var guards and broken-state recovery.
- Streaming PAX/zstd export/import with xattr/ACL safety, atomic replacement, rollback, and locking.
- Strict automated UAT t-01..t-26 with host/work cleanup.

### What Worked

- Consumer-side interfaces enabled deterministic failure injection and daemon-free unit tests.
- Gap closure plans caught cross-phase defects that isolated phase verification missed.
- Strict result matrices and ownership-scoped cleanup prevented stale Docker fixtures from being certified.

### What Was Inefficient

- Phase completion metadata and verification freshness drifted across late gap closures.
- Docker runtime ordering made serialized mount assertions flaky until semantic comparison was added.
- Independent create concurrency exposed hidden reliance on whole-pipeline global locking.

### Patterns Established

- Guard → validate → lock → pinned host/context mutation.
- Write-ahead state plus ownership-aware rollback.
- Immutable archive inspection before staged extraction and atomic swap.
- Global short reservation, per-environment fail-fast locks, durable per-port locks.

### Key Lessons

- Cross-phase integration audit must run after every late gap closure.
- Docker collection output is not ordered API data; compare semantic records.
- Cold-host image availability must be tested through injected image-absent seams, not cached-host happy paths.

### Technical Debt

- Normalize legacy SUMMARY requirement metadata.
- Remove or consume unused seams (`HostVersion`, `RunOptions.Archive.Inspect`).
- Decide whether to close optional physical cold-host confirmation and formatting housekeeping.
