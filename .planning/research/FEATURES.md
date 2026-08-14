# Feature Research

**Domain:** Docker CLI plugin stdin/stdout streaming for import/export
**Researched:** 2026-08-14
**Confidence:** HIGH

## Feature Landscape

### Table Stakes (Users Expect These)

| Feature | Why Expected | Complexity | Notes |
|---------|--------------|------------|-------|
| Import from stdin | Unix pipe composition — `rclone cat \| dcontext import` | MEDIUM | Current SpoolImport requires seekable file; stdin is not seekable. Must adapt to buffer stdin to temp, then inspect. |
| Export to stdout | Unix pipe composition — `dcontext export \| rclone rcat` | MEDIUM | Current Export writes to file path. Must add `--stdout` flag that writes tar.zstd to stdout instead. All status messages MUST go to stderr. |
| `--name` flag on import | Rename environment on import without manual post-import | LOW | Override the RootName embedded in archive. Simple flag addition. |

### Differentiators (Competitive Advantage)

| Feature | Value Proposition | Complexity | Notes |
|---------|-------------------|------------|-------|
| SIGPIPE-safe zstd streaming | Prevents broken pipe errors when downstream closes early (rclone, head, etc.) | LOW | zstd writer must handle EPIPE/SIGPIPE gracefully — exit 0, not 1. Known zstd issue #4294. |
| Terminal detection on stdin | Warn user if stdin is a TTY (interactive use without pipe) | LOW | Standard UX: `warning: reading from terminal, pipe a file instead` and exit 1. Prevents hang. |
| Progress/status to stderr only | Never pollute stdout when `--stdout` is active | LOW | Already mostly done; verify all `fmt.Fprintf` in export path uses opts.Stderr. |

### Anti-Features (Commonly Requested, Often Problematic)

| Feature | Why Requested | Why Problematic | Alternative |
|---------|---------------|-----------------|-------------|
| Streaming decompress-then-extract | Avoid temp file for stdin import | Archive inspection requires seeking; stdin is not seekable. Streaming extraction loses atomicity guarantees. | Buffer stdin to temp, then inspect + extract (current pattern). |
| `--stdout` on import | Symmetry | Import reads input, not writes output. Confusing UX. | Use stdin (default) for import input. |
| Inline compression negotiation | Auto-detect compression from stdin | Fragile; magic bytes may not be at stream start if compressed externally. | User explicitly pipes through `zstd -d` or `gunzip` before import. |

## Feature Dependencies

```
--name flag (import)
    └── independent──> stdin import
                           └── independent──> stdout export

stdout export
    └──requires──> SIGPIPE-safe zstd
                       └──requires──> stderr-only status

stdin import
    └──requires──> terminal detection
```

### Dependency Notes

- **--name flag:** Independent. Can be implemented first as a simple flag addition.
- **stdin import:** Requires adapting SpoolImport to accept non-seekable io.Reader. The current `SourcePathChanged` check cannot work for stdin (no path to re-check). Must skip or replace with hash-only validation.
- **stdout export:** Requires Export to accept `io.Writer` instead of file path. Must suppress filename output. SIGPIPE handling critical for pipe composition.
- **SIGPIPE-safe zstd:** Required for stdout export to work reliably in pipelines. zstd exits non-zero on broken pipe by default; must wrap or configure to exit 0.
- **terminal detection:** Safety net for stdin import. Prevents user hanging when they forget to pipe.

## MVP Definition

### Launch With (v1.1)

- [ ] `docker dcontext import --name <newname> <file>` — rename on file import
- [ ] `docker dcontext import < file.tar.zst` or `rclone cat ... \| docker dcontext import` — stdin import
- [ ] `docker dcontext export <name> --stdout \| rclone rcat ...` — stdout export
- [ ] All status/progress output to stderr when stdout is active

### Add After Validation (v1.2)

- [ ] SIGPIPE-safe zstd wrapper — defer until real-world pipe failures observed
- [ ] Terminal detection warning — defer until stdin import is validated

### Future Consideration (v2+)

- [ ] `docker dcontext export --stdout --format json` — structured output for scripting
- [ ] Progress bar on stdout export (to stderr, not stdout)

## Feature Prioritization Matrix

| Feature | User Value | Implementation Cost | Priority |
|---------|------------|---------------------|----------|
| `--name` flag | HIGH | LOW | P1 |
| stdin import | HIGH | MEDIUM | P1 |
| stdout export | HIGH | MEDIUM | P1 |
| Terminal detection | MEDIUM | LOW | P2 |
| SIGPIPE-safe zstd | MEDIUM | LOW | P2 |

**Priority key:**
- P1: Must have for v1.1
- P2: Should have, add when possible
- P3: Nice to have, future consideration

## Competitor Feature Analysis

| Feature | docker save/load | docker export/import | Our Approach |
|---------|------------------|----------------------|--------------|
| stdin default | `docker load` reads stdin by default | `docker import` reads stdin by default | Import reads stdin when no file arg given |
| stdout default | `docker save` writes stdout by default | `docker export` writes stdout by default | Export writes stdout with `--stdout` flag |
| `-o` / `-i` flags | `-o` for file output, `-i` for file input | `-o` for file output | We use file path as arg, `--stdout` for stdout |
| Rename on import | N/A (images have tags) | N/A | `--name` flag |

## Implementation Notes

### Current Import Flow (file-based)
1. Open file → `os.Open(args[0])`
2. `SpoolImport(input)` → copies to temp, inspects, hashes
3. `SourcePathChanged(path, source)` → re-checks file identity
4. `lifecycle.Import(ctx, root, source, force, opts)` → extract + create context + start container

### stdin Import Flow (new)
1. Detect stdin (no file arg or `-`)
2. `SpoolImport(os.Stdin)` → **must adapt**: stdin is not seekable, not regular file
3. Skip `SourcePathChanged` (no path to re-check) — use hash-only validation
4. `lifecycle.Import(ctx, root, source, force, opts)` — same as file

### Current Export Flow (file-based)
1. `lifecycle.Export(ctx, root, name, ".", opts)` → writes to `<name>-<timestamp>.tar.zst`
2. Packer writes to temp file, then renames

### stdout Export Flow (new)
1. `--stdout` flag detected
2. Validate all preconditions (stopped, not current context)
3. `Packer.PackEnvironment(ctx, envDir, name, identity, os.Stdout)` → write directly to stdout
4. No temp file, no rename, no filename in output
5. Status message to stderr only

### Key Code Changes

**`cmd/dcontext/import.go`:**
- Add `--name` flag
- When no file arg: read from `os.Stdin`
- Pass name override to lifecycle.Import

**`cmd/dcontext/export.go`:**
- Add `--stdout` flag
- When `--stdout`: write to `os.Stdout` instead of file path

**`internal/lifecycle/import.go`:**
- `SpoolImport`: accept `io.Reader` instead of `*os.File`; handle non-seekable case
- `Import`: accept optional name override parameter

**`internal/lifecycle/export.go`:**
- `Export`: accept `io.Writer` for stdout mode; skip file creation

**`internal/archive/`:**
- PackEnvironment already accepts `io.Writer` — should work for stdout

## Sources

- Docker CLI docs: `docker save` (stdout default), `docker load` (stdin default)
- zstd issue #4294: SIGPIPE handling in pipe compositions
- Rust CLI patterns: binary streaming, BufReader, flush semantics
- rclone docs: `rclone cat` (stdout), `rclone rcat` (stdin)

---
*Feature research for: dcontext v1.1 stdin/stdout streaming*
*Researched: 2026-08-14*
