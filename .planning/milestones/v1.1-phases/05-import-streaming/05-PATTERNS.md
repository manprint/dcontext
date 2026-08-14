# Phase 5: Import Streaming - Pattern Map

**Mapped:** 2026-08-14
**Files analyzed:** 4
**Analogs found:** 4 / 4

## File Classification

| New/Modified File | Role | Data Flow | Closest Analog | Match Quality |
|-------------------|------|-----------|----------------|---------------|
| `cmd/dcontext/import.go` | cobra command | request-response | `cmd/dcontext/export.go` | exact (same pattern) |
| `internal/lifecycle/import.go` | lifecycle service | file-I/O | `internal/lifecycle/import.go` (SpoolImport) | self (adapt existing) |
| `internal/lifecycle/import_test.go` | unit test | — | `internal/lifecycle/import_test.go` | self (extend) |
| `cmd/dcontext/export_import_test.go` | unit test | — | `cmd/dcontext/export_import_test.go` | self (extend) |

## Pattern Assignments

### `cmd/dcontext/import.go` (cobra command, request-response)

**Analog:** `cmd/dcontext/export.go` (identical cobra wiring pattern)

**Imports** (current, lines 1-11):
```go
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"dcontext/internal/lifecycle"
)
```

**Cobra command skeleton** (lines 13-65 — full file is the pattern):
```go
func newImportCommand() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "import <file>",
		Short: "Import an environment archive",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := lifecycle.Guard(cmd.Context(), true); err != nil {
				return err
			}
			// ... lifecycle logic ...
		},
	}
	cmd.Flags().BoolVarP(&force, "force", "f", false, "replace an existing environment")
	return cmd
}
```

**Key modifications needed:**

1. **Args validation** (line 18): Change `cobra.ExactArgs(1)` to `cobra.ArbitraryArgs` + manual 0/1 check (D-05, D-06):
```go
Args: cobra.ArbitraryArgs,
RunE: func(cmd *cobra.Command, args []string) error {
    if len(args) > 1 {
        return fmt.Errorf("expected 0 or 1 arguments, got %d", len(args))
    }
```

2. **Stdin detection branch** (after line 20): Insert stdin path when `len(args) == 0` (D-05):
```go
// TTY guard before any stdin read
if len(args) == 0 {
    info, err := os.Stdin.Stat()
    if err != nil {
        return fmt.Errorf("check stdin: %w", err)
    }
    if info.Mode()&os.ModeCharDevice != 0 {
        fmt.Fprintln(cmd.ErrOrStderr(), "warning: reading from terminal, pipe a file instead")
        return errors.New("stdin is a terminal")
    }
}
```

3. **Input source selection** (line 23-26): Branch between `os.Open(args[0])` and `os.Stdin`:
```go
var input *os.File
if len(args) == 0 {
    input = os.Stdin
} else {
    var err error
    input, err = os.Open(args[0])
    if err != nil {
        return fmt.Errorf("open import archive: %w", err)
    }
}
```

4. **Spool call** (line 27): Use `SpoolFromReader` for stdin, `SpoolImport` for file (D-09):
```go
var source *lifecycle.ImportSource
var err error
if len(args) == 0 {
    source, err = lifecycle.SpoolFromReader(input)
} else {
    source, err = lifecycle.SpoolImport(input)
}
```

5. **--name flag registration** (after line 63): Add alongside force flag (D-01):
```go
var nameOverride string
cmd.Flags().StringVar(&nameOverride, "name", "", "override environment name on import")
```

6. **Name override application** (after line 32, before lock acquisition): Patch `source.Inspection.RootName` (D-02):
```go
if nameOverride != "" {
    if err := create.ValidateName(nameOverride); err != nil {
        return err
    }
    source.Inspection.RootName = nameOverride
}
name := source.Inspection.RootName
```

7. **SourcePathChanged bypass** (lines 43-49): Skip for stdin (D-10):
```go
if source.SourcePath != "" {
    changed, err := lifecycle.SourcePathChanged(source.SourcePath, source)
    if err != nil {
        return fmt.Errorf("recheck import archive identity: %w", err)
    }
    if changed {
        return errors.New("import archive changed between validation and lock acquisition")
    }
}
```

