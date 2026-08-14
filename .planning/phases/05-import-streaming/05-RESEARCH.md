# Phase 5: Import Streaming - Research

**Researched:** 2026-08-14
**Domain:** Go CLI plugin (Docker context) — import command stdin piping + name override
**Confidence:** HIGH

## Summary

Phase 5 modifies `cmd/dcontext/import.go` and `internal/lifecycle/import.go` to add two features: a `--name` flag that overrides the environment name on import, and stdin import support for Unix pipe composition with tools like rclone. No new dependencies required — the work is wiring `io.Reader` paths through existing lifecycle machinery.

The key architectural challenge is that `SpoolImport` (lifecycle/import.go:42-89) enforces `info.Mode().IsRegular()` and `Seek(0)` — both fail on pipes. The solution is a new `SpoolFromReader(r io.Reader)` function that buffers stdin to a seekable temp file, then feeds it through the existing `Inspect → Extract` pipeline unchanged. The `--name` override is applied post-validation at the directory/context level, not by modifying archive bytes.

**Primary recommendation:** Adapt `SpoolImport` to accept `io.Reader` (create `SpoolFromReader`), add `OverrideName` parameter to `Import()`, and detect stdin via `len(args) == 0` (docker convention). All patterns exist in the codebase already.

## User Constraints (from CONTEXT.md)

### Locked Decisions
- **D-01:** `--name` overrides all three: env.json name, directory name, and context name
- **D-02:** Name override applied pre-Import — patch `inspection.RootName` before `Import()` runs
- **D-03:** `--name` works for both file-based and stdin import
- **D-04:** `--name` + `--force` allowed together
- **D-05:** Zero args = stdin, 1 arg = file, >1 args = error (docker load convention)
- **D-06:** Use `cobra.ArbitraryArgs` with manual validation for 0 or 1 args
- **D-07:** Error on TTY stdin — print warning to stderr and exit 1
- **D-08:** Usage string: `docker dcontext import [file]`
- **D-09:** Spool stdin to temp file using existing `SpoolImport` pattern (minus seek check)
- **D-10:** Hash-only validation for stdin — skip `SourcePathChanged` entirely
- **D-11:** Same cleanup as file import — `defer os.Remove(spool.Name())`
- **D-12:** No size limit for stdin spooling

### Claude's Discretion
- Stderr message wording for TTY detection — use standard Unix convention
- Temp file naming pattern — follow existing `.dcontext-import-*.spool` convention

### Deferred Ideas (OUT OF SCOPE)
- None — discussion stayed within phase scope

## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| IMP-01 | User can import with custom name via `--name <env>` flag | `create.ValidateName` already validates name format; `Import()` uses `source.Inspection.RootName` for dir/context — override this variable after validation |
| IMP-02 | User can import from stdin via pipe | `archive.Extract` (archive.go:623) already handles non-seekable `io.Reader` via internal spool; `SpoolFromReader` is a thin adaptation of `SpoolImport` |
| IMP-03 | Import from stdin buffers to temp file for archive validation | `SpoolFromReader` reuses same temp file pattern; archive.Inspect (archive.go:345) accepts `io.Reader` — works with temp-spooled stdin |
| IMP-04 | Import detects TTY on stdin and warns user instead of hanging | Standard `os.Stdin.Stat()` check for `ModeCharDevice` — Go stdlib pattern |

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| Stdin detection + TTY guard | cmd (cobra) | — | User interaction boundary; no lifecycle concern |
| Spool from io.Reader | lifecycle | archive (unchanged) | Lifecycle owns ImportSource creation; archive.Inspect already accepts io.Reader |
| Name override application | lifecycle | — | lifecycle.Import controls dir path, context name, lock acquisition |
| SourcePathChanged bypass | lifecycle | — | Skip for stdin; lifecycle owns the identity check |
| Env.json patching | lifecycle | — | Post-extraction modification of staged env.json |

## Standard Stack

