# Requirements: dcontext

**Defined:** 2026-08-14
**Core Value:** Switchare avanti e indietro tra ambienti Docker isolati e il demone host in modo affidabile e trasparente, senza mai perdere dati né rompere il puntamento al demone.

## v1 Requirements

Requirements for initial release. Each maps to roadmap phases.

### Import

- [ ] **IMP-01**: User can import with custom name via `--name <env>` flag
- [ ] **IMP-02**: User can import from stdin via pipe (e.g., `rclone cat backup.tar.zstd | docker dcontext import`)
- [ ] **IMP-03**: Import from stdin buffers to temp file for archive validation (non-seekable reader support)
- [ ] **IMP-04**: Import detects TTY on stdin and warns user instead of hanging

### Export

- [ ] **EXP-01**: User can export to stdout via `--stdout` flag (e.g., `docker dcontext export --stdout myenv | rclone rcat remote:backup.tar.zstd`)
- [ ] **EXP-02**: Export to stdout sends all status messages to stderr only
- [ ] **EXP-03**: Export to stdout handles SIGPIPE gracefully (exit 0 on broken pipe)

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
| IMP-01 | Phase 5 | Pending |
| IMP-02 | Phase 5 | Pending |
| IMP-03 | Phase 5 | Pending |
| IMP-04 | Phase 5 | Pending |
| EXP-01 | Phase 6 | Pending |
| EXP-02 | Phase 6 | Pending |
| EXP-03 | Phase 6 | Pending |
| TST-01 | Phase 7 | Pending |
| TST-02 | Phase 7 | Pending |
| TST-03 | Phase 7 | Pending |
| TST-04 | Phase 7 | Pending |

**Coverage:**
- v1 requirements: 11 total
- Mapped to phases: 11
- Unmapped: 0 ✓

---
*Requirements defined: 2026-08-14*
*Last updated: 2026-08-14 after v1.1 roadmap creation*
