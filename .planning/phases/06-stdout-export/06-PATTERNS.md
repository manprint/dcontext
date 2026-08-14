# Phase 6: Stdout Export - Pattern Map

**Mapped:** 2026-08-14
**Files analyzed:** 2 (both modifications, no new files)
**Analogs found:** 2 / 2

## File Classification

| New/Modified File | Role | Data Flow | Closest Analog | Match Quality |
|-------------------|------|-----------|----------------|---------------|
| `cmd/dcontext/export.go` | controller (cobra command) | request-response | `cmd/dcontext/import.go` | exact (flag registration + stdin/stdout branching) |
| `internal/lifecycle/export.go` | lifecycle | streaming | `internal/lifecycle/export.go` (existing) | exact (same file, add ExportToStdout variant) |

## Pattern Assignments

### `cmd/dcontext/export.go` (controller, request-response)

**Analog:** `cmd/dcontext/import.go`

**Imports pattern** (lines 1-12):
```go
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"dcontext/internal/create"
	"dcontext/internal/lifecycle"
)
```

**Flag registration pattern** (lines 100-101):
```go
cmd.Flags().BoolVarP(&force, "force", "f", false, "replace an existing environment")
cmd.Flags().StringVar(&nameOverride, "name", "", "override environment name on import")
```

**Stdin detection + branching pattern** (lines 28-58):
```go
// TTY detection when no args (stdin mode)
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
// Branch input source: stdin or file
var source *lifecycle.ImportSource
if len(args) == 0 {
	s, err := lifecycle.SpoolFromReader(os.Stdin)
	// ... stdin path
} else {
	// ... file path
}
```

**RunOptions wiring pattern** (lines 92-97):
```go
return lifecycle.Import(cmd.Context(), root, source, force, lifecycle.RunOptions{
	Stderr:    cmd.ErrOrStderr(),
	Host:      host,
	Ctx:       cliLifecycleCtxOps{},
	Extractor: host,
})
```

**Current export command** (lines 1-44 of export.go) — the file to modify:
```go
func newExportCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "export <name>",
		Short: "Export a stopped dind environment",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Guard → ValidateName → mutationRoots → acquireMutationLocks → newPinnedHost
			return lifecycle.Export(cmd.Context(), root, args[0], ".", lifecycle.RunOptions{
				Stderr: cmd.ErrOrStderr(),
				Host:   host,
				Ctx:    cliLifecycleCtxOps{},
				Packer: host,
			})
		},
	}
}
```

**New pattern to apply:** Declare `var stdout bool` before `cmd`, register with `cmd.Flags().BoolVar(&stdout, "stdout", false, "write archive to stdout for piping")`, branch in RunE:
```go
if stdout {
	return lifecycle.ExportToStdout(cmd.Context(), root, args[0], lifecycle.RunOptions{
		Stderr: cmd.ErrOrStderr(),
		Host:   host,
		Ctx:    cliLifecycleCtxOps{},
		Packer: host,
	})
}
return lifecycle.Export(cmd.Context(), root, args[0], ".", lifecycle.RunOptions{...})
```

---

### `internal/lifecycle/export.go` (lifecycle, streaming)

**Analog:** Same file — existing `Export()` function (lines 19-106)

**Core export validation pattern** (lines 20-67):
```go
func Export(ctx context.Context, root, name, outputDir string, opts RunOptions) error {
	opts = opts.withDefaults()
	if err := Guard(ctx, true); err != nil {
		return err
	}
	if err := create.ValidateName(name); err != nil {
		return err
	}
	envDir := filepath.Join(root, name)
	envPath := filepath.Join(envDir, "env.json")
	env, err := opts.State.Read(envPath)
	if err != nil {
		return fmt.Errorf("read environment '%s': %w", name, err)
	}
	if err := validateExportEnv(env, name); err != nil {
		return err
	}
	identity, err := opts.Archive.CaptureSourceIdentity(envDir)
	if err != nil {
		return fmt.Errorf("capture environment '%s': %w", name, err)
	}
	state, err := opts.Host.ContainerState(ctx, "dcontext-"+name)
	if err != nil {
		return fmt.Errorf("check container '%s': %w", name, err)
	}
	if state.Running {
		return fmt.Errorf("environment '%s' is active — deactivate it first", name)
	}
	current, err := opts.Ctx.Current()
	if err != nil {
		return fmt.Errorf("read current context: %w", err)
	}
	if current == "dcontext-"+name {
		return fmt.Errorf("cannot export environment '%s' while its context is current", name)
	}
	if err := revalidateExportSource(opts, envPath, envDir, name, identity); err != nil {
		return err
	}
	if err := revalidateExportSource(opts, envPath, envDir, name, identity); err != nil {
		return err
	}
```

