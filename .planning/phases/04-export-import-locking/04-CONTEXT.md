# Phase 4: Export, Import & Locking - Context

**Gathered:** 2026-08-13
**Status:** Ready for planning

<domain>
## Phase Boundary

Deliver reliable export/import of persistent dind environments as safe tar.zstd archives, plus concurrency protection for every mutating dcontext command. Archive validation, atomic replacement, tar-slip prevention, metadata fidelity, and fail-fast lock behavior are in scope. New lifecycle capabilities or non-Linux support are out of scope.

</domain>

<decisions>
## Implementation Decisions

### Archive format and fidelity
- **D-41:** Archive uses a single validated top-level `<name>/` root. Import derives environment identity from this root name and rejects malformed or mismatched identity before writes.
- **D-42:** Existing `env.json` remains authoritative archive metadata; no second manifest is required. Import validates schema and identity from `env.json`.
- **D-43:** Export/import preserve complete filesystem content plus modes, ownership, timestamps, extended attributes, and ACLs using PAX-compatible tar handling.
- **D-44:** Export output keeps roadmap contract `<name>-<UTC-timestamp>.tar.zst`, written to a temporary file then atomically renamed.
- **D-45:** Export includes the entire environment directory, including `env.json`, persisted certificates, and all dind data.

### Export lifecycle
- **D-46:** Export requires the environment container to be stopped.
- **D-47:** Export also fails when current Docker context is `dcontext-<name>`, even if the container is stopped or state is inconsistent. Export must not silently switch context.
- **D-48:** Export failure leaves environment stopped and otherwise unchanged; no best-effort restart or context restoration is attempted.

### Import replacement and validation
- **D-49:** Import derives name from the archive root `<name>/`, validates it with existing name rules, and cross-checks `env.json` name.
- **D-50:** Normal import fails before mutation when environment name already exists. No prompt or merge behavior.
- **D-51:** `import --force` performs atomic replacement: validate and stage archive in a temporary directory, then replace old data/resources with rollback protection. Direct in-place overlay is forbidden.
- **D-52:** Archive integrity, zstd validity, entry listing, tar-slip/path/device/link safety, schema/name, and free-space checks complete before any host/context/registry mutation.

### Concurrency and locking
- **D-53:** All mutating commands acquire locks; read-only commands such as list remain lock-free.
- **D-54:** Canonical acquisition order is global `~/.dcontext/.lock` first, then per-environment lock. Multi-environment operations acquire environment locks in lexical name order.
- **D-55:** Per-environment acquisition is non-blocking. Busy lock returns stable error `environment '<name>' is busy` and performs no mutation. All locks already acquired are released on failure.

### Claude's Discretion
- Exact tar/zstd Go implementation and dependency selection, provided archive behavior stays streaming and metadata-safe.
- Exact temporary-directory naming, fsync details, rollback journal shape, and lock file placement below the decided global/per-environment semantics.
- Exact CLI flag spelling for import force if existing command conventions require it; preserve explicit `--force` behavior.

</decisions>

<canonical_refs>
## Canonical References

**Downstream agents MUST read these before planning or implementing.**

### Phase contract and requirements
- `.planning/ROADMAP.md` §Phase 4: Export, Import & Locking — goal, requirements, and success criteria.
- `.planning/REQUIREMENTS.md` — LIFE-06, LIFE-07, SEC-04, STATE-02 and traceability.
- `.planning/PROJECT.md` — persistence, export, platform, testing, and host-clean constraints.
- `.planning/config.json` — automated test, host-clean, security, and workflow gates.

### Existing state and lifecycle patterns
- `.planning/phases/03-activate-deactivate-remove/03-CONTEXT.md` — prior lifecycle decisions and reusable artifacts.
- `.planning/phases/03-activate-deactivate-remove/03-VERIFICATION.md` — verified lifecycle/security baseline.
- `internal/registry/env.go` — authoritative env.json schema and persisted fields.
- `internal/registry/write.go` — atomic temp/fsync/rename state-write pattern.
- `internal/registry/lock.go` — existing global flock helper and Phase 4 lock handoff.
- `internal/lifecycle/remove.go` — safe teardown ordering and helper data cleanup.
- `internal/dockerops/remove_dir.go` — root-owned directory cleanup through helper container.
- `internal/contextops/reexec.go` — argument-safe Docker CLI re-exec seam.
- `scripts/uat/lib.sh` — isolated HOME, root cleanup, and host-clean test harness.
- `scripts/uat/run.sh` — full automated UAT runner and cleanup contract.

</canonical_refs>

<code_context>
## Existing Code Insights

### Reusable Assets
- `registry.Env`, `registry.WriteEnv`, and `registry.AcquireGlobalLock` provide authoritative metadata, atomic state writes, and the global lock foundation.
- `dockerops.Host` exposes pinned host-daemon operations and helper-container data removal.
- `contextops` re-executes Docker context mutations instead of writing Docker config files directly.
- `scripts/uat/lib.sh` provides isolated HOME, `root_clean`, daemon checks, and self-cleaning UAT conventions.

### Established Patterns
- Mutating lifecycle commands use explicit pinned host clients, guard Docker override variables, and acquire the global lock.
- State updates use temp + fsync + rename; failed external operations preserve recoverable prior state.
- Docker context operations use CLI re-exec plus config read-back; no ambient `FromEnv` client is permitted on lifecycle paths.
- Every new user-facing behavior requires automated unit and/or `scripts/uat/t-*.sh` coverage, with `human_judgment: false` and host-clean verification.

### Integration Points
- Add export/import lifecycle orchestration beside `internal/lifecycle`, reusing registry, dockerops, contextops, and create validators.
- Add Cobra commands under `cmd/dcontext` and register them in the existing root command.
- Extend all mutating command lock acquisition without locking read-only list/reconcile paths.
- Extend UAT runner scenarios and `make test-all` gates while preserving isolated HOME and host-clean assertions.

</code_context>

<specifics>
## Specific Ideas

- Normal export is intentionally conservative: users must deactivate and stop the environment first; no hidden context switching or automatic restart.
- Normal import is fail-before-mutation on name collision. `--force` is explicit authority for atomic replacement, not an in-place merge.
- Confirmation/interactive behavior is not desired for import collision; deterministic command errors are preferred.
- Busy lock errors must be script-friendly and deterministic rather than indefinite waits.

</specifics>

<deferred>
## Deferred Ideas

None — discussion stayed within phase scope.

</deferred>

---

*Phase: 04-export-import-locking*
*Context gathered: 2026-08-13*