### Core (no new packages)
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| Go stdlib `io` | 1.25.9 | `io.Reader`, `io.Copy`, `io.Pipe` | No alternative; already used |
| Go stdlib `os` | 1.25.9 | `os.Stdin`, `os.Stat`, `os.CreateTemp` | No alternative; already used |
| cobra | 1.10.2 | `ArbitraryArgs`, `cmd.ErrOrStderr()` | Already in use; flag registration |
| klauspost/compress/zstd | 1.19.2 | Streaming encoder/decoder | Already in use; proven in v1.0 |

**Installation:** None — all packages already in go.mod.

### Supporting (unchanged)
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| archive/tar | stdlib | PAX format | Already used by archive package |
| crypto/sha256 | stdlib | Hash verification | Already used by `hashSeekable` |

**Version verification:** Go 1.25.9, cobra 1.10.2, zstd 1.19.2 — all confirmed in go.mod [VERIFIED: go.mod]

## Package Legitimacy Audit

No external packages are installed in this phase. All dependencies already exist in go.mod.

| Package | Registry | Age | Verdict | Disposition |
|---------|----------|-----|---------|-------------|
| (none) | — | — | — | N/A |

## Architecture Patterns

### System Architecture Diagram

```
User stdin (pipe) ─────────────────────────────────────────────────────────┐
User file path ───────┐                                                    │
                       ▼                                                    ▼
              cmd/dcontext/import.go                              cmd/dcontext/import.go
              (cobra: ArbitraryArgs)                              (cobra: len(args)==0 → stdin)
                       │                                                    │
                       ▼                                                    ▼
              os.Open(args[0])                                    os.Stdin + TTY check
                       │                                                    │
                       ▼                                                    ▼
              lifecycle.SpoolImport(input)              lifecycle.SpoolFromReader(os.Stdin)
                       │                                     (new function)
                       │                                     io.Copy → temp file
                       ▼                                     inspect + hash
              ImportSource{File, Inspection, Hash}             │
                       │                                                    │
                       ▼                                                    ▼
              ┌────────────────────────────────────────────────────────────┐
              │  Name override: if --name set, patch inspection.RootName   │
              │  SourcePathChanged: skip when source.SourcePath == ""     │
              └────────────────────────────────────────────────────────────┘
                       │
                       ▼
              lifecycle.Import(ctx, root, source, force, opts)
                       │
                       ├── reinspectSource(source) ← re-verify hash + inspection
                       ├── name = overrideName || source.Inspection.RootName
                       ├── create.ValidateName(name)
                       ├── check existing container/context
                       ├── preflightImage (pull if missing)
                       ├── Extracter.ExtractEnvironment(ctx, source.File, stage)
                       │    └── docker helper container: extract ← spool
                       └── normalImport or forceImport:
                            ├── atomic rename stage → envDir
                            ├── create docker context with name
                            ├── start container
                            └── write env.json
```

### Recommended Project Structure
```
cmd/dcontext/
├── import.go          # MODIFY: --name flag, stdin detection, TTY guard
internal/lifecycle/
├── import.go          # MODIFY: SpoolFromReader, OverrideName param, SourcePathChanged bypass
├── import_test.go     # MODIFY: add tests for SpoolFromReader, OverrideName
cmd/dcontext/
├── export_import_test.go  # MODIFY: add tests for --name flag, stdin wiring
```

### Pattern 1: SpoolFromReader
**What:** New function that adapts `SpoolImport` for non-seekable `io.Reader` input
**When to use:** When importing from stdin (pipe)
**Example:**
```go
// Source: adaptation of existing SpoolImport (internal/lifecycle/import.go:42-89)
func SpoolFromReader(r io.Reader) (*ImportSource, error) {
    if r == nil {
        return nil, errors.New("import archive is required")
    }
    spool, err := os.CreateTemp("", ".dcontext-import-*.spool")
    if err != nil {
        return nil, fmt.Errorf("create immutable import spool: %w", err)
    }
    remove := true
    defer func() {
        if remove {
            _ = spool.Close()
            _ = os.Remove(spool.Name())
        }
    }()
    if _, err := io.Copy(spool, r); err != nil {
        return nil, fmt.Errorf("copy import archive: %w", err)
    }
    if err := spool.Sync(); err != nil {
        return nil, fmt.Errorf("sync immutable import spool: %w", err)
    }
    if _, err := spool.Seek(0, io.SeekStart); err != nil {
        return nil, err
    }
    inspection, err := archive.Inspect(spool)
    if err != nil {
        return nil, err
    }
    hash, err := hashSeekable(spool)
    if err != nil {
        return nil, err
    }
    if _, err := spool.Seek(0, io.SeekStart); err != nil {
        return nil, err
    }
    remove = false
    // SourcePath: empty string signals stdin — SourcePathChanged will be skipped
    return &ImportSource{File: spool, Inspection: inspection, ArchiveHash: hash, SourcePath: ""}, nil
}
```

