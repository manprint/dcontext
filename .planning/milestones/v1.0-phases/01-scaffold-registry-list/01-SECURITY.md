---
phase: 01-scaffold-registry-list
type: security
asvs_level: 1
block_on: high
threats_open: 0
register_authored_at_plan_time: true
audited_at: 2026-08-13
---

# Phase 1 — Security Audit: Scaffold, Registry & List

**Verdict:** SECURED
**Threats Closed:** 12/12
**ASVS Level:** 1 (mitigation presence verified at the cited boundary)
**Block threshold:** high (only high/critical open threats gate shipping)

## Summary

Threat register authored at plan time in both 01-01-PLAN.md and 01-02-PLAN.md (`<threat_model>` blocks) and carried through execution. All 12 threats verified against the implemented code at repo root. The two high-severity threats (T-01-01 registry tampering, T-02-01 wrong-daemon host ops) are mitigated by construction and confirmed by grep evidence — not by documentation alone.

## Threat Verification

| Threat ID | Category | Severity | Disposition | Status | Evidence |
|-----------|----------|----------|-------------|--------|----------|
| T-01-01 | Tampering | high | mitigate | CLOSED | `internal/registry/write.go:22,32,39,42-47` — same-dir `os.CreateTemp` (Go stdlib creates with mode 0600) → `f.Sync()` → `os.Rename` → dir `d.Sync()`; `internal/registry/scan.go:49-56` — corrupt/unreadable env.json maps to `Entry.Err` (partial), never panic; scan path contains zero write calls — no auto-rewrite (D-13) |
| T-01-02 | Repudiation (functional) | medium | mitigate | CLOSED | `cmd/dcontext/list.go:92` — hints via `cmd.ErrOrStderr()`; `:95-103` — stdout only via RenderTable/RenderJSON/RenderQuiet; grep `fmt.Println\|os.Stdout\|os.Stderr` over `cmd/` + `internal/` → 0 hits; `internal/list/render.go` writes only to passed `io.Writer` |
| T-01-03 | Elevation (path traversal) | low | mitigate | CLOSED | `internal/registry/scan.go:48` — `filepath.Join(root, name, "env.json")`; no string-concatenated paths |
| T-01-04 | Tampering | low | accept | CLOSED | Acceptance reasoning holds: `Makefile:14` `install -m 755` into user-owned `~/.docker/cli-plugins/`, overwrite-on-update (D-16) — standard Docker CLI plugin trust contract |
| T-01-SC | Tampering (supply chain) | low | accept | CLOSED | Acceptance reasoning holds: `go.mod:5-11` — exactly the 5 pinned exact-version requires; `go.sum` present (commit-locked); deps pre-audited Approved in 01-RESEARCH Package Legitimacy Audit |
| T-02-01 | Spoofing / Tampering | high | mitigate | CLOSED | `internal/dockerops/client.go:19,28` — `const hostSocket = "unix:///var/run/docker.sock"`, single constructor `client.New(client.WithHost(hostSocket))`; grep `FromEnv\|dockerCLI\.Client()` over `internal/` → 0 hits (gate exit 1); only `client.New` in all of `internal/` (dockerops.go delegates, container.go/size.go take client as arg) |
| T-02-02 | Tampering / RCE | medium | mitigate | CLOSED | `internal/contextops/reexec.go:28-33` — `exec.CommandContext(ctx, bin, args...)` args slice, ReexecEnvvar first then "docker" fallback; grep `sh\s+-c\|/bin/sh` over `internal/contextops/` → 0 hits |
| T-02-03 | Tampering (data) | medium | mitigate | CLOSED | `internal/list/list.go:47-111` — Compose is read-only (D-12): no write calls anywhere in `internal/list/`; `scan.go` read-only; hints only, never state rewrite (D-13) |
| T-02-04 | Repudiation (functional) | medium | mitigate | CLOSED | `cmd/dcontext/list.go:91-93` — all hints to stderr; stdout strictly render path; UAT test 6 (`--format json \| jq .` parses) and smoke verified purity |
| T-02-05 | Elevation (path traversal) | low | mitigate | CLOSED | `internal/registry/scan.go:48` + `cmd/dcontext/list.go:63` — `filepath.Join` only; context lookup is args-slice reexec (no path building) |
| T-02-06 | Tampering | low | accept | CLOSED | Same trust boundary as T-01-04 (user-owned plugin dir, `Makefile:14`); acceptance reasoning holds |
| T-02-SC | Tampering (supply chain) | low | accept | CLOSED | No new packages introduced in 01-02 (SUMMARY tech-stack `added: []`); go.mod pinned set unchanged from 01-01 |

## Accepted Risks (documented)

- **T-01-04 / T-02-06 (plugin binary):** `~/.docker/cli-plugins/` is user-owned; whoever can write there controls the plugin. This is the standard Docker CLI plugin trust contract and the documented trust boundary. Ship mode 0755, overwrite-on-update.
- **T-01-SC / T-02-SC (supply chain):** 5 direct deps pinned to exact versions with go.sum lock; source-audited at plan time (01-RESEARCH Package Legitimacy Audit). Transitive tree (moby/moby/api v1.55.0 etc.) resolved by `go mod tidy` and locked by go.sum.

## Unregistered Flags

None — both SUMMARY.md `## Threat Flags` sections report no new attack surface; all introduced surface maps to the plan-time register (T-01-01..04, T-01-SC, T-02-01..06, T-02-SC).

## Notes

- Verified at ASVS L1 (grep-level presence in cited files) per config. No L2/L3 boundary tracing performed; block_on=high, no high-severity threat open.
- Go `os.CreateTemp` guarantees mode 0600 (stdlib behavior), satisfying the V4 world-writable constraint without an explicit chmod.
- SEC-03 grep gate (`FromEnv|dockerCLI.Client()` in internal/) was part of every 01-02 task verify and is independently re-confirmed here: 0 hits.
