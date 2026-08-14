# Stack Research

**Domain:** Go CLI plugin (Docker context) — streaming import/export additions
**Researched:** 2026-08-14
**Confidence:** HIGH

## Summary

No new dependencies required. The v1.1 features (stdin/stdout streaming, --name flag, rclone testing) are fully achievable with Go stdlib and existing dependencies. The archive package already handles non-seekable readers via spooling — the streaming work is wiring, not new tech.

## Recommended Stack

### Core Technologies (unchanged)

| Technology | Version | Purpose | Why |
|------------|---------|---------|-----|
| Go | 1.25.9 | Language | Already in use |
| cobra | 1.10.2 | CLI framework | Already in use; `cmd.OutOrStdout()` handles stdout piping |
| klauspost/compress | 1.19.2 | zstd encoding | Already in use; streaming encoder/decoder |
| moby/moby client | 0.5.1 | Docker API | Already in use |
| archive/tar | stdlib | tar format | Already in use; PAX format |

### New Supporting Libraries

| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| `io.Pipe()` | stdlib | Connect writer goroutine to reader goroutine | Export to stdout: pack in goroutine, stream to `cmd.OutOrStdout()` via pipe |
| `os.Pipe()` | stdlib | Create file-descriptor pipe for Docker bind mounts | Export stdout: if archive helper needs fd-based transport (unlikely — prefer io.Pipe) |

**No new external dependencies.** Everything needed is Go stdlib.

### Development Tools

| Tool | Purpose | Notes |
|------|---------|-------|
| `rclone/rclone:latest` | Docker image for UAT | Pull via `docker pull rclone/rclone:latest`; mount temp config dir |
| `make test-e2e` | UAT runner | Existing; new t-*.sh scripts follow same pattern |

## Architecture: stdin/stdout Streaming

### import from stdin

**Current flow:** `os.Open(args[0])` → `SpoolImport(input)` → archive pipeline

**New flow:** `os.Stdin` → `SpoolImport(os.Stdin)` → archive pipeline

The existing `SpoolImport` already handles non-seekable readers:
- `archive.Inspect()` (line 345) accepts `io.Reader`, not `io.ReadSeeker`
- `archive.Extract()` (line 623) already spools non-seekable readers to temp files
- `SpoolImport` copies to temp file, then inspects — works for stdin

**Key change in `cmd/dcontext/import.go`:**
```go
// Current: args[0] is file path
input, err := os.Open(args[0])

// New: detect stdin mode
var input *os.File
if cmd.Flags().Changed("stdin") || (len(args) == 0 && !isatty(os.Stdin)) {
    input = os.Stdin
} else {
    input, err = os.Open(args[0])
}
```

**No changes to `internal/lifecycle/import.go` or `internal/archive/`** — they already accept `io.Reader`.

### export to stdout

**Current flow:** `lifecycle.Export()` → creates temp file → `Packer.PackEnvironment()` → rename to final

**New flow:** `lifecycle.Export()` → `Packer.PackEnvironment()` → write to `cmd.OutOrStdout()`

**Key change:** Add `Stdout io.Writer` to `RunOptions` (currently only has `Stderr`). When `Stdout` is set, skip temp file creation and write directly to the writer.

```go
// In RunOptions
Stdout io.Writer  // nil = file-based export (current behavior)

// In lifecycle.Export()
if opts.Stdout != nil {
    // Direct streaming — no temp file, no rename
    return opts.Packer.PackEnvironment(ctx, envDir, name, identity, opts.Stdout)
}
// Current file-based path unchanged
```

**Important:** Export stops the dind container first (line 47-49 of export.go). Stdout streaming must wait for container stop, then stream. The archive helper container runs pack in a short-lived container — its stdout already goes to `archiveOut` writer. Just pass `cmd.OutOrStdout()` instead of temp file.

### --name flag

**Simple flag addition to `cmd/dcontext/import.go`:**
```go
var customName string
cmd.Flags().StringVar(&customName, "name", "", "override environment name")
```

**Override in lifecycle:** After `SpoolImport`, if `--name` is set:
1. Validate the custom name (`create.ValidateName`)
2. Update `source.Inspection.RootName` to custom name
3. Rewrite `env.json` inside the spool to match (re-tar the root entry)

**Or simpler:** Rename the extracted directory after extraction, before context/container creation. The archive always extracts as the original root name, then rename the dir.

**Recommended:** Post-extraction rename. Less invasive, no re-tarring needed.

## rclone Integration Testing

### Docker Image

```
rclone/rclone:latest
```

Official image, ~20MB, includes all backends. Use `:latest` for stable; `:beta` if needed.

### Test Pattern

```bash
# Setup: create temp rclone config with local remote
RCLONE_CONF=$(mktemp)
cat > "$RCLONE_CONF" << EOF
[test]
type = local
nounc = true
EOF

# Run rclone in container
docker run --rm \
  -v "$RCLONE_CONF:/config/rclone/rclone.conf:ro" \
  -v "$DATA_DIR:/data" \
  rclone/rclone:latest \
  rcat test:/data/archive.tar.zst < archive.tar.zst

# Verify
docker run --rm \
  -v "$RCLONE_CONF:/config/rclone/rclone.conf:ro" \
  -v "$DATA_DIR:/data" \
  rclone/rclone:latest \
  cat test:/data/archive.tar.zst | sha256sum
```

### UAT Script Pattern

New test scripts follow existing `t-*.sh` pattern:
- `t-27-import-stdin.sh` — import from pipe, verify environment created
- `t-28-export-stdout.sh` — export to pipe, verify archive valid
- `t-29-import-name-flag.sh` — import with --name, verify renamed env
- `t-30-rclone-roundtrip.sh` — export → rclone rcat → rclone cat → import

## What NOT to Use

| Avoid | Why | Use Instead |
|-------|-----|-------------|
| rclone Go SDK | Unnecessary dependency; rclone runs in Docker anyway | Shell out to `docker run rclone/rclone` in UAT scripts |
| `bufio.Scanner` for stdin | Breaks on large archives (default buffer 64KB) | `io.Copy` to temp file (existing SpoolImport pattern) |
| Streaming without temp file for import | `archive.Inspect()` requires full pass before extraction; stdin is one-shot | Spool to temp file (already implemented) |
| `os.Pipe()` for export stdout | Unnecessary complexity; cobra's `OutOrStdout()` is simpler | `cmd.OutOrStdout()` directly |

## Version Compatibility

| Package | Compatible With | Notes |
|---------|-----------------|-------|
| Go 1.25.9 | All deps | Current; no compat issues |
| cobra 1.10.2 | `cmd.OutOrStdout()` | Available since cobra 1.0 |
| klauspost/compress 1.19.2 | zstd streaming | Already proven in v1.0 |

## Sources

- `internal/archive/archive.go` — non-seekable reader handling (lines 623-688)
- `internal/lifecycle/import.go` — SpoolImport pattern (lines 42-89)
- `internal/lifecycle/export.go` — file-based export flow (lines 19-106)
- `cmd/dcontext/export.go` — current export command (lines 10-44)
- `cmd/dcontext/import.go` — current import command (lines 13-65)
- Go stdlib `io.Pipe()` — goroutine pipe pattern
- cobra `cmd.OutOrStdout()` — stdout writer API
- rclone docs: `rclone cat`, `rclone rcat` — stdin/stdout commands
- Docker Hub: `rclone/rclone` — official image

---
*Stack research for: dcontext v1.1 streaming additions*
*Researched: 2026-08-14*
