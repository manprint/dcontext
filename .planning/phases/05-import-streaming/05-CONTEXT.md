# Phase 5: Import Streaming - Context

**Gathered:** 2026-08-14
**Status:** Ready for planning

<domain>
## Phase Boundary

Add `--name` flag to override environment name on import, and support stdin import for pipe composition with remote storage tools (rclone). This phase modifies the import command only — export changes are in Phase 6.

</domain>

<decisions>
## Implementation Decisions

### Name Override Behavior
- **D-01:** `--name` overrides all three: env.json name, directory name, and context name — **Reversibility:** costly — changing this later requires updating import lifecycle to handle partial overrides, affects rollback logic
- **D-02:** Name override applied pre-Import — patch `inspection.RootName` before `Import()` runs, so the entire pipeline uses the new name — **Reversibility:** reversible — can be moved to post-extraction if needed
- **D-03:** `--name` works for both file-based and stdin import — consistent UX regardless of input source
- **D-04:** `--name` + `--force` allowed together — replace existing environment with new name

### Stdin Detection Method
- **D-05:** Zero args = stdin, 1 arg = file, >1 args = error — matches `docker load` convention — **Reversibility:** reversible — can add `--stdin` flag later if needed
- **D-06:** Use `cobra.ArbitraryArgs` with manual validation for 0 or 1 args — gives control over error messages
- **D-07:** Error on TTY stdin — print "warning: reading from terminal, pipe a file instead" to stderr and exit 1 — prevents hang
- **D-08:** Usage string: `docker dcontext import [file]` — optional arg暗示stdin possible

### Stdin Validation Safety
- **D-09:** Spool stdin to temp file using same pattern as current `SpoolImport` (minus seek check) — **Reversibility:** reversible — can switch to streaming if needed later
- **D-10:** Hash-only validation for stdin — skip `SourcePathChanged` entirely, use hash comparison only — archive is in temp file, can't have changed between spool and import
- **D-11:** Same cleanup as file import — `defer os.Remove(spool.Name())` — no special handling needed
- **D-12:** No size limit for stdin spooling — matches file import behavior

### Claude's Discretion
- Stderr message wording for TTY detection — use standard Unix convention
- Temp file naming pattern — follow existing `.dcontext-import-*.spool` convention

</decisions>

<canonical_refs>
## Canonical References

**Downstream agents MUST read these before planning or implementing.**

### Import Implementation
- `cmd/dcontext/import.go` — Current import command: cobra setup, args validation, SpoolImport call, SourcePathChanged check
- `internal/lifecycle/import.go` — Import lifecycle: SpoolImport (lines 42-89), SourcePathChanged (lines 102-126), Import function (lines 154-256)
- `internal/lifecycle/export.go` — Export lifecycle for reference pattern (Export function, lines 19-106)

### Archive Package
- `internal/archive/` — Archive pack/inspect/extract — already handles non-seekable readers

### Project Context
- `.planning/PROJECT.md` — Project context, constraints, testing contract
- `.planning/REQUIREMENTS.md` — IMP-01 through IMP-04 requirements for this phase
- `.planning/ROADMAP.md` — Phase 5 goal, success criteria, dependencies

### Research
- `.planning/research/SUMMARY.md` — Research findings: zero new deps, SpoolImport incompatibility confirmed, SIGPIPE handling needed
- `.planning/research/FEATURES.md` — Feature landscape, dependencies, anti-features
- `.planning/research/ARCHITECTURE.md` — Integration points, modification map, build order
- `.planning/research/PITFALLS.md` — SpoolImport seekability, zstd SIGPIPE, --name triple mismatch

</canonical_refs>

<code_context>
## Existing Code Insights

### Reusable Assets
- `lifecycle.SpoolImport()`: Spools file to temp, validates, hashes. Needs variant for non-seekable readers (`SpoolFromReader` or similar).
- `lifecycle.Import()`: Full import pipeline. Accepts `*ImportSource` — name override patches `source.Inspection.RootName` before calling.
- `archive.Inspect()`: Reads archive header. Already accepts `io.Reader` — works with temp-spooled stdin.
- `hashSeekable()`: SHA256 hash of seekable file. Can be adapted for already-spooled temp files.

### Established Patterns
- Guard-first: All commands call `lifecycle.Guard()` before任何 mutation
- Lock acquisition: `acquireMutationLocks(stateRoot, name)` before import
- Rollback: Extensive rollback logic in `forceImport()` — name override must integrate with this
- Stderr for status: `opts.Stderr` used for all user-facing messages

### Integration Points
- `cmd/dcontext/import.go:18` — cobra.Args validation: change from `ExactArgs(1)` to `ArbitraryArgs` + manual check
- `cmd/dcontext/import.go:23` — `os.Open(args[0])`: add stdin branch when len(args)==0
- `cmd/dcontext/import.go:27` — `lifecycle.SpoolImport(input)`: needs non-seekable variant
- `cmd/dcontext/import.go:33` — `source.Inspection.RootName`: apply --name override here
- `cmd/dcontext/import.go:43` — `lifecycle.SourcePathChanged()`: skip for stdin (hash-only)

</code_context>

<specifics>
## Specific Ideas

- Follow `docker load` convention for stdin detection (zero args = stdin)
- `--name` should feel like a natural extension, not a separate code path
- Stdin import should work seamlessly with `rclone cat` and similar tools
- TTY detection prevents the most common user mistake (forgetting to pipe)

</specifics>

<deferred>
## Deferred Ideas

None — discussion stayed within phase scope

</deferred>

---

*Phase: 5-Import Streaming*
*Context gathered: 2026-08-14*
