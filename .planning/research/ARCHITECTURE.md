# Architecture Research: Stdin/Stdout Streaming Integration

**Domain:** Docker CLI plugin — environment export/import streaming
**Researched:** 2026-08-14
**Confidence:** HIGH

## Current System Overview

```
┌─────────────────────────────────────────────────────────────────┐
│                        cmd/dcontext (Cobra)                      │
├─────────────────────────────────────────────────────────────────┤
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────────────┐   │
│  │  export.go   │  │  import.go   │  │  main.go (helper)    │   │
│  │  file path   │  │  file path   │  │  --archive-helper    │   │
│  └──────┬───────┘  └──────┬───────┘  └──────────┬───────────┘   │
├─────────┴─────────────────┴─────────────────────┴───────────────┤
│                     internal/lifecycle                           │
├─────────────────────────────────────────────────────────────────┤
│  ┌──────────────────────┐  ┌──────────────────────────────────┐  │
│  │ Export()             │  │ SpoolImport() → Import()         │  │
│  │ file-based output    │  │ seekable-file spool → extract    │  │
│  └──────────┬───────────┘  └──────────┬───────────────────────┘  │
├─────────────┴─────────────────────────┴─────────────────────────┤
│                     internal/archive                             │
├─────────────────────────────────────────────────────────────────┤
│  ┌──────────┐  ┌──────────┐  ┌───────────────┐                 │
│  │ Pack()   │  │ Inspect()│  │ Extract()     │                 │
│  │ tar.zst  │  │ validate │  │ 2-pass: inspect│                │
│  └──────────┘  └──────────┘  └───────────────┘                 │
├─────────────────────────────────────────────────────────────────┤
│                     internal/dockerops                           │
├─────────────────────────────────────────────────────────────────┤
│  ┌──────────────────────────┐  ┌────────────────────────────┐   │
│  │ PackEnvironment()        │  │ ExtractEnvironment()       │   │
│  │ helper container → stdout│  │ helper container ← spool   │   │
│  └──────────────────────────┘  └────────────────────────────┘   │
└─────────────────────────────────────────────────────────────────┘
```

## Current Data Flow

### Export (file-based)

```
User: docker dcontext export <name>
  ↓
cmd/export.go: validate → acquire locks → newPinnedHost()
  ↓
lifecycle.Export(root, name, outputDir=".", opts):
  1. Guard (env var check)
  2. Read env.json, validate (stopped, not current)
  3. CaptureSourceIdentity (dir stat + env.json hash)
  4. Revalidate source (post-lock boundary)
  5. os.MkdirAll(outputDir)
  6. os.CreateTemp(outputDir, ".name-export-*.tmp")
  7. Packer.PackEnvironment(ctx, envDir, name, identity, tmp)
     → docker helper container: pack → stdout → tmp
  8. tmp.Sync() → tmp.Close()
  9. os.Rename(tmpName, final)  ← atomic commit
  10. syncDirectory(outputDir)
  11. Print: "environment 'X' exported to <path>"
```

### Import (file-based)

```
User: docker dcontext import <file>
  ↓
cmd/import.go: validate → acquire locks → newPinnedHost()
  ↓
lifecycle.SpoolImport(input *os.File):
  1. input.Stat() — must be Regular file
  2. input.Seek(0) — must be seekable
  3. os.CreateTemp → spool
  4. io.Copy(spool, input) ← entire archive buffered
  5. spool.Sync()
  6. archive.Inspect(spool) ← full validation pass
  7. hashSeekable(spool) ← SHA-256 for integrity
  8. Return ImportSource{File: spool, Inspection, ArchiveHash, FileID}

cmd/import.go (continued):
  9. acquireMutationLocks(stateRoot, name)
  10. SourcePathChanged(path, source) ← re-check integrity
  11. lifecycle.Import(ctx, root, source, force, opts)

lifecycle.Import():
  12. Guard (env var check)
  13. reinspectSource(source) ← re-verify hash + inspection
  14. validate name, check space
  15. Check existing container/context
  16. preflightImage (pull if missing, verify digest)
  17. os.MkdirTemp → stage directory
  18. Extracter.ExtractEnvironment(ctx, source.File, extractionStage)
     → docker helper container: extract ← spool
  19. normalImport or forceImport:
      - atomic rename stage → envDir
      - create docker context
      - start container, wait ready
      - write env.json with status="running"
```

## Critical Constraints for Stdin/Stdout Integration

### Constraint 1: SpoolImport Requires Seekable Regular File

