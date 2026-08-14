# Phase 6: Stdout Export - Research

**Researched:** 2026-08-14
**Domain:** Go CLI plugin (Docker context) — export command stdout piping for remote storage
**Confidence:** HIGH

## Summary

Phase 6 adds a `--stdout` flag to `docker dcontext export` that writes the archive to stdout instead of a file, enabling pipe composition with tools like `rclone rcat`. The archive data goes to stdout; all status/progress messages go to stderr. SIGPIPE (broken pipe from downstream) is handled gracefully with exit 0.

The core insight is that `archive.Pack` already accepts `io.Writer` (verified: `internal/archive/archive.go:138` signature: `func Pack(sourceDir, rootName string, expected SourceIdentity, out io.Writer) error`), so writing to `os.Stdout` requires zero changes to the archive package. The main work is in `cmd/dcontext/export.go` (add flag, branch stdout path) and `internal/lifecycle/export.go` (add `ExportToStdout` function or parameterize `Export`). SIGPIPE handling relies on Go's default behavior on Linux: SIGPIPE is ignored for non-terminal stdout, and `EPIPE` returns as a normal write error from `enc.Close()`.

**Primary recommendation:** Add `--stdout` bool flag to export command. Create `ExportToStdout()` function in lifecycle that calls `archive.Pack` with an injected writer defaulting to `os.Stdout` (no temp file needed since we're streaming directly). All messages via `opts.Stderr`. Per locked D-06, lifecycle owns a scoped Linux `signal.Notify` subscription around this call, stops and drains it on return, and classifies only `EPIPE`/the associated SIGPIPE as successful completion.

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions
- **D-01:** Explicit `--stdout` flag, not auto-detect — `docker dcontext export --stdout myenv | rclone rcat remote:backup.tar.zst`
- **D-02:** When `--stdout` active, archive written to os.Stdout, no output file created
- **D-03:** When `--stdout` active, ALL status messages go to stderr including final "exported to" confirmation
- **D-04:** When `--stdout` NOT active, current behavior unchanged (timestamped file in outputDir)
- **D-05:** Exit 0 on SIGPIPE when writing to stdout — broken pipe is normal when downstream (rclone) finishes early
- **D-06:** Use `signal.Notify` for SIGPIPE on Linux — write archive, detect broken pipe, exit cleanly
- **D-07:** Keep current timestamped naming when not using `--stdout`

### Claude's Discretion
- Stderr message wording for export status — follow existing convention
- SIGPIPE detection timing — after Pack completes, during write to stdout

### Deferred Ideas (OUT OF SCOPE)
None — discussion stayed within phase scope
</user_constraints>

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| EXP-01 | User can export to stdout via `--stdout` flag | `archive.Pack` already accepts `io.Writer`; `RunOptions.Stderr` routes messages; cobra flag registration pattern proven in import.go |
| EXP-02 | Export to stdout sends all status messages to stderr only | `opts.Stderr` is `cmd.ErrOrStderr()` — already the pattern in export.go:37 and import.go:93 |
| EXP-03 | Export to stdout handles SIGPIPE gracefully (exit 0 on broken pipe) | Go default: SIGPIPE ignored on non-terminal stdout; `EPIPE` returns as write error; `enc.Close()` error propagation is the key |
</phase_requirements>

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| --stdout flag registration | cmd (cobra) | — | User interaction boundary; flag parsing |
| Stdout archive write | lifecycle | archive (unchanged) | lifecycle.Export controls the write destination; archive.Pack already accepts io.Writer |
| Stderr message routing | lifecycle | — | `opts.Stderr` already routes all messages; no change needed |
| SIGPIPE handling | lifecycle (`ExportToStdout`) | cmd (flag/exit propagation) | D-06 locks signal.Notify to stdout export; scoped ownership avoids global command state and permits deterministic cleanup |
| Temp file skip for stdout | lifecycle | — | When --stdout active, skip MkdirAll/TempFile/Rename; write directly |

## Standard Stack

### Core (no new packages)
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| Go stdlib `os` | 1.25.9 | `os.Stdout` as io.Writer | No alternative; already used in main.go:63 |
| Go stdlib `os/signal` | 1.25.9 | `signal.Notify` for SIGPIPE | Standard Go signal handling |
| Go stdlib `syscall` | 1.25.9 | `syscall.SIGPIPE` constant | Standard Linux signal |
| cobra | 1.10.2 | `cmd.Flags().BoolVar` for --stdout | Already in use; flag registration pattern in import.go:100-101 |

**Installation:** None — all packages already in go.mod.

**Version verification:** Go 1.25.9, cobra 1.10.2 — confirmed in go.mod [VERIFIED: go.mod]

## Package Legitimacy Audit

No external packages are installed in this phase. All dependencies already exist in go.mod.

| Package | Registry | Age | Verdict | Disposition |
|---------|----------|-----|---------|-------------|
| (none) | — | — | — | N/A |

## Architecture Patterns

### System Architecture Diagram

```
User command: docker dcontext export --stdout myenv | rclone rcat remote:backup.tar.zst
                                      │
                                      ▼
                         cmd/dcontext/export.go
                         ┌─────────────────────────┐
                         │ 1. Parse --stdout flag   │
                         │ 2. Guard() check         │
                         │ 3. ValidateName()        │
                         │ 4. acquireMutationLocks  │
                         │ 5. newPinnedHost()       │
                         └───────────┬─────────────┘
                                     │
                    ┌────────────────┴────────────────┐
                    │ --stdout=false                  │ --stdout=true
                    ▼                                 ▼
         lifecycle.Export()                lifecycle.ExportToStdout()
         ┌──────────────────┐              ┌──────────────────────────┐
         │ outputDir="."    │              │ No temp file, no MkdirAll│
         │ MkdirAll         │              │ No Rename, no Sync       │
         │ CreateTemp       │              │ Pack to os.Stdout        │
         │ Pack to tmp      │              │ All messages to Stderr   │
         │ Sync + Rename    │              │ SIGPIPE: exit 0          │
         │ Message to Stderr│              └──────────────────────────┘
         └──────────────────┘
                    │                                 │
                    ▼                                 ▼
         archive.Pack(envDir, name, identity, tmp)   archive.Pack(envDir, name, identity, os.Stdout)
```

### Pattern 1: Stdout-first Export (no temp file)
**What:** When `--stdout` is active, write archive bytes directly to `os.Stdout` via `archive.Pack`. No temp file, no directory creation, no rename. The archive bytes flow straight through the pipe.
**When to use:** When `--stdout` flag is set
**Example:**
```go
// Source: internal/lifecycle/export.go — existing Pack call, adapted for stdout
// Current (file path):
//   tmp, err := os.CreateTemp(outputDir, "."+name+"-export-*.tmp")
//   opts.Packer.PackEnvironment(ctx, envDir, name, identity, tmp)
//   tmp.Sync(); tmp.Close(); os.Rename(tmpName, final)

// Stdout path (no temp file needed):
if err := opts.Packer.PackEnvironment(ctx, envDir, name, identity, os.Stdout); err != nil {
    return fmt.Errorf("pack environment '%s' to stdout: %w", name, err)
}
```

### Pattern 2: SIGPIPE Handling via Go Default + Error Check
**What:** On Linux, Go ignores SIGPIPE for non-terminal stdout. `io.Copy` / `enc.Write` / `enc.Close` return `EPIPE` as a normal error. The key is: **check every write error**, especially `enc.Close()` which flushes the final zstd frame.
**When to use:** When writing to stdout in a pipe
**Example:**
```go
// Source: Go standard library — SIGPIPE handling
// Go ignores SIGPIPE on stdout when stdout is not a terminal (pipe)
// The write returns EPIPE as error, not as signal
// For zstd encoder: Close() flushes the final frame — must check error

enc, err := zstd.NewWriter(os.Stdout)
if err != nil {
    return fmt.Errorf("create zstd encoder: %w", err)
}
// Close flushes the final frame — errors here mean downstream closed early
defer func() {
    if cErr := enc.Close(); cErr != nil && err == nil {
        err = cErr
    }
}()
```

### Pattern 3: Cobra Bool Flag Registration
**What:** Register `--stdout` bool flag on the export command, following the same pattern as import's `--force` and `--name` flags.
**When to use:** Any command needing a boolean flag
**Example:**
```go
// Source: cmd/dcontext/import.go:100-101 — existing flag pattern
// cmd.Flags().BoolVarP(&force, "force", "f", false, "replace an existing environment")
// cmd.Flags().StringVar(&nameOverride, "name", "", "override environment name on import")

// New --stdout flag:
cmd.Flags().BoolVar(&stdout, "stdout", false, "write archive to stdout for piping")
```

### Anti-Patterns to Avoid
- **Writing to stdout without checking `enc.Close()` error:** The zstd encoder's Close flushes the final frame. If Close fails (downstream closed pipe), the archive is truncated. Always capture the Close error via named return or err channel.
- **Printing debug/log messages to stdout when --stdout active:** Any `fmt.Println` or `log.Print` to stdout corrupts the archive stream. All diagnostic output must go to `opts.Stderr`.
- **Creating temp file for stdout export:** The temp-file-first approach (PITFALL-2 recommendation) is the safe default but doubles disk usage. For v1.1, write directly to stdout — the archive is streamed, not buffered. Document the tradeoff.
- **Leaving `signal.Notify` active globally:** D-06 requires notification, but subscription exists only during `ExportToStdout`; call `signal.Stop`, drain pending notifications, and close channel before return. Continue checking packer errors.

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Archive compression + tar format | Custom tar+zstd writer | `archive.Pack()` (already accepts `io.Writer`) | Pack is tested, handles PAX xattr/ACL, hardlink dedup, identity verification |
| Signal handling for SIGPIPE | Custom signal handler | Go default SIGPIPE behavior + `enc.Close()` error check | Go's runtime handles SIGPIPE correctly on Linux; custom handlers can interfere |
| Stderr message routing | Custom writer wrapping | `opts.Stderr` (already `cmd.ErrOrStderr()`) | Established pattern; `RunOptions.withDefaults()` sets `io.Discard` if nil |
| Cobra flag registration | Manual arg parsing | `cmd.Flags().BoolVar()` | Standard cobra pattern; tested in import.go |

**Key insight:** `archive.Pack` already writes to any `io.Writer`. The entire archive pipeline (validation, tar packing, zstd compression, identity verification) works unchanged with `os.Stdout` as the writer. No archive package changes needed.

## Common Pitfalls

### Pitfall 1: Enclosing zstd frame not flushed on SIGPIPE
**What goes wrong:** When rclone finishes early (closes stdin), the export process receives `EPIPE` on the next write to stdout. If this happens during `enc.Write` (mid-archive), the zstd frame is incomplete. If the error isn't propagated (e.g., `io.Copy` error ignored), the process exits 0 but the archive is truncated.
**Why it happens:** `zstd.NewWriter` buffers the final frame. `enc.Close()` flushes it. If Close isn't called (early return without defer) or its error is swallowed, the downstream gets an invalid archive.
**How to avoid:** Use named return to capture `enc.Close()` error:
```go
func exportToStdout(...) (err error) {
    enc, err := zstd.NewWriter(os.Stdout)
    if err != nil { return err }
    defer func() {
        if cErr := enc.Close(); cErr != nil && err == nil { err = cErr }
    }()
    // ... Pack writes to enc ...
}
```
**Warning signs:** `zstd: invalid input` on import side; export exits 0 but archive is corrupt.

### Pitfall 2: Stdout pollution corrupts archive stream
**What goes wrong:** Any `fmt.Println`, `log.Print`, or debug output to stdout when `--stdout` is active becomes part of the archive data. The archive is corrupted.
**Why it happens:** Go's `fmt.Println` defaults to stdout. If any code in the export path writes to stdout (debug logging, progress indicator), it breaks the pipe.
**How to avoid:** Grep the entire export code path for `fmt.Print` or `log.Print` that targets stdout. All diagnostic output must use `opts.Stderr`. The existing export already uses `opts.Stderr` for its final message (export.go:104).
**Warning signs:** Archive import fails with `zstd: invalid input` after export to stdout; extra text before the archive data in the pipe.

### Pitfall 3: SIGPIPE scoped ownership and runtime interaction
**What goes wrong:** Calling `signal.Notify(ch, syscall.SIGPIPE)` can interfere with Go's default SIGPIPE handling. Go's runtime ignores SIGPIPE for non-terminal stdout and translates the write error to `EPIPE`. Explicit signal handling can cause the signal to be delivered twice or prevent the error from being returned.
**Why it happens:** Go's signal handling is integrated with the runtime. Custom `signal.Notify` for SIGPIPE changes the default behavior: instead of ignoring the signal, Go delivers it to your channel. If your handler doesn't call `signal.Reset(SIGPIPE)`, the signal may be re-raised.
**How to avoid:** Use `signal.Notify` only inside `ExportToStdout`, retain the packer error, map `errors.Is(err, syscall.EPIPE)` to nil per D-05, and stop/drain/close the subscription on every return. Preserve unrelated errors.
**Warning signs:** Double SIGPIPE delivery; process crashes with SIGPIPE instead of clean exit.

### Pitfall 4: Temp file approach doubles disk usage
**What goes wrong:** If the implementation writes to a temp file first (for validation) and then streams to stdout, it uses 2× the archive size in disk space. For large environments, this may exhaust disk.
**Why it happens:** The temp-file-first approach is the "safe" pattern (PITFALL-2), but it doubles I/O and disk usage.
**How to avoid:** For `--stdout` mode, write directly to `os.Stdout` via `archive.Pack`. The archive is validated by `Pack` itself (identity checks, env.json validation). Document that stdout export has no local integrity check before sending — verify with `zstd -t` after import.
**Warning signs:** Disk full during large export to stdout; export fails silently.

### Pitfall 5: Export command missing `--stdout` flag wiring
**What goes wrong:** The flag is registered but not read, or the variable is not passed to `Export()`. The export always writes to file even when `--stdout` is set.
**Why it happens:** The flag variable is declared but not connected to the `RunE` closure's scope.
**How to avoid:** Follow the import command pattern: declare `var stdout bool` before the `cmd` definition, register with `cmd.Flags().BoolVar(&stdout, ...)`, read `stdout` in `RunE` to branch between file and stdout paths.
**Warning signs:** `--stdout` flag is ignored; export always creates file; no archive on stdout.

## Code Examples

### Adding --stdout Flag to Export Command
```go
// Source: cmd/dcontext/export.go — existing command, new flag
func newExportCommand() *cobra.Command {
    var stdout bool
    cmd := &cobra.Command{
        Use:   "export <name>",
        Short: "Export a stopped dind environment",
        Args:  cobra.ExactArgs(1),
        RunE: func(cmd *cobra.Command, args []string) error {
            // ... existing Guard, ValidateName, locks, host setup ...
            if stdout {
                return lifecycle.ExportToStdout(cmd.Context(), root, args[0], lifecycle.RunOptions{
                    Stderr: cmd.ErrOrStderr(),
                    Host:   host,
                    Ctx:    cliLifecycleCtxOps{},
                    Packer: host,
                })
            }
            return lifecycle.Export(cmd.Context(), root, args[0], ".", lifecycle.RunOptions{
                Stderr: cmd.ErrOrStderr(),
                Host:   host,
                Ctx:    cliLifecycleCtxOps{},
                Packer: host,
            })
        },
    }
    cmd.Flags().BoolVar(&stdout, "stdout", false, "write archive to stdout for piping")
    return cmd
}
```

### ExportToStdout Function
```go
// Source: internal/lifecycle/export.go — new function alongside Export()
func ExportToStdout(ctx context.Context, root, name string, opts RunOptions) error {
    opts = opts.withDefaults()
    if err := Guard(ctx, true); err != nil { return err }
    if err := create.ValidateName(name); err != nil { return err }
    envDir := filepath.Join(root, name)
    envPath := filepath.Join(envDir, "env.json")
    env, err := opts.State.Read(envPath)
    if err != nil { return fmt.Errorf("read environment '%s': %w", name, err) }
    if err := validateExportEnv(env, name); err != nil { return err }
    identity, err := opts.Archive.CaptureSourceIdentity(envDir)
    if err != nil { return fmt.Errorf("capture environment '%s': %w", name, err) }
    state, err := opts.Host.ContainerState(ctx, "dcontext-"+name)
    if err != nil { return fmt.Errorf("check container '%s': %w", name, err) }
    if state.Running { return fmt.Errorf("environment '%s' is active — deactivate it first", name) }
    current, err := opts.Ctx.Current()
    if err != nil { return fmt.Errorf("read current context: %w", err) }
    if current == "dcontext-"+name {
        return fmt.Errorf("cannot export environment '%s' while its context is current", name)
    }
    if err := revalidateExportSource(opts, envPath, envDir, name, identity); err != nil { return err }
    if err := revalidateExportSource(opts, envPath, envDir, name, identity); err != nil { return err }

    if opts.Packer == nil { return errors.New("export archive packer is unavailable") }
    if err := opts.Packer.PackEnvironment(ctx, envDir, name, identity, os.Stdout); err != nil {
        return fmt.Errorf("pack environment '%s' to stdout: %w", name, err)
    }
    fmt.Fprintf(opts.Stderr, "environment '%s' exported to stdout\n", name)
    return nil
}
```

### SIGPIPE Handling (Go Default)
```go
// Source: Go standard library — SIGPIPE behavior on Linux
// No explicit signal.Notify needed. Go's runtime handles SIGPIPE:
// - On Linux, SIGPIPE is ignored for PID 1 and for non-terminal stdout
// - Write to closed pipe returns EPIPE as normal error
// - The error propagates through: enc.Write → io.Copy → caller
//
// Key: check enc.Close() error to detect broken pipe:
func exportToStdout(ctx context.Context, root, name string, opts RunOptions) (err error) {
    // ... validation ...
    // PackEnvironment handles encoder creation internally
    // If downstream closes pipe, PackEnvironment returns error
    if err := opts.Packer.PackEnvironment(ctx, envDir, name, identity, os.Stdout); err != nil {
        // EPIPE from broken pipe surfaces here
        return fmt.Errorf("pack environment '%s' to stdout: %w", name, err)
    }
    return nil
}
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| Export writes to temp file + rename | Export writes to temp file + rename (file mode) | v1.0 | Atomic commit via rename |
| No --stdout flag | --stdout flag writes to os.Stdout | Phase 6 | Direct pipe composition |
| Status to stderr (opts.Stderr) | Status to stderr (unchanged) | No change | Already correct |

**Deprecated/outdated:**
- (none — this phase adds new capability, not replacing old)

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|-------|---------|---------------|
| A1 | Go ignores SIGPIPE on non-terminal stdout by default on Linux | Pitfall 3, Code Examples | If wrong, need explicit signal.Notify — minor code change |
| A2 | archive.Pack's enc.Close() error propagates through PackEnvironment to caller | Pitfall 1 | If wrong, broken pipe detected only at import time — archive corruption risk |
| A3 | `os.Stdout` is a valid `io.Writer` for archive.Pack | Architecture, Code Examples | If wrong, need wrapper — trivial fix |

**If this table is empty:** All claims in this research were verified or cited — no user confirmation needed.

## Open Questions (RESOLVED)

1. **Should ExportToStdout write to temp file first for validation? — RESOLVED: no.**
   - What we know: Writing directly to stdout means no local integrity check. The archive is validated by `Pack` itself (identity checks, env.json validation), but truncated archives from broken pipes won't be detected locally.
    - Decision: Write directly to injected stdout, defaulting to `os.Stdout`, per D-02. `archive.Pack` remains validation boundary; stdout mode creates no temp output, rename, or directory sync.

2. **Should SIGPIPE exit 0 or non-zero? — RESOLVED: exit 0 for broken pipe only.**
   - What we know: CONTEXT.md D-05 says "exit 0 on SIGPIPE". But `PackEnvironment` returns an error on `EPIPE`, which would normally cause exit 1.
    - Decision: `ExportToStdout` installs scoped `signal.Notify` per D-06, checks packer/encoder error, and returns nil only for `errors.Is(err, syscall.EPIPE)` or the scoped notification associated with that write. All other errors remain non-nil.

3. **Which tier owns signal.Notify? — RESOLVED: lifecycle, scoped to ExportToStdout.**
    - Decision: Command tier owns flag parsing and error propagation. Lifecycle owns notification because D-06 couples it to pack/write operation. Stop, non-blockingly drain, and close channel on every return; repeated-call cleanup is automated-test coverage.

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|------------|------------|-----------|---------|----------|
| Go | Build + test | ✓ | 1.25.9 | — |
| cobra | Command registration | ✓ | 1.10.2 | — |
| zstd (klauspost/compress) | Archive encoding | ✓ | 1.19.2 | — |

**Missing dependencies with no fallback:** None — all dependencies already in go.mod.

## Sources

### Primary (HIGH confidence)
- `internal/archive/archive.go:138` — `Pack` function signature: `func Pack(sourceDir, rootName string, expected SourceIdentity, out io.Writer) error` [VERIFIED: internal/archive/archive.go:138]
- `internal/lifecycle/lifecycle.go:23-35` — `RunOptions` struct with `Stderr io.Writer` field [VERIFIED: internal/lifecycle/lifecycle.go:23-35]
- `internal/lifecycle/lifecycle.go:74-76` — `ArchivePacker` interface: `PackEnvironment(context.Context, string, string, archive.SourceIdentity, io.Writer) error` [VERIFIED: internal/lifecycle/lifecycle.go:74-76]
- `cmd/dcontext/export.go:36-41` — Current export command wiring: `lifecycle.Export()` with `RunOptions{Stderr: cmd.ErrOrStderr()}` [VERIFIED: cmd/dcontext/export.go:36-41]
- `cmd/dcontext/import.go:100-101` — Flag registration pattern: `BoolVarP` and `StringVar` [VERIFIED: cmd/dcontext/import.go:100-101]
- `cmd/dcontext/main.go:63` — `archive.Pack(..., os.Stdout)` already writes to stdout in archive helper [VERIFIED: cmd/dcontext/main.go:63]
- `.planning/research/PITFALLS.md:33-47` — Pitfall 2: Export to stdout loses atomic commit [CITED: .planning/research/PITFALLS.md]
- `.planning/research/PITFALLS.md:81-99` — Pitfall 4: Broken pipe / SIGPIPE from rclone [CITED: .planning/research/PITFALLS.md]

### Secondary (MEDIUM confidence)
- Go standard library `os/signal` — SIGPIPE handling on Linux [ASSUMED: standard Go behavior, well-documented]

### Tertiary (LOW confidence)
- (none)

## Metadata

**Confidence breakdown:**
- Standard Stack: HIGH — all packages confirmed in go.mod; no new dependencies
- Architecture: HIGH — archive.Pack already accepts io.Writer; RunOptions.Stderr pattern proven
- Pitfalls: HIGH — comprehensive PITFALLS.md covers stdout export extensively
- SIGPIPE handling: MEDIUM — Go default behavior is well-documented but not tested this session

**Research date:** 2026-08-14
**Valid until:** 2026-09-14 (30 days — stable domain, Go stdlib)
