# Phase 7: Dockerized rclone UAT - Context

**Gathered:** 2026-08-14
**Status:** Ready for planning

<domain>
## Phase Boundary

Add automated end-to-end UAT using Dockerized rclone and a temporary local remote. Prove the Phase 5 stdin import and Phase 6 stdout export flows through real `rclone cat` and `rclone rcat`, while leaving no containers, Docker contexts, environment directories, temporary files, or rclone data behind.

</domain>

<decisions>
## Implementation Decisions

### rclone Topology
- **D-01:** Use one ephemeral rclone container per scenario, with a bind-mounted temporary directory configured as its local remote. Invoke `rclone cat` and `rclone rcat` through that container rather than requiring a host rclone installation.
- **D-02:** Keep the container lifecycle owned by the scenario and remove it in an EXIT trap; runner-wide post-cleanup remains an independent safety net.

### Fixture Strategy
- **D-03:** Create the source environment through the dcontext CLI, not a handcrafted archive fixture. This exercises realistic archive creation, metadata, and environment naming before transport testing.
- **D-04:** Use deterministic fixture content written into the CLI-created environment so import and export assertions can compare known files and metadata.

### Cleanup and Isolation
- **D-05:** Every scenario uses an ownership ledger and EXIT/signal traps to remove only resources it created, then asserts owned resources are gone.
- **D-06:** Preserve shared runner preflight and post-cleanup checks as a second independent host-cleanliness gate.
- **D-07:** Use isolated temporary `HOME`, Docker context names, environment names, rclone remote data, and temp paths per scenario; never touch pre-existing resources.

### Test Scope
- **D-08:** Cover both required transport directions: `rclone cat` feeding `docker dcontext import`, and `docker dcontext export --stdout` feeding `rclone rcat`.
- **D-09:** Keep real rclone/Docker orchestration in Phase 7. Unit tests and local lifecycle behavior remain owned by Phases 5 and 6.

### Claude's Discretion
- Exact rclone image tag, provided it is pinned and available in the test environment.
- Whether one scenario covers both directions or separate scripts cover import and export, provided each requirement maps to an executable script.
- Exact fixture file names and byte contents, provided assertions prove round-trip data integrity.

</decisions>

<canonical_refs>
## Canonical References

**Downstream agents MUST read these before planning or implementing.**

- `.planning/PROJECT.md` — testing contract, Linux/Docker constraints, host-clean requirements
- `.planning/REQUIREMENTS.md` — TST-01 through TST-04
- `.planning/ROADMAP.md` — Phase 7 goal and success criteria
- `scripts/uat/lib.sh` — shared UAT isolation and cleanup helpers
- `scripts/uat/run.sh` — scenario registration, preflight, result validation, post-cleanup
- `scripts/uat/t-22-export-import-roundtrip.sh` — existing export/import UAT pattern
- `scripts/uat/t-24-export-preconditions.sh` — existing export scenario pattern
- `Makefile` — `test-e2e`, `test-all`, and runner contracts
- `cmd/dcontext/import.go` — Phase 5 stdin import CLI behavior
- `cmd/dcontext/export.go` — Phase 6 stdout export CLI behavior

</canonical_refs>

<code_context>
## Existing Code Insights

### Reusable Assets
- `scripts/uat/lib.sh` provides isolated HOME setup, plugin build/install, Docker context helpers, cleanup, and assertions.
- `scripts/uat/run.sh` centrally enumerates required scenarios and enforces exact pass records plus host cleanup.
- Existing round-trip and export-precondition scenarios provide command sequencing and fixture patterns.

### Established Patterns
- Scenario scripts are standalone Bash files named `t-XX-*.sh`.
- Scenarios refuse to touch pre-existing resources and clean owned resources via traps.
- Required scenarios return non-zero on failure; exit 77 is forbidden by the runner.
- Results are recorded by the shared runner and validated as an exact scenario matrix.

### Integration Points
- Add Phase 7 scenario scripts to `scripts/uat/run.sh` expected IDs and execution loop.
- Use the built plugin installed into an isolated Docker CLI plugin directory.
- Run rclone commands in the pinned ephemeral container with the temporary local remote bind-mounted at a known path.

</code_context>

<specifics>
## Specific Ideas

- Validate imported fixture content after `rclone cat | docker dcontext import`.
- Validate exported archive by feeding `docker dcontext export --stdout` into `rclone rcat`, then import or inspect it through the CLI to prove archive integrity.
- Assert no status text appears in the archive path indirectly by requiring successful rclone storage and subsequent import.

</specifics>

<deferred>
## Deferred Ideas

- Multi-node rclone service topology — separate infrastructure phase if needed.
- Testing remote backends other than the temporary local remote.
- Host-installed rclone support.

</deferred>

---

*Phase: 7-Dockerized rclone UAT*
*Context gathered: 2026-08-14*