**Current code (lifecycle/import.go:42-89):**
```go
func SpoolImport(input *os.File) (*ImportSource, error) {
    info, err := input.Stat()
    if !info.Mode().IsRegular() {
        return nil, errors.New("import archive must be a regular file")
    }
    if _, err := input.Seek(0, io.SeekStart); err != nil {
        return nil, fmt.Errorf("import archive must be seekable: %w", err)
    }
    // ... spool to temp, inspect, hash
}
```

**Impact:** Stdin (pipe) is NOT regular, NOT seekable. Must buffer to temp file first.

### Constraint 2: Export Writes to Named File via Atomic Rename

**Current code (lifecycle/export.go:71-100):**
```go
final := filepath.Join(outputDir, fmt.Sprintf("%s-%s.tar.zst", name, timestamp))
tmp, err := os.CreateTemp(outputDir, "."+name+"-export-*.tmp")
// ... pack to tmp ...
os.Rename(tmpName, final)  // atomic commit
```

**Impact:** Stdout has no filename. Skip rename; write directly to os.Stdout.

### Constraint 3: Archive Identity Validation Checks env.Name == root

**Current code (archive/archive.go:855-866):**
```go
func validateEnv(env registry.Env, root string) error {
    if env.Name != root {
        return fmt.Errorf("archive invalid: env.json name %q does not match root %q", env.Name, root)
    }
}
```

**Impact:** `--name` override must not violate this check during Inspect. The override is applied AFTER validation, at the staging directory level.

### Constraint 4: SourcePathChanged Depends on File Path

**Current code (lifecycle/import.go:102-126):**
```go
func SourcePathChanged(path string, source *ImportSource) (bool, error) {
    info, err := os.Stat(path)
    // ... compare fileIdentity, hash
}
```

**Impact:** For stdin, there is no persistent file path. This check must be skipped (stdin is consumed once, no replacement possible).

### Constraint 5: Extracter.ExtractEnvironment Requires *os.File

**Current code (lifecycle/lifecycle.go:78-80):**
```go
type ArchiveExtractor interface {
    ExtractEnvironment(context.Context, *os.File, string) error
}
```

**Impact:** Stdin spool IS a regular file (temp), so this works unchanged.

## Modification Map

### Component: cmd/dcontext/export.go

**Change: Add `--stdout` flag**

```
Current:  export <name>                    → file output
Target:   export <name> [--stdout]         → stdout output
```

- Add `var toStdout bool` flag
- When `--stdout`:
  - Skip output directory logic
  - Pass `os.Stdout` as writer to lifecycle
- When normal:
  - Keep current behavior (temp file + atomic rename)

**New function needed:** `isStdout(flag bool) io.Writer`

### Component: cmd/dcontext/import.go

**Change: Add `--name` flag + stdin detection**

```
Current:  import <file>                    → file input, name from archive
Target:   import [<file>] [--name <n>]     → file or stdin, optional name override
```

- Add `var overrideName string` flag
- Detect stdin when no positional arg:
  - `len(args) == 0` → read from `os.Stdin`
  - `len(args) == 1` → read from `os.Open(args[0])`
- Stdin detection: check `os.Stdin.Stat()` for `ModeCharDevice` or pipe
- Pass override name to lifecycle layer

**New logic needed:** `openImportSource(args, stdin)` function

### Component: internal/lifecycle/import.go

**Change 1: SpoolFromReader for stdin**

```
Current:  SpoolImport(input *os.File) → *ImportSource
Target:   SpoolFromReader(r io.Reader) → *ImportSource
```

- Accept any `io.Reader`
- Buffer to temp file (same as current spool logic)
- Skip `info.Mode().IsRegular()` and `Seek(0)` checks
- Still do: stat temp, inspect, hash

**Change 2: SourcePathChanged bypass for stdin**

```
Current:  SourcePathChanged(path, source) called unconditionally
Target:   Skip when source is from stdin (no path to re-check)
```

- Add `IsStdin bool` field to ImportSource, OR
- Skip `SourcePathChanged` call when `source.SourcePath == ""`

**Change 3: OverrideName in Import**

```
Current:  name = source.Inspection.RootName (from archive)
Target:   name = overrideName || source.Inspection.RootName
```

- Add `OverrideName` parameter to `Import()` function
- Apply override AFTER `reinspectSource` validation
- Override validated by `create.ValidateName()`
- Used for: envDir path, context name, lock acquisition

### Component: internal/lifecycle/export.go

**Change: ExportToWriter for stdout**

```
Current:  Export(ctx, root, name, outputDir, opts)
Target:   ExportToWriter(ctx, root, name, writer io.Writer, opts)
```

- When `writer != nil` (stdout mode):
  - Skip outputDir, tmp file, atomic rename
  - Call `Packer.PackEnvironment(ctx, envDir, name, identity, writer)` directly
  - Sync writer
  - Print to stderr: "environment 'X' exported to stdout"