**Additional import needed:** `"dcontext/internal/create"` for `create.ValidateName`.

---

### `internal/lifecycle/import.go` (lifecycle service, file-I/O)

**Analog:** `internal/lifecycle/import.go` SpoolImport (lines 42-89) — self-adapt

**SpoolImport pattern** (lines 42-89 — the template for SpoolFromReader):
```go
func SpoolImport(input *os.File) (*ImportSource, error) {
	if input == nil {
		return nil, errors.New("import archive is required")
	}
	info, err := input.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat import archive: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("import archive must be a regular file")
	}
	if _, err := input.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("import archive must be seekable: %w", err)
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
	if _, err := io.Copy(spool, input); err != nil {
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
	return &ImportSource{File: spool, Inspection: inspection, ArchiveHash: hash, SourcePath: input.Name(), FileID: fileIdentity(info)}, nil
}
```

**New function SpoolFromReader** — copy SpoolImport, remove `Stat`/`IsRegular`/`Seek` input checks, change `input.Name()` to `""`:
```go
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
	return &ImportSource{File: spool, Inspection: inspection, ArchiveHash: hash, SourcePath: ""}, nil
}
```

Key differences from SpoolImport:
- Accepts `io.Reader` not `*os.File`
- No `Stat()`, `IsRegular()`, `Seek()` on input — stdin is non-seekable
- `SourcePath: ""` sentinel signals stdin (SourcePathChanged bypass)
- No `FileID` — stdin has no stable identity
- Same cleanup pattern: `defer os.Remove(spool.Name())` via `remove` flag

**SourcePathChanged bypass** — no change needed in this file; the bypass lives in `cmd/dcontext/import.go` which checks `source.SourcePath != ""` before calling.

---

### `internal/lifecycle/import_test.go` (unit test, extend existing)

**Analog:** `internal/lifecycle/import_test.go` (lines 110-151) — `validImportSource` helper

**Test helper pattern** (lines 110-151):
```go
func validImportSource(t *testing.T, name string) *ImportSource {
	t.Helper()
	var compressed bytes.Buffer
	enc, err := zstd.NewWriter(&compressed)
	// ... build tar.zst archive in memory ...
	file, err := os.CreateTemp(t.TempDir(), "archive-*.tar.zst")
	// ... write compressed bytes, seek to 0 ...
	source, err := SpoolImport(file)
	_ = file.Close()
	if err != nil {
		t.Fatal(err)
	}
	return source
}
```

**Fake patterns** (lines 23-108): `importArchiveOpsFake`, `importExtractorFake`, `importHostFake`, `importCtxFake`, `permissiveSpaceChecker` — reuse as-is.

**New tests to add:**

1. `TestSpoolFromReaderBuffersToTempAndReturnsEmptySourcePath` — pipe `validImportSource` bytes through `io.Pipe`, verify `SourcePath == ""`
2. `TestSpoolFromReaderRejectsNilReader` — nil input → error
3. `TestImportWithNameOverrideUsesOverriddenName` — create source with name "original", pass override "custom", verify `envDir` and `ctxName` use "custom"
4. `TestSourcePathChangedSkippedWhenEmpty` — `SourcePathChanged("")` not called when `SourcePath == ""`

---

### `cmd/dcontext/export_import_test.go` (unit test, extend existing)

**Analog:** `cmd/dcontext/export_import_test.go` (lines 16-88)

**Test pattern** (lines 16-28): cobra command + `ExecuteContext` + error string assertion:
```go
func TestExportAndImportCommandsHaveExactArgumentsAndForceFlag(t *testing.T) {
	if err := newExportCommand().ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "accepts 1 arg") {
		t.Fatalf("export missing-argument error = %v", err)
	}
	if err := newImportCommand().ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "accepts 1 arg") {
		t.Fatalf("import missing-argument error = %v", err)
	}
}
```

