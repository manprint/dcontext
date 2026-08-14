# Phase 7 Discussion Log

**Date:** 2026-08-14
**Phase:** 07 — Dockerized rclone UAT

## Decisions

| Area | Selection | Notes |
|------|-----------|-------|
| rclone topology | Single rclone container | One ephemeral container per scenario, bind-mounted local remote. |
| fixture strategy | CLI-created environment | Realistic dcontext workflow with deterministic fixture content. |
| cleanup | Both | Scenario ownership ledger/traps plus shared runner preflight/post-cleanup. |

## Deferred

- Multi-node rclone service topology.
- Remote backends other than temporary local remote.
- Host-installed rclone support.