- When `writer == nil` (file mode):
  - Keep current behavior

**Alternatively:** Make `Export()` accept an `io.Writer` instead of `outputDir string`, and let the cmd layer decide stdout vs file.

### Component: internal/lifecycle/lifecycle.go

**Change: ImportSource additions**

```go
type ImportSource struct {
    File        *os.File
    Inspection  archive.Inspection
    ArchiveHash string
    SourcePath  string    // empty for stdin
    FileID      FileIdentity
}
```

- `SourcePath == ""` indicates stdin source
- Existing callers check `SourcePath != ""` before `SourcePathChanged`

## New vs Modified Components

| Component | Status | Change |
|-----------|--------|--------|
| `cmd/dcontext/export.go` | **MODIFY** | Add `--stdout` flag, wire to lifecycle |
| `cmd/dcontext/import.go` | **MODIFY** | Add `--name` flag, stdin detection |
| `internal/lifecycle/export.go` | **MODIFY** | Add writer-based export path |
| `internal/lifecycle/import.go` | **MODIFY** | Add `SpoolFromReader`, `OverrideName`, stdin bypass |
| `internal/lifecycle/lifecycle.go` | **MODIFY** | No interface changes needed |
| `internal/archive/archive.go` | **NO CHANGE** | Pack/Inspect/Extract already accept `io.Reader`/`io.Writer` |
| `internal/dockerops/archive_helper.go` | **NO CHANGE** | Helper container transport unchanged |
| `cmd/dcontext/main.go` | **NO CHANGE** | Helper mode unchanged |

## Integration Points

### Point 1: Stdin → SpoolImport Bridge

```
os.Stdin (pipe) → SpoolImport() → ImportSource
                                      ↓
                              archive.Inspect(spool)
                              hashSeekable(spool)
                                      ↓
                              Import(ctx, root, source, ...)
```

The bridge is `SpoolFromReader()`. It creates the same `ImportSource` but without the seekable-file precondition.

### Point 2: Export Writer Selection

```
                    ┌─ --stdout ──→ os.Stdout
Export() ──→ writer │
                    └─ normal ────→ tmp file → rename to final
```

The writer is passed to `Packer.PackEnvironment()` which already accepts `io.Writer`. No helper changes needed.

### Point 3: Name Override Application

```
Archive inspection (unchanged)
  ↓
Inspection.RootName = "original-name"  (from tar root entry)
  ↓
OverrideName = "custom-name"  (from --name flag)
  ↓
validateEnv(env, root) ← STILL uses archive root name
  ↓
name = OverrideName || Inspection.RootName
  ↓
envDir = root + "/" + name
ctxName = "dcontext-" + name
```

Override is applied AFTER archive validation, at the directory/context level. The archive's internal env.json keeps its original name — it's the on-disk directory and docker context that get the new name.

### Point 4: SourcePathChanged Bypass

```
Stdin source:
  SourcePath = "" → skip SourcePathChanged()
  (stdin consumed once, no file replacement possible)

File source:
  SourcePath = "/path/to/archive.tar.zst"
  → SourcePathChanged(path, source) checks integrity
```

## Suggested Build Order

### Phase 1: Stdin Import (IMP-02) + Name Override (IMP-01)

**Rationale:** Name override is simpler and provides immediate value. Stdin import depends on SpoolFromReader which is straightforward.

1. Add `SpoolFromReader()` to `internal/lifecycle/import.go`
2. Add `OverrideName` parameter to `Import()` function
3. Modify `cmd/dcontext/import.go`:
   - Add `--name` flag
   - Stdin detection when `len(args) == 0`
   - Wire `SpoolFromReader` + `OverrideName`
4. Add unit tests for SpoolFromReader
5. Add UAT tests:
   - `t-27-import-stdin.sh`: pipe archive through cat, verify import
   - `t-28-import-name-override.sh`: import with --name, verify renamed env

### Phase 2: Stdout Export (IMP-03)

**Rationale:** Export to stdout is simpler than stdin import (no spool needed). But depends on understanding how rclone rcat expects output.

1. Modify `cmd/dcontext/export.go`:
   - Add `--stdout` flag
   - When set: pass `os.Stdout` as writer
2. Modify `internal/lifecycle/export.go`:
   - Add writer-based export path (skip tmp file + rename)
   - Add `ExportToWriter()` or modify `Export()` signature
3. Add unit tests for writer-based export
4. Add UAT test:
   - `t-29-export-stdout.sh`: export to stdout, verify tar.zst on fd 1

### Phase 3: UAT with Dockerized rclone (IMP-04)