**Guard test pattern** (lines 30-53): Set `DOCKER_HOST`, verify guard blocks without leaking value.

**New tests to add:**

1. `TestImportCommandAcceptsZeroOrOneArgs` — verify 0 args and 1 arg both accepted, 2 args rejected
2. `TestImportCommandRejectsTTYStdin` — mock stdin as `ModeCharDevice`, verify stderr warning
3. `TestImportCommandNameFlagWired` — verify `--name` flag exists on command
4. `TestImportCommandRejectsTwoArgs` — `newImportCommand().SetArgs([]string{"a", "b"})` → error contains "0 or 1"

---

## Shared Patterns

### Cobra Command Structure
**Source:** `cmd/dcontext/export.go` (full file)
**Apply to:** `cmd/dcontext/import.go`
```go
func newExportCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "export <name>",
		Short: "Export a stopped dind environment",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := lifecycle.Guard(cmd.Context(), true); err != nil {
				return err
			}
			// ... validation, lock, lifecycle call ...
		},
	}
}
```
All cobra commands follow: Guard → validate → locks → lifecycle call with `RunOptions{Stderr: cmd.ErrOrStderr(), Host: host, ...}`

### Temp File Cleanup (remove flag pattern)
**Source:** `internal/lifecycle/import.go` lines 60-66
**Apply to:** `SpoolFromReader`
```go
remove := true
defer func() {
    if remove {
        _ = spool.Close()
        _ = os.Remove(spool.Name())
    }
}()
// ... on success ...
remove = false
return &ImportSource{...}, nil
```
Pattern: set `remove = true`, defer cleanup, set `remove = false` on success. Caller's `source.Close()` handles final cleanup.

### Guard-First Mutation Pattern
**Source:** `internal/lifecycle/lifecycle.go` lines 205-213
**Apply to:** All mutation commands
```go
func Guard(ctx context.Context, mutating bool) error {
    if !mutating {
        return nil
    }
    if err := contextops.CheckEnvVars(); err != nil {
        return fmt.Errorf("docker context guard: %w", err)
    }
    return nil
}
```
Every mutating command calls `lifecycle.Guard(cmd.Context(), true)` as first line of `RunE`.

### Mutation Lock Pattern
**Source:** `cmd/dcontext/import.go` lines 34-42
**Apply to:** Any command doing environment mutation
```go
stateRoot, root, err := mutationRoots()
if err != nil {
    return err
}
locks, err := acquireMutationLocks(stateRoot, name)
if err != nil {
    return err
}
defer locks.Unlock()
```
Lock acquisition always uses the environment `name` (not source path).

### Error Wrapping Convention
**Source:** `internal/lifecycle/import.go` throughout
**Apply to:** All new functions
```go
// Format: fmt.Errorf("verb noun: %w", err) or fmt.Errorf("verb noun: detail: %w", err)
return nil, fmt.Errorf("create immutable import spool: %w", err)
return nil, fmt.Errorf("copy import archive: %w", err)
return nil, fmt.Errorf("sync immutable import spool: %w", err)
```

### Testing: Fake-Based Lifecycle Tests
**Source:** `internal/lifecycle/import_test.go` lines 23-108
**Apply to:** New tests for SpoolFromReader, OverrideName
- `importArchiveOpsFake` implements `ArchiveOps`
- `importExtractorFake` implements `ArchiveExtractor`
- `importHostFake` implements `ImportHost`
- `importCtxFake` implements `ImportContext`
- `permissiveSpaceChecker` bypasses disk space check

### Stderr for User Messages
**Source:** `internal/lifecycle/export.go` line 104
**Apply to:** TTY warning in import command
```go
fmt.Fprintf(opts.Stderr, "environment '%s' exported to %s\n", name, final)
```
All user-facing status goes to `cmd.ErrOrStderr()`, never stdout.

## No Analog Found

None — all patterns exist in the codebase.

## Metadata

**Analog search scope:** `cmd/dcontext/`, `internal/lifecycle/`, `internal/create/`, `internal/archive/`
**Files scanned:** 8
**Pattern extraction date:** 2026-08-14