**Pack call + file I/O pattern** (lines 83-105):
```go
	if opts.Packer == nil {
		return errors.New("export archive packer is unavailable")
	}
	if err := opts.Packer.PackEnvironment(ctx, envDir, name, identity, tmp); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("pack environment '%s': %w", name, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync export archive: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close export archive: %w", err)
	}
	if err := os.Rename(tmpName, final); err != nil {
		return fmt.Errorf("commit export archive: %w", err)
	}
	keep = true
	if err := syncDirectory(outputDir); err != nil {
		return fmt.Errorf("sync export directory: %w", err)
	}
	fmt.Fprintf(opts.Stderr, "environment '%s' exported to %s\n", name, final)
	return nil
```

**New ExportToStdout pattern:** Copy validation block verbatim (lines 20-67), replace Pack block (lines 68-105) with:
```go
	if opts.Packer == nil {
		return errors.New("export archive packer is unavailable")
	}
	if err := opts.Packer.PackEnvironment(ctx, envDir, name, identity, os.Stdout); err != nil {
		return fmt.Errorf("pack environment '%s' to stdout: %w", name, err)
	}
	fmt.Fprintf(opts.Stderr, "environment '%s' exported to stdout\n", name)
	return nil
```

**Key differences from Export():**
1. No `outputDir` parameter — no `MkdirAll`, no temp file, no `Rename`, no `Sync`
2. `PackEnvironment` writes to `os.Stdout` instead of `tmp`
3. Stderr message says "to stdout" instead of "to <path>"
4. No `archiveTimestamp` filename generation needed

**SIGPIPE handling:** Go ignores SIGPIPE on non-terminal stdout by default. Write errors (EPIPE) surface as normal errors from `PackEnvironment`. No explicit `signal.Notify` needed. Check `enc.Close()` error propagation through `PackEnvironment` — already handled by `archive.Pack` (line 154: `enc, err := zstd.NewWriter(out)`, with `defer enc.Close()`).

---

## Shared Patterns

### Guard-First Pattern
**Source:** `internal/lifecycle/lifecycle.go:203-213`
**Apply to:** `ExportToStdout` (same as `Export`)
```go
func Guard(ctx context.Context, mutating bool) error {
	_ = ctx
	if !mutating {
		return nil
	}
	if err := contextops.CheckEnvVars(); err != nil {
		return fmt.Errorf("docker context guard: %w", err)
	}
	return nil
}
```

### RunOptions Defaults
**Source:** `internal/lifecycle/lifecycle.go:165-201`
**Apply to:** `ExportToStdout` — call `opts = opts.withDefaults()` at top
```go
func (o RunOptions) withDefaults() RunOptions {
	if o.Stderr == nil {
		o.Stderr = io.Discard
	}
	// ... other defaults
	return o
}
```

### Stderr Message Routing
**Source:** `internal/lifecycle/export.go:104`
**Apply to:** `ExportToStdout` — all status via `opts.Stderr`
```go
fmt.Fprintf(opts.Stderr, "environment '%s' exported to stdout\n", name)
```

### Error Wrapping Convention
**Source:** `internal/lifecycle/export.go:34,45,48,55,88` (throughout)
**Apply to:** All errors use `fmt.Errorf("verb noun '%s': %w", name, err)`
```go
return fmt.Errorf("read environment '%s': %w", name, err)
return fmt.Errorf("pack environment '%s' to stdout: %w", name, err)
```

### Existing os.Stdout Usage
**Source:** `cmd/dcontext/main.go:63`
**Already proven:** `archive.Pack` writes to `os.Stdout` directly
```go
return archive.Pack(*source, *name, archive.SourceIdentity{...}, os.Stdout)
```

---

## No Analog Found

None — all patterns have clear analogs in the codebase.

## Metadata

**Analog search scope:** `cmd/dcontext/`, `internal/lifecycle/`, `internal/archive/`, `internal/dockerops/`
**Files scanned:** 7
**Pattern extraction date:** 2026-08-14