### Pattern 2: Name Override in Import
**What:** Patch `source.Inspection.RootName` and adjust envDir/ctxName before lock acquisition
**When to use:** When `--name` flag is provided
**Example:**
```go
// Source: existing Import function (internal/lifecycle/import.go:154-256)
// In cmd/dcontext/import.go, before calling lifecycle.Import:
name := source.Inspection.RootName
if overrideName != "" {
    if err := create.ValidateName(overrideName); err != nil {
        return err
    }
    name = overrideName
}
// Then pass name to lock acquisition and lifecycle.Import
```

### Anti-Patterns to Avoid
- **Skipping archive validation for stdin:** Two-pass Inspect→Extract is non-negotiable; stdin can carry corrupt data
- **Modifying archive bytes for name override:** Decompress-patch-recompress breaks integrity; apply at directory level
- **Writing status to stdout during stdin import:** All user messages go to `cmd.ErrOrStderr()`
- **Using `os.Stdin` directly in SpoolImport:** `os.Stdin.Stat()` returns non-regular mode; use `SpoolFromReader` path

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Stdin buffering | `io.ReadAll` (memory) | `os.CreateTemp` + `io.Copy` (disk) | Archives can be 10GB+; memory exhaustion |
| TTY detection | Custom `isatty` implementation | `os.Stdin.Stat()` + `ModeCharDevice` check | Go stdlib is sufficient; no dependency needed |
| Name validation | Custom regex | `create.ValidateName` | Already exists, tested, pinned charset |
| Archive validation for stdin | Single-pass extract | Two-pass `archive.Inspect` then `Extract` | Existing code handles non-seekable readers via internal spool |

**Key insight:** The archive package's `Extract` function (archive.go:623) already handles non-seekable `io.Reader` by spooling to a temp file internally. The lifecycle-level `SpoolFromReader` exists to provide the `ImportSource` struct with hash and inspection data for the lock-then-revalidate pattern.

## Common Pitfalls

### Pitfall 1: Non-seekable stdin breaks SpoolImport
**What goes wrong:** `SpoolImport` calls `input.Stat()` and `input.Seek(0)` — both fail on pipes with `ESPIPE`
**Why it happens:** SpoolImport assumes seekable regular file input
**How to avoid:** New `SpoolFromReader(r io.Reader)` path skips `IsRegular()` and `Seek()` checks on input side; spool file itself is still seekable
**Warning signs:** `import archive must be a regular file` error when piping

### Pitfall 2: --name flag creates env.json/directory/context triple mismatch
**What goes wrong:** Archive env.json says `"name": "original"` but directory is `newname` and context is `dcontext-newname`
**Why it happens:** Archive format hardcodes name at three levels; current `validateEnv` rejects name != root
**How to avoid:** Apply `--name` AFTER `archive.Inspect` validation, at the staging directory level: patch env.json `name` field, rename extraction root dir, reset `previousContext`
**Warning signs:** `archive invalid: env.json name does not match root` after import

### Pitfall 3: SourcePathChanged fails for stdin (no file path)
**What goes wrong:** `SourcePathChanged` calls `os.Stat(path)` on `/dev/stdin` which doesn't exist or returns wrong identity
**Why it happens:** SourcePathChanged assumes a real file path; stdin has none
**How to avoid:** Skip `SourcePathChanged` when `source.SourcePath == ""` (stdin signal); stdin is consumed once, no replacement possible
**Warning signs:** `recheck import archive identity: stat /dev/stdin: no such file`