**Rationale:** Integration test that exercises the full stdin/stdout pipeline with rclone.

1. Add `t-30-rclone-roundtrip.sh`:
   - Start rclone with temp local remote
   - Export to stdout → rclone rcat → storage
   - rclone cat → stdin → import
   - Verify environment restored correctly

## Key Design Decisions

### Decision 1: Stdin Detection Strategy

**Option A:** Check `os.Stdin.Stat()` for `ModeCharDevice` or `ModeNamedPipe`
**Option B:** Check `len(args) == 0` (no file arg = stdin)
**Recommendation:** Option B — simpler, unambiguous. Docker CLI convention is "no arg = stdin".

### Decision 2: Name Override Timing

**Option A:** Override during archive Inspect (modify root name in stream)
**Option B:** Override after Inspect, at directory/context level
**Recommendation:** Option B — Inspect validates archive integrity. Override is a rename, not a format change.

### Decision 3: Export Writer Architecture

**Option A:** New `ExportToWriter()` function alongside existing `Export()`
**Option B:** Modify `Export()` to accept `io.Writer` instead of `outputDir string`
**Recommendation:** Option B — cleaner interface. The `outputDir` is only used for the atomic rename pattern. When writing to stdout, neither is needed.

**Proposed signature:**
```go
func Export(ctx context.Context, root, name string, out io.Writer, opts RunOptions) error
```

- `out == nil` → file mode (current behavior: tmp + rename to `<name>-<timestamp>.tar.zst`)
- `out != nil` → writer mode (stream directly, no file creation)

The cmd layer creates the writer:
- `--stdout` → `os.Stdout`
- normal → `os.CreateTemp` + deferred rename

## Anti-Patterns to Avoid

### Anti-Pattern 1: Spooling Stdin to Memory

**What not to do:** `io.ReadAll(os.Stdin)` then `bytes.NewReader(all)`
**Why:** Environments can be 10GB+. Memory exhaustion.
**Instead:** Always spool to temp file (current pattern is correct).

### Anti-Pattern 2: Skipping Archive Validation for Stdin

**What not to do:** "stdin is trusted, skip Inspect()"
**Why:** Stdin can come from anywhere. Malformed archives cause extraction failures.
**Instead:** Same 2-pass validation as file-based import.

### Anti-Pattern 3: Modifying Archive Bytes for Name Override

**What not to do:** Decompress, patch tar headers, recompress
**Why:** Breaks archive integrity, loses SHA-256 hash match
**Instead:** Apply override at directory/context level after validation.

### Anti-Pattern 4: Writing Stderr Messages to Stdout

**What not to do:** `fmt.Println("exported to stdout")` on fd 1
**Why:** Corrupts the archive stream for piped consumers
**Instead:** All status messages to `cmd.ErrOrStderr()` (existing pattern)

## Testing Strategy

### Unit Tests

| Test | Location | What |
|------|----------|------|
| `TestSpoolFromReader` | lifecycle/import_test.go | Buffer io.Reader to temp, inspect, hash |
| `TestImportOverrideName` | lifecycle/import_test.go | Override applied to envDir, context |
| `TestExportToWriter` | lifecycle/export_test.go | Pack to io.Writer, no file creation |
| `TestStdinSourceBypass` | lifecycle/import_test.go | SourcePathChanged skipped for stdin |
| `TestImportCommandStdin` | cmd/export_import_test.go | Cobra command reads stdin |
| `TestImportCommandNameFlag` | cmd/export_import_test.go | --name flag wiring |
| `TestExportCommandStdout` | cmd/export_import_test.go | --stdout flag wiring |

### UAT Tests

| Test | What |
|------|------|
| `t-27-import-stdin.sh` | `cat archive.tar.zst \| docker dcontext import` |
| `t-28-import-name-override.sh` | `docker dcontext import archive.tar.zst --name renamed` |
| `t-29-export-stdout.sh` | `docker dcontext export --stdout env > archive.tar.zst` |
| `t-30-rclone-roundtrip.sh` | export→rclone→import with stdin/stdout |

## Sources

- Codebase analysis: `internal/lifecycle/export.go`, `internal/lifecycle/import.go`
- Codebase analysis: `internal/archive/archive.go` (Pack, Inspect, Extract)
- Codebase analysis: `internal/dockerops/archive_helper.go` (helper container transport)
- Codebase analysis: `cmd/dcontext/export.go`, `cmd/dcontext/import.go`
- UAT patterns: `scripts/uat/t-22-export-import-roundtrip.sh`
- Docker CLI plugin conventions: `github.com/docker/cli/cli-plugins/plugin`

---
*Architecture research for: dcontext stdin/stdout streaming integration*
*Researched: 2026-08-14*
