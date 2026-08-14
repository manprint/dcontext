# Phase 6: Stdout Export - Context

**Gathered:** 2026-08-14
**Status:** Ready for planning

<domain>
## Phase Boundary

Add `--stdout` flag to export command to write archive to stdout for piping to remote storage (rclone rcat). All status messages go to stderr when `--stdout` is active. Handle SIGPIPE gracefully.

</domain>

<decisions>
## Implementation Decisions

### --stdout Flag Design
- **D-01:** Explicit `--stdout` flag, not auto-detect — `docker dcontext export --stdout myenv | rclone rcat remote:backup.tar.zst` — **Reversibility:** reversible — can add auto-detect later, but explicit flag is clearer intent
- **D-02:** When `--stdout` active, archive written to os.Stdout, no output file created — **Reversibility:** reversible — can add --output flag later

### Stderr Message Routing
- **D-03:** When `--stdout` active, ALL status messages go to stderr including final "exported to" confirmation — **Reversibility:** reversible — can suppress messages later if needed
- **D-04:** When `--stdout` NOT active, current behavior unchanged (timestamped file in outputDir) — **Reversibility:** N/A — no change

### SIGPIPE Handling
- **D-05:** Exit 0 on SIGPIPE when writing to stdout — broken pipe is normal when downstream (rclone) finishes early — **Reversibility:** reversible — can change exit code later
- **D-06:** Use `signal.Notify` for SIGPIPE on Linux — write archive, detect broken pipe, exit cleanly — **Reversibility:** reversible — can add retry/progress later

### Output File Naming
- **D-07:** Keep current timestamped naming when not using `--stdout` — `myenv-20260814T120000Z.tar.zst` — **Reversibility:** N/A — existing behavior preserved

### Claude's Discretion
- Stderr message wording for export status — follow existing convention
- SIGPIPE detection timing — after Pack completes, during write to stdout

</decisions>

<canonical_refs>
## Canonical References

**Downstream agents MUST read these before planning or implementing.**

### Export Implementation
- `cmd/dcontext/export.go` — Current export command: cobra setup, args validation, Export call
- `internal/lifecycle/export.go` — Export lifecycle: Export function (lines 19-106), validation, Pack call
- `internal/lifecycle/export_test.go` — Export tests for reference pattern

### Archive Package
- `internal/archive/` — Archive pack/inspect/extract — handles non-seekable readers (relevant for stdout)

### Import Reference (Phase 5)
- `cmd/dcontext/import.go` — Import command with stdin detection pattern (lines 30-40)
- `internal/lifecycle/import.go` — SpoolFromReader for non-seekable readers

### Project Context
- `.planning/PROJECT.md` — Project context, constraints, testing contract
- `.planning/REQUIREMENTS.md` — EXP-01, EXP-02, EXP-03 requirements for this phase
- `.planning/ROADMAP.md` — Phase 6 goal, success criteria, dependencies

</canonical_refs>

<code_context>
## Existing Code Insights

### Reusable Assets
- `lifecycle.Export()`: Full export pipeline. Accepts `outputDir string` — needs variant for stdout output.
- `archive.PackEnvironment()`: Writes archive to io.Writer — can write to os.Stdout directly.
- `create.ValidateName()`: Validates environment names — reuse for --stdout flag validation.
- `lifecycle.Guard()`: Pre-flight checks — reuse for export command.

### Established Patterns
- Guard-first: All commands call `lifecycle.Guard()` before mutation
- Lock acquisition: `acquireMutationLocks(stateRoot, name)` before export
- Stderr for status: `opts.Stderr` used for all user-facing messages
- Output to file: Current export writes to timestamped file in outputDir

### Integration Points
- `cmd/dcontext/export.go:36` — `lifecycle.Export()` call: needs stdout variant
- `internal/lifecycle/export.go:71` — Output filename: skip when --stdout
- `internal/lifecycle/export.go:104` — Status message: route to stderr always

</code_context>

<specifics>
## Specific Ideas

- Follow `docker save` convention for --stdout flag
- SIGPIPE handling should be transparent — user sees clean exit, not error
- Stderr messages should be consistent with import's stdin detection warnings

</specifics>

<deferred>
## Deferred Ideas

None — discussion stayed within phase scope

</deferred>

---

*Phase: 6-Stdout Export*
*Context gathered: 2026-08-14*
