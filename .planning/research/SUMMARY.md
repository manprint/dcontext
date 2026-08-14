# Project Research Summary

**Project:** dcontext v1.1 — stdin/stdout streaming, --name flag, rclone UAT
**Domain:** Go CLI plugin (Docker context) — streaming import/export additions
**Researched:** 2026-08-14
**Confidence:** HIGH

## Executive Summary

dcontext is a Go CLI plugin that manages Docker context environments with archive-based import/export. v1.1 adds Unix pipe composition: `rclone cat | dcontext import` and `dcontext export | rclone rcat`. No new dependencies required — the existing archive package already handles non-seekable readers via spooling. The work is wiring stdin/stdout paths through the lifecycle layer, not new technology.

The recommended approach: adapt `SpoolImport` to accept `io.Reader` (buffer stdin to temp, then inspect normally), add writer-based export (skip temp file + atomic rename, write directly to `cmd.OutOrStdout()`), and apply `--name` as a post-extraction directory/env.json rename. Three phases: (1) --name flag + stdin import, (2) stdout export, (3) dockerized rclone round-trip UAT.

Key risks: non-seekable stdin breaks SpoolImport's identity model (solvable with `SpoolFromReader`), export loses atomic commit when streaming to pipe (accept best-effort, validate with temp file), and `--name` creates env.json/directory/context triple mismatch (patch env.json after extraction). All pitfalls have clear prevention strategies in the existing codebase patterns.

## Key Findings

### Recommended Stack

No new dependencies. Everything needed is Go stdlib + existing packages.

**Core technologies:**
- Go 1.25.9 — already in use, no compat issues
- cobra 1.10.2 — `cmd.OutOrStdout()` handles stdout piping natively
- klauspost/compress 1.19.2 — streaming zstd encoder/decoder, proven in v1.0
- moby/moby client 0.5.1 — Docker API, unchanged
- archive/tar (stdlib) — PAX format, unchanged
- io.Pipe() (stdlib) — goroutine pipe for export streaming (if needed)

**Development tools:**
- rclone/rclone:latest Docker image — UAT testing, not Go SDK
- Existing `make test-e2e` + t-*.sh script pattern

### Expected Features

**Must have (table stakes) — P1:**
- Import from stdin — `rclone cat | dcontext import` (Unix pipe composition)
- Export to stdout — `dcontext export | rclone rcat` (Unix pipe composition)
- `--name` flag on import — rename environment without manual post-import

**Should have (competitive) — P2:**
- SIGPIPE-safe zstd streaming — prevent broken pipe errors when downstream closes early
- Terminal detection on stdin — warn if stdin is TTY, prevent hang
- Progress/status to stderr only — never pollute stdout when `--stdout` active

**Defer (v2+):**
- `export --stdout --format json` — structured output for scripting
- Progress bar on stderr for large exports

### Architecture Approach

Current system: cmd layer (cobra) → lifecycle layer (export/import) → archive layer (pack/inspect/extract) → dockerops (helper containers). The archive layer already accepts `io.Reader`/`io.Writer` — no changes needed there. Modifications concentrate in cmd and lifecycle layers.

**Major components to modify:**
1. `cmd/dcontext/import.go` — add `--name` flag, stdin detection
2. `cmd/dcontext/export.go` — add `--stdout` flag, wire writer
3. `internal/lifecycle/import.go` — add `SpoolFromReader`, `OverrideName`, stdin bypass
4. `internal/lifecycle/export.go` — add writer-based export path

**Components unchanged:**
- `internal/archive/` — Pack/Inspect/Extract already accept io.Reader/io.Writer
- `internal/dockerops/` — helper container transport unchanged
- `cmd/dcontext/main.go` — helper mode unchanged

**Key constraints:**
- SpoolImport requires seekable regular file → new `SpoolFromReader` path
- Export atomic rename pattern → skip for stdout, write directly
- `SourcePathChanged` depends on file path → skip for stdin (no path to re-check)
- `validateEnv` checks env.json name == root → `--name` override applied AFTER inspection

### Critical Pitfalls

1. **Non-seekable stdin breaks SpoolImport** — `IsRegular()` and `Seek(0)` fail on pipes. Create `SpoolImportReader(r io.Reader)` that buffers to temp file without seekability precondition. Skip `SourcePathChanged` for stdin.

2. **Export to stdout loses atomic commit** — partial writes corrupt the pipe. Use temp-file-first approach: validate archive in temp, then stream to stdout. Always `defer enc.Close()` and check Close error.

3. **`--name` flag triple mismatch** — env.json name, directory name, and context name diverge. After extraction: patch env.json `name` field, rename extraction root dir, reset `previousContext` to `"default"`.

4. **Broken pipe kills export silently** — rclone closes stdin early, export exits 0 with incomplete archive. Check every write return value; never ignore `io.Copy` or `enc.Close` errors.

5. **zstd encoder close semantics** — `enc.Close()` flushes final frame; skipping it produces truncated archive. Use named return to capture Close error: `defer func() { if cErr := enc.Close(); cErr != nil && err == nil { err = cErr } }()`.

## Implications for Roadmap

### Phase 1: --name Flag + Stdin Import

**Rationale:** Name override is simplest (low complexity, immediate value). Stdin import depends on `SpoolFromReader` which is straightforward adaptation of existing spool pattern. Both modify the import entry point — build together.

**Delivers:**
- `docker dcontext import --name <newname> <file>` — rename on file import
- `docker dcontext import < file.tar.zst` or `rclone cat | docker dcontext import` — stdin import

**Addresses:** IMP-01 (--name flag), IMP-02 (stdin import) from FEATURES.md

