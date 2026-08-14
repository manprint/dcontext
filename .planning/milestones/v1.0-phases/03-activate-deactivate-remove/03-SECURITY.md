---
phase: 03
slug: activate-deactivate-remove
status: verified
threats_open: 0
asvs_level: 1
created: 2026-08-13
---

# Phase 03 — Security

## Trust Boundaries

| Boundary | Description | Data Crossing |
|----------|-------------|---------------|
| Lifecycle to host daemon | Lifecycle commands use the explicitly pinned host Docker socket. | Container names, lifecycle commands |
| Lifecycle to Docker context store | Context mutations re-exec Docker CLI and verify config-store read-back. | Context names, currentContext |
| Plugin to environment data | Root-owned dind data is removed through a short-lived helper container. | Environment directory path |
| Process environment to lifecycle | Docker override variables can supersede context selection and are rejected for mutations. | Variable names only; values are not emitted |

## Threat Register

| Threat ID | Category | Component | Severity | Disposition | Mitigation | Status |
|-----------|----------|-----------|----------|-------------|------------|--------|
| T-03-01 | Spoofing | Guard (D-37) | high | mitigate | Four-variable guard runs before lifecycle state reads/mutation; unit and t-18 coverage. | closed |
| T-03-02 | Tampering | Deactivate (D-36) | high | mitigate | previousContext is captured before switching; restore uses recorded target, verifies context use, and state writes preserve prior state on failed stop. | closed |
| T-03-03 | Tampering | Activate A9 no-op | medium | mitigate | Running environment with matching current context returns without restart or context mutation; unit coverage. | closed |
| T-03-04 | Repudiation | PreviousContext (D-12) | medium | mitigate | First activation records previousContext atomically in env.json; t-15/t-16 and lifecycle tests cover restore. | closed |
| T-03-05 | Information disclosure | Context-use errors | low | mitigate | Diagnostics go to stderr and guard errors omit Docker override values; unit and t-18 coverage. | closed |
| T-03-06 | Elevation | Remove current context | high | mitigate | Remove switches to default before context removal; t-20 and ordering tests cover this path. | closed |
| T-03-07 | Tampering | Root-owned data cleanup | high | mitigate | Helper container removes bind-mounted data only after stop/remove; t-17/t-19 and host-clean gate pass. | closed |
| T-03-08 | Repudiation | Remove confirmation | medium | mitigate | Running removal blocks without --force; force path is explicit and namespace-scoped; unit and t-20 coverage. | closed |
| T-03-09 | Information disclosure | Guard error | low | mitigate | Error lists variable names and unset hint without endpoint or certificate values; unit and t-18 coverage. | closed |
| T-03-10 | Spoofing | Deactivate restore | medium | mitigate | Manual context changes warn, recorded previousContext remains restore target, and context use is read-back verified. | closed |

## Accepted Risks Log

No accepted risks.

## Security Audit Trail

| Audit Date | Threats Total | Closed | Open | Run By |
|------------|---------------|--------|------|--------|
| 2026-08-13 | 10 | 10 | 0 | OpenCode inline audit + unit/e2e gates |

## Sign-Off

- [x] All threats have a disposition (mitigate / accept / transfer)
- [x] Accepted risks documented in Accepted Risks Log
- [x] `threats_open: 0` confirmed
- [x] `status: verified` set in frontmatter

**Approval:** verified 2026-08-13
