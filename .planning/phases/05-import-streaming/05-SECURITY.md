---
phase: 05
slug: import-streaming
status: verified
threats_open: 0
asvs_level: 1
created: 2026-08-14
---

# Phase 05 — Security

> Per-phase security contract: threat register, accepted risks, and audit trail.

---

## Trust Boundaries

| Boundary | Description | Data Crossing |
|----------|-------------|---------------|
| stdin → SpoolFromReader | Untrusted archive data crosses from external pipe to internal temp file | Archive bytes (potentially malicious tar.zst) |
| --name flag → ValidateName | User-supplied string used as directory and context name | Environment name (path traversal risk) |

---

## Threat Register

| Threat ID | Category | Component | Severity | Disposition | Mitigation | Status |
|-----------|----------|-----------|----------|-------------|------------|--------|
| T-05-01 | Tampering | --name flag | medium | mitigate | create.ValidateName rejects path traversal (regex ^[a-z0-9._-]+$) | closed |
| T-05-02 | Tampering | stdin archive | medium | mitigate | Two-pass Inspect→Extract never skips validation; archive.Inspect validates structure | closed |
| T-05-03 | Denial of Service | TTY stdin | low | mitigate | ModeCharDevice check exits immediately with warning to stderr | closed |
| T-05-04 | Information Disclosure | temp file cleanup | low | mitigate | Same defer os.Remove pattern as SpoolImport; remove flag ensures cleanup on error | closed |
| T-05-SC | Tampering | npm/pip/cargo installs | high | accept | No new packages installed this phase — all dependencies already in go.mod | closed |

*Status: open · closed · open — below high threshold (non-blocking)*
*Severity: critical > high > medium > low — only open threats at or above workflow.security_block_on count toward threats_open*
*Disposition: mitigate (implementation required) · accept (documented risk) · transfer (third-party)*

---

## Accepted Risks Log

| Risk ID | Threat Ref | Rationale | Accepted By | Date |
|---------|------------|-----------|-------------|------|
| AR-05-01 | T-05-SC | No new packages installed — all dependencies already in go.mod | orchestrator | 2026-08-14 |

*Accepted risks do not resurface in future audit runs.*

---

## Security Audit Trail

| Audit Date | Threats Total | Closed | Open | Run By |
|------------|---------------|--------|------|--------|
| 2026-08-14 | 5 | 5 | 0 | orchestrator (L1 short-circuit) |

---

## Sign-Off

- [x] All threats have a disposition (mitigate / accept / transfer)
- [x] Accepted risks documented in Accepted Risks Log
- [x] `threats_open: 0` confirmed
- [x] `status: verified` set in frontmatter

**Approval:** verified 2026-08-14