**Avoids pitfalls:**
- P1: non-seekable stdin → `SpoolFromReader` buffers to temp, skips seek checks
- P3: triple mismatch → patch env.json + rename dir AFTER validation
- P7: skipping validation → enforce two-pass Inspect→Extract even for stdin
- P8: context with --name → context created with new name parameter

**Key code changes:**
- `cmd/dcontext/import.go`: `--name` flag, stdin detection (`len(args) == 0`)
- `internal/lifecycle/import.go`: `SpoolFromReader(io.Reader)`, `OverrideName` param, `SourcePathChanged` bypass

**Research flags:** Low — all patterns well-documented in existing codebase. Standard Go I/O adaptation.

### Phase 2: Stdout Export

**Rationale:** Export to writer is simpler than stdin import (no spool needed). Depends on understanding rclone rcat expectations. Builds on Phase 1 patterns.

**Delivers:**
- `docker dcontext export <name> --stdout | rclone rcat ...` — stdout export
- All status/progress to stderr when stdout active

**Addresses:** IMP-03 (stdout export) from FEATURES.md

**Uses:** cobra `cmd.OutOrStdout()`, klauspost/compress zstd streaming

**Implements:** writer-based export path in `internal/lifecycle/export.go`

**Avoids pitfalls:**
- P2: lost atomic commit → temp-file-first, validate before pipe
- P4: broken pipe → check write errors, clear error message on failure
- P5: zstd close → named return captures Close error
- P11: stdout pollution → all diagnostic output to `opts.Stderr`

**Key code changes:**
- `cmd/dcontext/export.go`: `--stdout` flag, pass `os.Stdout` as writer
- `internal/lifecycle/export.go`: `Export()` accepts `io.Writer` instead of `outputDir` (nil = file mode)

**Research flags:** Low — standard Go io.Writer pattern. Validate rclone timeout behavior during UAT.

### Phase 3: Dockerized rclone UAT

**Rationale:** Integration test that exercises full stdin/stdout pipeline with real rclone. Must come after both streaming paths work.

**Delivers:**
- `t-27-import-stdin.sh` — pipe archive through cat, verify import
- `t-28-import-name-override.sh` — import with --name, verify renamed env
- `t-29-export-stdout.sh` — export to stdout, verify archive valid
- `t-30-rclone-roundtrip.sh` — export→rclone rcat→rclone cat→import round-trip

**Addresses:** IMP-04 (rclone integration testing) from FEATURES.md

**Avoids pitfalls:**
- P6: leaked containers → `docker run --rm`, trap cleanup, `register_owned_fixture`
- P10: .partial residue → UAT cleanup handles both `<target>` and `<target>.partial`

**Research flags:** Low — follows existing `t-*.sh` UAT pattern. Docker container lifecycle is standard.

### Phase Ordering Rationale

- **Phase 1 before Phase 2:** stdin import is the more complex change (SpoolFromReader adaptation); doing it first de-risks the harder work. --name flag is trivial and pairs naturally.
- **Phase 2 before Phase 3:** stdout export is simpler than stdin import but needs real pipe validation. Phase 3 provides the integration test.
- **All phases independent of new dependencies:** No stack changes means no version compatibility risk.

### Research Flags

Phases likely needing deeper research during planning:
- **None** — all patterns well-documented, existing codebase provides clear templates

Phases with standard patterns (skip research-phase):
- **Phase 1:** Standard Go io.Reader adaptation, existing SpoolImport pattern
- **Phase 2:** Standard Go io.Writer pattern, existing cobra stdout API
- **Phase 3:** Existing UAT script pattern, Docker container lifecycle

## Confidence Assessment

| Area | Confidence | Notes |
|------|------------|-------|
| Stack | HIGH | No new dependencies; all existing packages with proven compatibility |
| Features | HIGH | Clear requirements from Docker CLI conventions and rclone docs |
| Architecture | HIGH | Thorough codebase analysis with modification map and constraint identification |
| Pitfalls | HIGH | 12 pitfalls with source code references and prevention strategies |

**Overall confidence:** HIGH

### Gaps to Address

- **rclone timeout behavior in Docker:** How long does `rclone rcat` wait for stdin? Default is generous but should validate during UAT. Handle during Phase 3.
- **SIGPIPE + zstd encoder interaction:** Go ignores SIGPIPE on non-terminal stdout, but write errors must propagate through encoder layers. Validate during Phase 2 implementation.
- **Concurrent stdin import disk usage:** Two 10GB archive spools = 20GB temp. Document but don't block. Handle during Phase 1 documentation.

## Sources

### Primary (HIGH confidence)
- Codebase analysis: `internal/lifecycle/export.go`, `internal/lifecycle/import.go` — current export/import pipeline
- Codebase analysis: `internal/archive/archive.go` — Pack, Inspect, Extract (non-seekable reader handling)
- Codebase analysis: `cmd/dcontext/export.go`, `cmd/dcontext/import.go` — current CLI commands
- Go stdlib `io.Pipe()`, `os.Stdin` — standard streaming patterns
- cobra `cmd.OutOrStdout()` — stdout writer API

### Secondary (MEDIUM confidence)
- Docker CLI docs: `docker save`/`docker load` stdout/stdin conventions
- rclone docs: `rclone cat` (stdout), `rclone rcat` (stdin)
- zstd issue #4294: SIGPIPE handling in pipe compositions

### Tertiary (LOW confidence)
- rclone Docker image behavior: container timeout, `.partial` file cleanup — needs UAT validation

---
*Research completed: 2026-08-14*
*Ready for roadmap: yes*