### Pitfall 4: TTY stdin hangs forever
**What goes wrong:** User types `docker dcontext import` without piping — process blocks waiting for terminal input
**Why it happens:** stdin from terminal is a character device, not a pipe
**How to avoid:** Check `os.Stdin.Stat()` for `ModeCharDevice`; print warning to stderr and exit 1
**Warning signs:** Process appears hung; Ctrl-C required

### Pitfall 5: ImportSource.SourcePath used as lock key
**What goes wrong:** `source.SourcePath` is `""` for stdin, but `acquireMutationLocks(stateRoot, name)` uses the name from `source.Inspection.RootName` — which is correct. However, if code elsewhere uses SourcePath for locking, it would break.
**Why it happens:** SourcePath is used for lock key in some code paths
**How to avoid:** Verify all lock acquisition uses `name` (from Inspection.RootName or override), not SourcePath. Existing code already does this correctly at cmd/import.go:38.
**Warning signs:** Lock contention errors or deadlocks with stdin import

## Code Examples

### Stdin Detection in Cobra Command
```go
// Source: adaptation of existing cmd/dcontext/import.go:18
// Current: Args: cobra.ExactArgs(1)
// New:
Args: cobra.ArbitraryArgs,
RunE: func(cmd *cobra.Command, args []string) error {
    if len(args) > 1 {
        return fmt.Errorf("expected 0 or 1 arguments, got %d", len(args))
    }
    // ... rest of implementation
}
```

### TTY Detection
```go
// Source: Go stdlib os package — standard pattern
info, err := os.Stdin.Stat()
if err != nil {
    return fmt.Errorf("check stdin: %w", err)
}
if info.Mode()&os.ModeCharDevice != 0 {
    fmt.Fprintln(cmd.ErrOrStderr(), "warning: reading from terminal, pipe a file instead")
    return errors.New("stdin is a terminal")
}
```

### SourcePathChanged Bypass
```go
// Source: existing cmd/dcontext/import.go:43-48
// Current:
changed, err := lifecycle.SourcePathChanged(source.SourcePath, source)
if err != nil { ... }
if changed { return errors.New("import archive changed...") }
// New: skip for stdin
if source.SourcePath != "" {
    changed, err := lifecycle.SourcePathChanged(source.SourcePath, source)
    if err != nil { ... }
    if changed { return errors.New("import archive changed...") }
}
```

