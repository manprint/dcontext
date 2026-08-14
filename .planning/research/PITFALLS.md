# Pitfalls Research — v1.1 Import/Export Streaming + --name + rclone

**Domain:** Adding stdin/stdout streaming, `--name` flag, and dockerized rclone UAT to dcontext CLI plugin
**Researched:** 2026-08-14
**Confidence:** HIGH (source code analysis of existing export/import pipeline + standard Go I/O patterns + rclone integration docs)

## Critical Pitfalls

### Pitfall 1: Non-seekable stdin breaks SpoolImport's entire identity model

**What goes wrong:**
`SpoolImport` (import.go:42–89) enforces `info.Mode().IsRegular()` and `Seek(0, io.SeekStart)` — it validates the source by seeking back and re-reading. Stdin from `rclone cat | docker dcontext import` is a pipe: `os.Stat` returns a non-regular mode, and seeking fails with `ESPIPE`. The import command crashes before any validation. Even if you remove the regular-file check, `SourcePathChanged` (import.go:102–126) calls `os.Stat(path)` on the original filename (which for stdin is `/dev/stdin` or doesn't exist) — the identity check breaks.

**Why it happens:**
The entire import safety model is built around: (1) spool to immutable temp file, (2) validate hash/identity, (3) acquire lock, (4) re-validate identity. All of this relies on the source being a seekable regular file. Stdin is neither regular nor seekable.

**How to avoid:**
- Create a new `SpoolImportReader(r io.Reader, sourceName string) (*ImportSource, error)` path that streams from an arbitrary `io.Reader` to the spool without requiring seekability for the *input* side.
- The spool itself is still a seekable temp file (needed for the two-pass inspect+extract pattern in `archive.Extract`).
- Remove the `IsRegular()` check for the stdin path but keep it for the file path.
- `SourcePathChanged` becomes irrelevant for stdin (no original path to recheck) — skip it when source is a pipe.
- Lock acquisition timing changes: with file-based import, you can inspect before locking. With stdin, you *must* spool completely before locking (you can't re-read stdin). This means the spool-then-lock pattern is correct for stdin but the lock-then-revalidate pattern needs adjustment.
- The import command needs a new code path: detect `os.Stdin` is a pipe → `SpoolImportReader(os.Stdin, "stdin")` → skip `SourcePathChanged` → proceed to `Import`.

**Warning signs:**
`import archive must be a regular file` error when piping; `ESPIPE` on seek; `SourcePathChanged` returns error about missing file.

**Phase to address:**
Phase implementing IMP-02 (import from stdin). Must be designed together with the `--name` flag since both modify `Import`'s entry point.

---

### Pitfall 2: Export to stdout loses atomic commit — partial writes corrupt the pipe

**What goes wrong:**
Current export (export.go:68–100) writes to a temp file, syncs, then renames. The rename is the commit point — either the full archive exists or nothing. With `export --stdout`, the archive bytes go directly to the pipe (stdout → rclone rcat). If the process is killed mid-write (SIGPIPE from rclone, SIGTERM from user, OOM), the downstream receives a partial, unseekable, truncated zstd stream. There is no atomicity — the reader gets a corrupted archive with no way to detect it was incomplete.

**Why it happens:**
Pipe semantics are fire-and-forget: once bytes enter the pipe, they're committed. You cannot "un-write" them. zstd's `enc.Close()` finalizes the frame — if you never call it (because you were killed), the frame is structurally incomplete and `zstd.NewReader` will fail with `zstd: invalid input` or a checksum error. But the error surfaces at the *reader* side (rclone, or the eventual `docker dcontext import`), not at the writer side.

**How to avoid:**
- Accept that stdout export has no atomicity. Document this explicitly: "export to stdout is best-effort; verify the archive with `zstd -t` after import."
- Always call `enc.Close()` / `tw.Close()` in a deferred function — even on error. The zstd encoder needs Close to flush the final frame. Use `defer enc.Close()` immediately after creation.
- Check `enc.Close()` error. With `zstd.NewWriter`, Close can return a write error that is only visible at close time (buffered final block). If you ignore it, the reader gets a truncated stream.
- Set `SIGPIPE` signal handling to ignore (default Go behavior: SIGPIPE = program termination). Actually, Go ignores SIGPIPE on stdout when stdout is a pipe and is not a terminal. But if rclone closes its stdin early (SIGPIPE), the export process gets SIGPIPE on write, which Go translates to `EPIPE` → `io.ErrShortWrite` or similar. Handle `EPIPE` as "downstream closed early" with a clear message, not a crash.
- Consider writing to a temp file first even for `--stdout` mode, then streaming the temp file to stdout. This lets you validate the archive integrity before writing, at the cost of disk I/O. Tradeoff: doubles disk usage, but catches corruption before it enters the pipe.
- Print the archive size to stderr after completion so rclone rcurl can verify.

**Warning signs:**
`zstd: invalid input` on the import side of a pipe; export hangs without output; partial archive visible in rclone remote; no stderr message after export.

**Phase to address:**
Phase implementing IMP-03 (export to stdout). The temp-file-first approach is the safe default; document the no-temp alternative as "unsafe" for future consideration.

---

### Pitfall 3: --name flag silently creates env.json name/directory name/context name triple mismatch

**What goes wrong:**
The archive's `env.json` has `"name": "<original>"` (set at create time). The archive root directory is also `<original>/`. When importing with `--name newname`, three things diverge: (1) the directory becomes `~/.dcontext/environments/newname/` but env.json inside still says `"name": "<original>"`, (2) the Docker context is `dcontext-newname` but env.json has the old name, (3) `validateEnv` in archive.go:855–866 checks `env.Name != root` — if the archive root is `<original>` but you're extracting as `newname`, this validation fails.

**Why it happens:**
The archive format hardcodes the name at three levels: tar root directory name, env.json `name` field, and archive identity checks. The current `validateEnv` (archive.go:855) explicitly rejects env.json name ≠ root. Changing the name at import time requires updating all three, but the archive is read-only.

**How to avoid:**
- After extraction but before the atomic rename, patch `env.json` in the staged directory: update `"name"` to the new name. This is safe because the stage is a temp dir.
- Also rename the extraction subdirectory from `<original>` to `<newname>` within the stage.
- The `validateEnv` check in `archive.Inspect` runs against the *archive's* root — this is fine. The rename happens *after* inspection, during the staging phase.
- Update `Import` to accept an optional `overrideName` parameter. When set: (1) extract to stage as normal, (2) rename the extracted root dir to `overrideName`, (3) patch `env.json` name field, (4) update the inspection's `RootName` to `overrideName` for lock acquisition.
- Validate the new name with `create.ValidateName` (already required).
- The `--name` flag must be incompatible with `--force` when the target name already exists (same env, different name → confusing state). Or: allow it (force replaces the *existing* env with that name).

**Warning signs:**
`archive invalid: env.json name does not match root` after `--name` flag; Docker context pointing to wrong env directory; `activate` fails after import with custom name because env.json name ≠ directory name.

**Phase to address:**
Phase implementing IMP-01 (--name flag). Must be designed with IMP-02 (stdin import) since both modify the import entry point.

---

### Pitfall 4: Broken pipe / SIGPIPE from rclone kills export silently

**What goes wrong:**
When piping `docker dcontext export X | rclone rcat remote:file`, if rclone fails (network error, auth failure, disk full on remote), it closes its stdin early. The export process's stdout write fails with `EPIPE`. By default, Go ignores SIGPIPE on non-FD-2 file descriptors when stdout is not a terminal, but the behavior is subtle: the program receives a write error on `io.Copy`, not a signal. If the error is not checked (it often isn't in `io.Copy` calls inside `archive.Pack`), the export process exits 0 despite writing an incomplete archive. rclone also exits non-zero but the shell's `PIPEFAIL` catches this only if the user sets it.

**Why it happens:**
Go's default SIGPIPE handling: on Linux, SIGPIPE is ignored for PID 1 and for non-terminal stdout. The write to a closed pipe returns `EPIPE` as a normal error. But the error must propagate through: `enc.Write` → `tw.Write` → `io.Copy` → Pack's write callback. If any layer swallows the error (e.g., `io.Copy` to `os.Stdout` where the error is not checked), the process exits 0.

**How to avoid:**
- In `export.go`'s new stdout path: do NOT call `archive.Pack` directly. Instead, write to a temp file first (see Pitfall 2), then stream the temp file to stdout with checked `io.Copy`.
- If you must stream directly to stdout: check every write return value. `zstd.NewWriter(os.Stdout)` — the encoder buffers; its Close flushes. But the Flush/Close errors must be propagated.
- Set `GOPIPE` handling: explicitly `signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)` and handle it, or rely on Go's default (which does translate to error returns on write). The key is: **never ignore the return value of io.Copy or enc.Close**.
- Add a `--stdout` specific error message: "export interrupted: archive may be incomplete" on any write error.

**Warning signs:**
Export exits 0 but archive is corrupt; rclone shows "unexpected EOF" on the receiving end; no error message from export despite pipe failure.

**Phase to address:**
Phase implementing IMP-03 (export to stdout). Error handling must be explicit in the design, not an afterthought.

---

### Pitfall 5: zstd encoder/decoder close semantics — finalization is not optional

**What goes wrong:**
`zstd.NewWriter` allocates an encoder that buffers the final frame. `enc.Close()` flushes the end-of-frame marker and performs a final write. If `enc.Close()` is not called (e.g., early return without defer, or the error from Close is ignored), the archive is a truncated zstd frame. The *reader* sees `io.EOF` from the tar reader before all entries are processed, or `zstd: invalid input` from the decoder.

The current `archive.Pack` (archive.go:154–268) correctly calls `enc.Close()` and checks the error. But a new stdout export path that bypasses `Pack` or creates its own encoder chain might skip Close or defer it incorrectly.

Similarly, `archive.Inspect` (archive.go:347–421) creates `zstd.NewReader` with `io.TeeReader` and defers `dec.Close()`. A stdin import that streams through a pipe might need a different Close pattern (the decoder must be fully consumed before Close, not the other way around).

**Why it happens:**
zstd's Close is not idempotent — calling it twice panics. Deferred Close after a normal Close causes a double-close panic. The encoder's Close can also fail (disk full on temp file export, broken pipe on stdout export), and the error is often swallowed by `defer`.

**How to avoid:**
- Pattern for encoder: create → defer Close (check error via named return or err channel) → write entries → flush → Close called by defer. Never call Close explicitly AND defer it.
- Pattern for decoder: consume all data (read until EOF) → Close → check error. The decoder's Close verifies the checksum. Consuming to EOF before Close is mandatory for integrity.
- For stdout export: use `zstd.NewWriter(os.Stdout)` with `defer enc.Close()` and a named return that captures the Close error: `defer func() { if cErr := enc.Close(); cErr != nil && err == nil { err = cErr } }()`.
- For stdin import: the spool handles this already (archive.Extract takes a seekable reader). No change needed if you spool first.

**Warning signs:**
`zstd: invalid input` on import; `double Close` panic in tests; export archive missing final frame; import reads partial archive without error.

**Phase to address:**
Both IMP-02 and IMP-03 phases. The encoder/decoder lifecycle is a shared concern.

---

### Pitfall 6: rclone-in-Docker UAT creates leaked containers and temp remotes

**What goes wrong:**
The UAT for rclone integration (IMP-04) needs to: (1) run rclone in a container, (2) set up a temporary local remote (e.g., `rclone config create templocal local /tmp/rclone-test`), (3) pipe data through it, (4) clean up. Failure modes:
- rclone container not removed on test failure → orphaned privileged container (the test harness `register_owned_fixture` catches known containers but not dynamically-named ones).
- rclone config stored inside the container's filesystem → lost on container removal, but if stored on a bind mount, conflicts with host rclone config.
- Cleanup of the temporary remote not executed if the test fails mid-pipe.
- rclone's `rcat` command writes a `.partial` file then renames — if the container is killed, the partial file remains on the remote.

**Why it happens:**
Docker-in-Docker testing adds a layer of indirection: the test harness controls the host docker, but rclone's docker container manages its own filesystem. Cleanup must happen at two levels: container removal AND remote data removal.

**How to avoid:**
- Use `docker run --rm` for the rclone container (auto-removes on exit).
- Store rclone config as a CLI flag (`--config /dev/null` + inline config) or as a bind-mounted temp file from the WORK dir.
- For the local remote: the path inside the rclone container should be a bind mount from the WORK dir (which the harness cleans up).
- `register_owned_fixture` must include the rclone container name.
- Test script must have a trap: `trap 'cleanup' EXIT` that runs `docker rm -f` on the rclone container AND removes the temp remote data.
- Use `rclone config create --all` with explicit flags rather than interactive config.

**Warning signs:**
Orphaned `rclone` containers after test run; `docker ps -a` shows rclone containers from previous test runs; temp remote data in `/tmp` after test completion; test hangs waiting for rclone container that never starts.

**Phase to address:**
Phase implementing IMP-04 (rclone UAT). This is a testing concern, not a feature concern — but it must be designed before implementation.

---

### Pitfall 7: stdin import with --name must not skip archive validation for speed

**What goes wrong:**
When importing from stdin, there's temptation to skip the `archive.Inspect` pass (validation) and go straight to extraction, because "the data is coming from a trusted pipe (rclone cat)." But rclone can serve corrupted data (network bit-rot, partial upload, cache inconsistency), and the pipe might be truncated. If validation is skipped, a corrupt archive extracts partial data, the environment is in an undefined state, and the atomic-swap commits it.

**Why it happens:**
stdin feels "ephemeral" — there's no file to go back to. Developers optimize for latency by combining validation and extraction into a single pass. But the existing two-pass model (Inspect → Extract) exists precisely to catch corruption before writing anything.

**How to avoid:**
- Enforce the two-pass model for stdin too. The spool temp file is the key: `io.Copy(spool, stdin)` completes the spool, then the spool is seekable for the normal Inspect→Extract pipeline.
- The spool file is deleted after Import completes (or on error). This is already the pattern in `SpoolImport`.
- For large environments, this means the full archive must be buffered to disk before any validation or extraction. Accept this cost — it's the price of safety. Document it.
- Future optimization: streaming validation + extraction in a single pass (complex, error-prone, deferred).

**Warning signs:**
Partial environment directory after failed import; env.json present but data dir empty; `activate` succeeds but container fails to start because images are corrupt.

**Phase to address:**
Phase implementing IMP-02 (import from stdin). Validation is non-negotiable.

---

### Pitfall 8: Docker context update when --name changes the environment identity

**What goes wrong:**
The Docker context is named `dcontext-<name>` and stores the endpoint (TLS cert paths, host address). When `--name newname` is used during import, the context must be created as `dcontext-newname`. But the archive's env.json still has the old name in `previousContext`, `port`, and other fields. If the context is created with the old name's endpoint info (which might reference cert paths that don't exist for the new env), activation fails.

**Why it happens:**
The context creation happens inside `normalImport`/`forceImport` using the env's port and cert paths. These come from the *archive's* env.json, not the new name. The cert paths are relative to the env directory (`envDir + "/certs"`), which is correct after the rename. But the context creation call uses the *new* envDir, so the paths are correct. The issue is subtler: `previousContext` in the archived env.json points to whatever the original machine's previous context was — it's meaningless on the new machine.

**How to avoid:**
- After patching env.json with the new name (Pitfall 3), also clear or reset `previousContext` to `"default"` (or the current context at import time).
- The context creation in `normalImport`/`forceImport` uses `ctxOps.Create(ctx, name, env.Port, filepath.Join(envDir, "certs"))` — this already uses the `name` parameter (the *new* name), so the context endpoint is correct.
- For `--force` import: the old env's context is removed first, then the new one created. This is correct.

**Warning signs:**
`activate` after `--name` import fails with `tls: certificate signed by unknown authority` (cert paths wrong); `docker context inspect dcontext-newname` shows endpoint pointing to old env's certs.

**Phase to address:**
Phase implementing IMP-01 (--name flag). Context creation is already parameterized by name — just verify it works correctly with the renamed env.

---

## Moderate Pitfalls

### Pitfall 9: Export --stdout requires the environment to be stopped — but stopping while piping is confusing

**What goes wrong:**
Export requires the container to be stopped (export.go:47–48: `if state.Running { return error }`). But `export --stdout` implies the user wants to pipe immediately. If the env is running, the export command must stop it first, then export to stdout. The user sees: (1) stop message, (2) silent period while archive is created, (3) stdout bytes flow. If they're piping to rclone, the rclone process starts immediately and waits — but the export hasn't started yet. rclone might timeout.

**Why it happens:**
The stop-then-export lifecycle is sequential but the pipe is set up before the export command runs. `docker dcontext export X | rclone rcat remote:file` sets up the pipe at shell level. If export takes 30s to stop + archive, rclone waits 30s with an open stdin. rclone's default timeout is generous but not infinite.

**How to avoid:**
- Print a clear message to stderr before stopping: "stopping environment 'X' for export..."
- If `--stdout` is used, consider an option to stream from the stopped state without re-starting (i.e., export is always stopped — this is already the case, just communicate it).
- Document: "export stops the environment first; pipe recipients should have appropriate timeouts."
- rclone's `--contimeout` flag handles this, but the UAT should test with a generous timeout.

**Warning signs:**
rclone exits with "connection timed out" before any data arrives; user sees "environment is active — deactivate it first" when piping.

**Phase to address:**
Phase implementing IMP-03 (export to stdout). UX messaging, not a code bug.

---

### Pitfall 10: rclone `rcat` writes a `.partial` file then renames — interrupted writes leave residue

**What goes wrong:**
`rclone rcat` writes to `<target>.partial` then renames to `<target>` on success. If the pipe is broken (export fails mid-stream), the `.partial` file remains on the remote. The user thinks the file exists but it's actually a partial archive. rclone does not clean up `.partial` on failure by default.

**Why it happens:**
This is rclone's design for atomic writes on remotes. It's correct behavior but the user may not expect a stale `.partial` file.

**How to avoid:**
- In the UAT: always clean up both `<target>` and `<target>.partial` in the test cleanup.
- Document: "if export is interrupted, rclone may leave a `.partial` file on the remote; clean it up manually."
- In the export command: if the pipe write fails, exit non-zero so the shell (with `set -o pipefail`) propagates the error.

**Warning signs:**
`.partial` files accumulating on the remote; rclone succeeds but the expected file doesn't exist (only `.partial` does).

**Phase to address:**
Phase implementing IMP-04 (rclone UAT). Test cleanup must handle `.partial` files.

---

### Pitfall 11: Export --stdout must not write progress/status messages to stdout

**What goes wrong:**
The current export writes `fmt.Fprintf(opts.Stderr, "environment '%s' exported to %s\n", name, final)` to stderr — correct. But any accidental `fmt.Println` or log message to stdout pollutes the archive data. When piping to rclone, a stray newline or debug message becomes part of the zstd stream → corrupt archive.

**Why it happens:**
Go's `fmt.Println` defaults to stdout. If any new code in the export path writes to stdout (debug logging, progress indicator), it breaks the pipe. The archive helper (`archive_helper.go`) separates stdout (archive data) and stderr (diagnostics) via `stdcopy.StdCopy` — but the new export-to-stdout path may not use the helper at all.

**How to avoid:**
- All diagnostic output in the export path must go to `opts.Stderr`, never `os.Stdout`.
- Grep the export code path for any `fmt.Print` or `log.Print` that targets stdout.
- In the UAT: pipe export to `xxd | head` and verify no non-archive bytes appear.

**Warning signs:**
Archive import fails with `zstd: invalid input` after export to stdout; `tar --list` shows unexpected entries; extra text before the archive data in the pipe.

**Phase to address:**
Phase implementing IMP-03 (export to stdout). Code review concern.

---

### Pitfall 12: Concurrent import from stdin with --name can race on lock acquisition

**What goes wrong:**
Two terminals run `rclone cat remote:file | docker dcontext import --name myenv` simultaneously. Both spool the same archive (or different archives with the same name). Both acquire the mutation lock for `myenv`. The second one blocks on the lock, but the first succeeds. The second then overwrites the first's result (or fails with "already exists" if `--force` is not set). If both use `--force`, the second import destroys the first.

**Why it happens:**
The mutation lock prevents concurrent mutations on the same environment, but the spool phase (which can take minutes for large archives) happens *before* lock acquisition. Two imports can both complete spooling and then race on the lock.

**How to avoid:**
- This is actually handled correctly by the existing design: spool → acquire lock → revalidate → import. The second import will block on the lock, then fail with "already exists" (if `--force` is not used) or succeed with `--force` (replacing the first).
- The real concern: the spool temp files consume disk space. Two concurrent imports of 10GB archives = 20GB temp usage. Document this.
- No code change needed — the lock semantics are correct. Just document the concurrency behavior.

**Warning signs:**
Disk full during concurrent imports; one import succeeds but the other "disappears" (was overwritten).

**Phase to address:**
Documentation during IMP-02/IMP-03 phases.

---

## Technical Debt Patterns

| Shortcut | Immediate Benefit | Long-term Cost | When Acceptable |
|----------|-------------------|----------------|-----------------|
| Skip Inspect pass for stdin imports (single-pass extract) | Lower latency, less disk usage | Corrupt archives commit partial data; no validation before extraction | Never — validation is the safety net |
| Write export directly to stdout without temp file (no validation) | Lower latency, less disk usage | Partial/truncated archives sent to remote; no integrity check before pipe | Never for v1.1 — temp file is the safe default |
| Use `os.Stdout` directly in `archive.Pack` for export | Simpler code path | No validation; stdout pollution risk; no retry on failure | Only if temp-file path also exists and is the default |
| Store rclone config in the container's filesystem | No bind mount complexity | Lost on container removal; can't inspect after test | Only for `--rm` containers with inline config |
| Allow `--name` + `--force` combination without validation | Fewer flags to manage | User accidentally replaces wrong env; no confirmation | Allow it but show the target env name prominently |

## Integration Gotchas

| Integration | Common Mistake | Correct Approach |
|-------------|----------------|------------------|
| stdin (pipe from rclone cat) | Treating stdin as seekable; calling `os.Stat` on `/dev/stdin` | New `SpoolImportReader` path; no `SourcePathChanged` check; spool completely before validation |
| stdout (pipe to rclone rcat) | Ignoring `enc.Close()` error; writing debug messages to stdout | Check Close error; all output to stderr; temp-file-first approach |
| `--name` flag | Not patching env.json after extraction; not renaming the extracted root dir | Patch env.json `name` field + rename extraction dir + update inspection RootName before lock |
| rclone `rcat` | Not cleaning up `.partial` files; not handling rclone exit codes | UAT cleanup handles `.partial`; export exits non-zero on pipe failure |
| rclone `cat` | Pipe timeout; rclone exits before export starts; partial data transfer | Document timeout behavior; rclone `--contimeout`; UAT tests with realistic timeouts |
| Docker context creation with renamed env | Using old env.json's `previousContext` without resetting | Reset `previousContext` to `"default"` after `--name` patch |
| zstd encoder on stdout | Double-close panic; Close error swallowed by defer | Named return capture Close error; never double-close; defer Close immediately after creation |

## Performance Traps

| Trap | Symptoms | Prevention | When It Breaks |
|------|----------|------------|----------------|
| Spooling entire stdin to disk before validation | Import latency = 2× archive size (write + read); disk usage = archive size | Accept for safety; document; consider streaming in future | Archives > available disk space |
| Export to stdout with temp file doubles disk usage | Export uses 2× archive size (temp + final) | For stdout: the temp IS the final; stream from temp to stdout, then delete temp | Archives > available disk space |
| rclone container startup overhead in UAT | Each test adds 5-10s for container pull + start | Share rclone container across tests; use `--rm` with persistent volume for config | Many tests × cold cache |
| No progress feedback on large stdin imports | User thinks import hung | Print bytes-read counter to stderr periodically | Archives > 1GB |

## Security Mistakes

| Mistake | Risk | Prevention |
|---------|------|------------|
| Accepting stdin import without validation | Corrupt/malicious archive extracts directly into env dir | Two-pass model: spool → Inspect → Extract; never skip validation |
| Export to stdout without verifying archive integrity | Truncated archive sent to remote; restored env is corrupt | Temp-file-first: validate archive before sending to pipe |
| rclone container with elevated privileges in UAT | rclone container with host network + privileged = host compromise | Use `--network host` only if necessary; otherwise use bridge + port mapping; `--rm` always |
| `--name` flag allowing path traversal characters | `--name "../../etc"` could create env outside the environments dir | `create.ValidateName` already rejects `..`, `/`, etc. — verify it's called for `--name` value |

## UX Pitfalls

| Pitfall | User Impact | Better Approach |
|---------|-------------|-----------------|
| Import from stdin with no progress indication | User can't tell if import is progressing or stuck | Print bytes-read to stderr every N MB |
| Export to stdout with no size indication | rclone user can't verify completeness | Print total bytes to stderr after export |
| `--name` flag silent about what was renamed | User doesn't realize env was renamed from original | Print "imported as 'newname' (original name: 'oldname')" to stderr |
| rclone UAT failures with unclear error messages | Developer can't tell if rclone failed or dcontext failed | Capture rclone stderr separately; include in test failure output |

## "Looks Done But Isn't" Checklist

- [ ] **stdin import:** Spools to temp file, validates archive, patches env.json with --name, creates context with new name, cleans up spool on success and failure
- [ ] **stdout export:** Validates archive in temp file, streams to stdout without stdout pollution, checks enc.Close() error, prints bytes to stderr, exits non-zero on pipe failure
- [ ] **--name flag:** Patches env.json name, renames extraction root dir, resets previousContext, validates new name with ValidateName, works with --force
- [ ] **rclone UAT:** Container auto-removed on exit, temp remote data cleaned up, no orphaned containers, handles .partial files, tests both success and failure paths
- [ ] **Error propagation:** All write errors to stdout detected; broken pipe produces clear error message; zstd Close error captured; archive corruption detected before commit

## Recovery Strategies

| Pitfall | Recovery Cost | Recovery Steps |
|---------|---------------|----------------|
| stdin import fails after partial extraction | MEDIUM | Stage dir is cleaned by defer; env dir not touched until atomic swap; re-import from source |
| stdout export produces truncated archive | LOW | Re-export; verify with `zstd -t`; rclone's `.partial` cleanup |
| --name import creates wrong context | LOW | `docker context rm dcontext-wrongname`; re-import with correct name |
| rclone container orphaned | LOW | `docker rm -f rclone-*`; clean temp remote data |
| Encoder double-close panic | LOW | Fix code; re-run; no data loss (panic before any pipe writes) |

## Pitfall-to-Phase Mapping

| Pitfall | Prevention Phase | Verification |
|---------|------------------|--------------|
| P1 stdin breaks SpoolImport | IMP-02: stdin import | UAT: `rclone cat file \| dcontext import` succeeds; no "regular file" error |
| P2 stdout loses atomic commit | IMP-03: stdout export | UAT: export to stdout → `zstd -t` passes; interrupted export → clear error |
| P3 --name triple mismatch | IMP-01: --name flag | UAT: import with --name → env.json name matches dir; context created correctly |
| P4 broken pipe from rclone | IMP-03: stdout export | UAT: kill rclone mid-export → export exits non-zero; no corrupt archive on remote |
| P5 zstd close semantics | IMP-02 + IMP-03 | Unit test: encoder Close error captured; decoder fully consumed before Close |
| P6 rclone UAT leaked containers | IMP-04: rclone UAT | `docker ps -a` clean after test run; no temp data in /tmp |
| P7 skipping validation for stdin | IMP-02: stdin import | Code review: Inspect pass always runs before Extract |
| P8 context with --name | IMP-01: --name flag | UAT: import --name → `docker context inspect` shows correct endpoint |
| P9 export stop-then-pipe delay | IMP-03: stdout export | UX test: stderr shows "stopping" message before data flows |
| P10 rclone .partial residue | IMP-04: rclone UAT | UAT cleanup: no `.partial` files after test completion |
| P11 stdout pollution | IMP-03: stdout export | UAT: export to stdout → `xxd \| head` shows only archive bytes |
| P12 concurrent stdin import race | IMP-02 + IMP-01 | Lock semantics correct; document disk usage for concurrent spools |

## Sources

- Go `io` package: `io.Copy` returns error from underlying reader/writer; SIGPIPE handling (golang.org/wiki/_SIGNAL)
- `github.com/klauspost/compress/zstd`: encoder Close semantics (pkg.go.dev/github.com/klauspost/compress/zstd#Writer.Close)
- rclone `rcat` behavior: rclone docs "rcat" command (rclone.org/commands/rclone_rcat/)
- rclone `cat` behavior: rclone docs "cat" command (rclone.org/commands/rclone_cat/)
- Docker CLI plugin stdout contract: docker/cli plugin API v2 — plugin output must not pollute stdout (github.com/docker/cli#1534)
- Existing codebase: export.go, import.go, archive.go, archive_helper.go — analysis of current export/import pipeline

---
*Pitfalls research for: dcontext v1.1 — stdin/stdout streaming + --name + rclone UAT*
*Researched: 2026-08-14*
