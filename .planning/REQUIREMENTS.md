# Requirements: dcontext

**Defined:** 2026-08-14
**Core Value:** Switchare avanti e indietro tra ambienti Docker isolati e il demone host in modo affidabile e trasparente, senza mai perdere dati né rompere il puntamento al demone.

## v1 Requirements

Requirements for initial release. Each maps to roadmap phases.

### Import

- [x] **IMP-01**: User can import with custom name via `--name <env>` flag
- [x] **IMP-02**: User can import from stdin via pipe (e.g., `rclone cat backup.tar.zstd | docker dcontext import`)
- [x] **IMP-03**: Import from stdin buffers to temp file for archive validation (non-seekable reader support)
- [x] **IMP-04**: Import detects TTY on stdin and warns user instead of hanging

### Export

- [x] **EXP-01**: User can export to stdout via `--stdout` flag (e.g., `docker dcontext export --stdout myenv | rclone rcat remote:backup.tar.zstd`)
- [x] **EXP-02**: Export to stdout sends all status messages to stderr only
- [x] **EXP-03**: Export to stdout handles SIGPIPE gracefully (exit 0 on broken pipe)

### Testing

- [ ] **TST-01**: UAT uses dockerized rclone with temporary local remote
- [ ] **TST-02**: UAT verifies import from stdin (pipe from rclone cat)
- [ ] **TST-03**: UAT verifies export to stdout (pipe to rclone rcat)
- [ ] **TST-04**: UAT cleans up host completely (container, context, temp files, rclone data)

## v2 Requirements

Deferred to future release. Tracked but not in current roadmap.

(None yet)

## Out of Scope

Explicitly excluded. Documented to prevent scope creep.

| Feature | Reason |
|---------|--------|
| Streaming decompress-then-extract | Archive inspection requires seeking; stdin is not seekable. Streaming extraction loses atomicity guarantees. |
| `--stdout` on import | Confusing UX — import reads input, not writes output. Use stdin instead. |
| Inline compression negotiation | Fragile magic byte detection; user should decompress before piping. |

## Traceability

Which phases cover which requirements. Updated during roadmap creation.

| Requirement | Phase | Status |
|-------------|-------|--------|
| IMP-01 | Phase 5 | Complete |
| IMP-02 | Phase 5 | Complete |
| IMP-03 | Phase 5 | Complete |
| IMP-04 | Phase 5 | Complete |
| EXP-01 | Phase 6 | Complete |
| EXP-02 | Phase 6 | Complete |
| EXP-03 | Phase 6 | Complete |
| TST-01 | Phase 7 | Pending |
| TST-02 | Phase 7 | Pending |
| TST-03 | Phase 7 | Pending |
| TST-04 | Phase 7 | Pending — temporarily deferred; requires disposable clean-host `make test-e2e` and `make test-all` evidence |

**Coverage:**

- v1 requirements: 11 total
- Mapped to phases: 11
- Unmapped: 0 ✓

**TST-04 defer note:** Temporary documentation override only; requirement remains pending/unverified. Future closure requires configuring `CLEAN_HOST`, `REPO_DIR`, and `REMOTE_EVIDENCE_DIR`, running `make test-e2e` and `make test-all` on the disposable clean host, and attaching clean-host cleanup evidence plus original-host preservation proof. Do not perform cleanup against current host.

---
*Requirements defined: 2026-08-14*
*Last updated: 2026-08-14 after v1.1 roadmap creation*