### Name Override Application
```go
// Source: existing internal/lifecycle/import.go:165
// Current:
name := source.Inspection.RootName
// New:
name := source.Inspection.RootName
if overrideName != "" {
    name = overrideName
    source.Inspection.RootName = name
}
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| `SpoolImport` requires seekable `*os.File` | New `SpoolFromReader` accepts any `io.Reader` | Phase 5 | stdin import enabled |
| `ExactArgs(1)` enforces file path | `ArbitraryArgs` + manual 0/1 validation | Phase 5 | stdin detection |
| `SourcePathChanged` always runs | Skip when `SourcePath == ""` | Phase 5 | stdin validation simplified |
| Name always from archive | `--name` overrides post-validation | Phase 5 | env rename on import |

**Deprecated/outdated:**
- `cobra.ExactArgs(1)` on import command — replaced by `ArbitraryArgs` + manual check
- `info.Mode().IsRegular()` check in SpoolImport — remains for file path, bypassed for stdin

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|-------|---------|---------------|
| A1 | `archive.Inspect` accepts `io.Reader` and works with temp-spooled stdin | Standard Stack | Medium — would require archive package changes |
| A2 | `create.ValidateName` rejects path traversal characters (`..`, `/`) | Don't Hand-Roll | Low — code inspection confirms regex `^[a-z0-9._-]+$` |
| A3 | `Import()` can accept an override name without changing its signature significantly | Architecture Patterns | Low — override is a local variable substitution |
| A4 | `hashSeekable` works on the temp-spooled file (it's a regular seekable file) | Code Examples | Low — same as current SpoolImport behavior |

## Open Questions

1. **ImportSource.SourcePath empty string convention** — Is empty string the right sentinel for "stdin source" or should a dedicated bool field be added?
   - What we know: Current code uses `source.SourcePath` only in `SourcePathChanged` call
   - What's unclear: Whether other code paths read SourcePath for non-identity purposes
   - Recommendation: Use empty string sentinel; grep confirms SourcePath is only used in SourcePathChanged

2. **env.json name patching location** — Should name override patch env.json inside the stage directory before the atomic rename?
   - What we know: `normalImport`/`forceImport` write env.json with status="running" at the end
   - What's unclear: Whether env.json name field needs patching before or after the atomic rename
   - Recommendation: Patch inside stage dir before atomic rename; the final env.json write (status="running") will use the correct name from the `name` variable

3. **Context reset of previousContext** — Should `--name` import reset `previousContext` to `"default"` or keep the archived value?
   - What we know: Archived `previousContext` is meaningless on the new machine
   - What's unclear: Whether resetting to "default" could conflict with existing contexts
   - Recommendation: Reset to "default" — matches normalImport behavior when no old env exists

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|------------|------------|-----------|---------|----------|
| Go | Build/test | ✓ | 1.25.9 | — |
| Docker | UAT tests | ✓ | — | — |
| rclone (Docker) | Phase 7 UAT | — | — | N/A for Phase 5 |

**Missing dependencies with no fallback:** None — Phase 5 is code-only changes.

## Validation Architecture

> nyquist_validation is disabled in `.planning/config.json` — this section omitted per config.

## Security Domain

### Applicable ASVS Categories

| ASVS Category | Applies | Standard Control |
|---------------|---------|-----------------|
| V5 Input Validation | yes | `create.ValidateName` rejects unsafe names; `archive.Inspect` validates archive structure |
| V4 Access Control | yes | Mutation locks prevent concurrent import races |

### Known Threat Patterns for Go CLI

| Pattern | STRIDE | Standard Mitigation |
|---------|--------|---------------------|
| Path traversal via `--name` | Tampering | `create.ValidateName` regex `^[a-z0-9._-]+$` rejects `/` and `..` |
| Corrupt archive from stdin | Tampering | Two-pass Inspect→Extract; never skip validation |
| TTY hang from forgotten pipe | Denial of Service | `ModeCharDevice` check exits immediately |

## Sources

### Primary (HIGH confidence)
- [VERIFIED: cmd/dcontext/import.go:18] — cobra.ExactArgs(1) to be changed to ArbitraryArgs
- [VERIFIED: internal/lifecycle/import.go:42-89] — SpoolImport: IsRegular + Seek checks
- [VERIFIED: internal/lifecycle/import.go:102-126] — SourcePathChanged: os.Stat on file path
- [VERIFIED: internal/lifecycle/import.go:154-256] — Import function: reinspectSource, name usage
- [VERIFIED: internal/archive/archive.go:345-422] — Inspect: accepts io.Reader, streaming zstd+tar validation
- [VERIFIED: internal/archive/archive.go:623-688] — Extract: handles non-seekable io.Reader via internal spool
- [VERIFIED: internal/archive/archive.go:855-866] — validateEnv: env.Name must match root
- [VERIFIED: internal/create/name.go:34-48] — ValidateName: regex charset, max length, reserved prefix
- [VERIFIED: internal/lifecycle/export.go:19-106] — Export: file-based pattern for reference
- [VERIFIED: internal/lifecycle/lifecycle.go:23-35] — RunOptions struct
- [VERIFIED: internal/lifecycle/lifecycle.go:78-80] — ArchiveExtractor interface: *os.File parameter

### Secondary (MEDIUM confidence)
- [CITED: github.com/docker/cli] — docker load convention: zero args = stdin
- [CITED: pkg.go.dev/os] — os.Stdin.Stat() ModeCharDevice for TTY detection

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH — no new dependencies; all existing packages confirmed in go.mod
- Architecture: HIGH — thorough codebase analysis with exact line references and modification points
- Pitfalls: HIGH — 5 pitfalls identified with source code locations and prevention strategies

**Research date:** 2026-08-14
**Valid until:** 2026-09-14 (stable — Go stdlib + existing packages, no fast-moving deps)
