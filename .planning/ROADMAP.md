# Roadmap: dcontext

**Milestone:** v1.1 Import/Export Streaming
**Phases:** 3
**Granularity:** coarse
**Coverage:** 11/11 requirements mapped

---

## Phases

- [x] **Phase 5: Import Streaming** - Name override and stdin import for pipe composition (completed 2026-08-14)
  - [x] 05-01-PLAN.md — SpoolFromReader + cobra stdin/--name wiring + unit tests
- [x] **Phase 6: Stdout Export** - Export to stdout with stderr-only diagnostics (completed 2026-08-14)
- [ ] **Phase 7: Dockerized rclone UAT** - End-to-end round-trip integration testing

---

## Phase Details

### Phase 5: Import Streaming

**Goal:** User can rename environments on import and pipe archives from stdin
**Depends on:** Phase 4 (v1.0)
**Requirements:** IMP-01, IMP-02, IMP-03, IMP-04
**Success Criteria** (what must be TRUE):

  1. User can import with `--name <newname>` to rename environment during import
  2. User can import from stdin via pipe (e.g., `rclone cat backup.tar.zst | docker dcontext import`)
  3. Import from stdin buffers to temp file for archive validation (non-seekable reader support)
  4. Import detects TTY on stdin and warns user instead of hanging

**Plans:** 1/1 plans complete
Plans:

- [x] 05-01-PLAN.md — SpoolFromReader + stdin detection + --name override + unit tests

### Phase 6: Stdout Export

**Goal:** User can export environment archive to stdout for piping to remote storage
**Depends on:** Phase 5
**Requirements:** EXP-01, EXP-02, EXP-03
**Success Criteria** (what must be TRUE):

  1. User can export to stdout with `--stdout` flag and pipe to rclone rcat
  2. All status and progress messages go to stderr only when `--stdout` active
  3. Export handles SIGPIPE gracefully (exit 0 on broken pipe)

**Plans:** 2/2 plans complete

- [x] 06-01-PLAN.md — Explicit stdout export path and SIGPIPE handling
- [x] 06-02-PLAN.md — Command, stream separation, and broken-pipe regression tests

### Phase 7: Dockerized rclone UAT

**Goal:** Automated integration tests exercise full stdin/stdout pipeline with real rclone
**Depends on:** Phase 5, Phase 6
**Requirements:** TST-01, TST-02, TST-03, TST-04
**Success Criteria** (what must be TRUE):

  1. UAT runs rclone in Docker container with temporary local remote
  2. UAT verifies import from stdin (pipe from rclone cat) succeeds
  3. UAT verifies export to stdout (pipe to rclone rcat) succeeds
  4. UAT cleans up host completely — no containers, contexts, temp files, or rclone data remain

**Plans**: TBD

---

## Progress

| Phase | Plans Complete | Status | Completed |
|-------|----------------|--------|-----------|
| 5. Import Streaming | 1/1 | Complete    | 2026-08-14 |
| 6. Stdout Export | 2/2 | Complete    | 2026-08-14 |
| 7. Dockerized rclone UAT | 0/2 | Not started | - |

---

*Generated: 2026-08-14*
