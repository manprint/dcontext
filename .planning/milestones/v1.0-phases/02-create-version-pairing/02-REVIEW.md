---
phase: 02-create-version-pairing
reviewed: 2026-08-13T14:30:00Z
depth: standard
files_reviewed: 31
files_reviewed_list:
  - cmd/dcontext/create.go
  - cmd/dcontext/root.go
  - internal/contextops/create.go
  - internal/contextops/reexec.go
  - internal/contextops/remove.go
  - internal/create/create.go
  - internal/create/create_test.go
  - internal/create/name.go
  - internal/create/name_test.go
  - internal/create/port.go
  - internal/create/port_test.go
  - internal/create/tag.go
  - internal/create/tag_test.go
  - internal/create/wait.go
  - internal/create/wait_test.go
  - internal/dockerops/container.go
  - internal/dockerops/dind.go
  - internal/dockerops/distribution.go
  - internal/dockerops/distribution_test.go
  - internal/dockerops/dockerops.go
  - internal/dockerops/info.go
  - internal/dockerops/pull.go
  - internal/registry/env.go
  - internal/registry/registry_test.go
  - scripts/uat/lib.sh
  - scripts/uat/t-09-create-basic.sh
  - scripts/uat/t-10-create-invalid-name.sh
  - scripts/uat/t-11-create-duplicate.sh
  - scripts/uat/t-12-create-concurrent.sh
  - scripts/uat/t-13-create-tls-negative.sh
  - scripts/uat/t-14-create-teardown.sh
findings:
  critical: 1
  warning: 5
  info: 4
  total: 10
status: issues_found
---

# Phase 2: Code Review Report

**Reviewed:** 2026-08-13T14:30:00Z
**Depth:** standard
**Files Reviewed:** 31
**Status:** issues_found

## Summary

Reviewed the full create pipeline: `cmd/dcontext/create.go` orchestration, `internal/create` (validate/port/tag/wait/Run), `internal/dockerops` (pinned host client, dind configs, pull, distribution mapper, container ops), `internal/contextops` (re-exec seam), `internal/registry` schema extension, and the UAT harness t-09..t-14 + lib.sh.

Verified good: SEC-03 holds (host client compile-time pinned to `unix:///var/run/docker.sock`, never `FromEnv`); all exec paths are slice-arg re-exec without shell interpolation (no command injection); name validation is regex-bounded and runs before any mutation; write-ahead + ownership-aware rollback is structurally sound and well unit-tested; the flock serializes the whole pipeline so concurrent creates get distinct ports; `errors.Is(err, syscall.EADDRINUSE)` is the correct socket-error idiom; the anchored `^/<name>$` regex filter fixes the docker prefix-match pitfall.

However, one critical defect: the resolved dind image is **pulled AFTER the bootstrap container is started** (deviation 1 in 02-02-SUMMARY reordered the pipeline into bootstrap→context→pull, whereas 02-02-PLAN.md L261 locked pull→bootstrap). The moby client `ContainerCreate` never auto-pulls (that is CLI-layer behavior), so on any host without the dind image cached, create fails at the bootstrap step and strands the user in an unrecoverable `creating` state. The e2e suite passed only because the dev host already had the image cached from research runs.

Secondary issues: rollback inherits the (possibly cancelled) pipeline context, `ValidateName` accepts `.`/`..` (neutralized only by pre-check ordering), a wide port-allocation TOCTOU window, an ambiguous context-create error path that can orphan the context, and a state-hint pointing at `docker dcontext remove`, which does not exist until Phase 3.

## Critical Issues

### CR-01: dind image pulled AFTER the bootstrap container needs it — fresh-host create always fails and strands state

**File:** `internal/create/create.go:239-263`
**Issue:** Pipeline order in the implementation: step 6 starts the bootstrap container with `imageRef` (line 239, `RunContainer(BootstrapContainerConfig(..., imageRef, ...))`), step 8 pulls `imageRef` (line 261). The moby API client's `ContainerCreate` does **not** auto-pull missing images (docker's auto-pull lives in the CLI layer, `docker/cli/command/container/create.go`), so on any host without `docker:<tag>-dind` already cached, `ContainerCreate` returns `No such image: docker:...` and the bootstrap step fails. The plan (02-02-PLAN.md L261) locked the order `WriteEnv(creating) → context → pull → bootstrap → real container`; deviation 1 (02-02-SUMMARY) reordered it into bootstrap→context→pull, silently inverting pull and first image use. Consequences on a fresh host:

1. `create` always fails at `start bootstrap container: No such image…`.
2. The failure happens after WriteEnv(creating) → env dir + env.json(creating) remain; a retry is blocked by the "already exists" pre-check (line 143-144), and `remove` does not exist until Phase 3 — the user is stranded with a dead `creating` env and no cleanup path.
3. t-09 passed only because the research runs had already cached the image on the dev host; `make test-all` on a clean host would fail at t-09.

**Fix:** Move the pull before the first `RunContainer` (step 6). This also restores the plan's locked order:

```go
// Step 6 (was 8): pull the RESOLVED dind image BEFORE any container uses it.
if err := opts.Host.PullImage(ctx, imageRef, opts.Stderr); err != nil {
    return rollback(fmt.Errorf("pull %s: %w", imageRef, err))
}

// Step 7: bootstrap certs FIRST (D-22) — image now guaranteed local.
bootID, err = opts.Host.RunContainer(ctx, dockerops.BootstrapContainerConfig(ctxName+dockerops.ContainerBootstrapSuffix, imageRef, certDir))
```

## Warnings

### WR-01: ValidateName accepts `.` and `..` — path-traversal landmine in the env dir join

**File:** `internal/create/name.go:34-47`, `internal/create/name_test.go:22`
**Issue:** `ValidateName("..")` and `ValidateName(".")` return nil (charset-legal, no `dcontext-` prefix) and the test suite **pins** `".."` as a valid case (name_test.go:22). With `envDir := filepath.Join(root, name)` (create.go:138), a `..` name resolves to `~/.dcontext` and a `.` name to the environments root. Today this is neutralized only by the pre-check (create.go:143) — `~/.dcontext` always exists because cmd MkdirAlls it first, so the stat fires "already exists" before any mutation. This is fragile: any future command that validates a name and joins it into a path without this exact pre-check (import, export, remove) would write/delete outside the environments tree. The validator should reject both literals outright.
**Fix:**
```go
if name == "." || name == ".." {
    return fmt.Errorf("invalid environment name %q: must not be %s (reserved path component)", name, name)
}
```
Remove `".."` from the valid table in name_test.go; add it to the invalid table.

### WR-02: Rollback inherits the pipeline context — Ctrl-C during create guarantees failed teardown and orphans

**File:** `internal/create/create.go:208-230`
**Issue:** `rollback` calls `opts.Host.RemoveContainer(ctx, ...)` / `opts.Ctx.Remove(ctx, ...)` with the same `ctx` that caused the failure. On user interrupt (SIGINT → cobra cancels `cmd.Context()`), `waitReady` returns `ctx.Err()` (wait.go:67-68) and `WaitForCertFiles` likewise (dind.go:140-141) — every rollback operation then fails immediately with `context canceled`, so the running env container, the context, and the creating env.json are all left behind. Same root cause in `dockerops.RunContainer`'s start-failure cleanup (container.go:94). Teardown is the one path that must never inherit a cancelled context.
**Fix:** Use a detached context for teardown:
```go
rollback := func(cause error) error {
    rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
    defer cancel()
    // ... RemoveContainer(rbCtx, ...) / Ctx.Remove(rbCtx, ...)
}
```
(`context.WithoutCancel` is Go 1.21+; alternatively `context.Background()` with a bounded timeout.)

### WR-03: Port-allocation TOCTOU window spans the whole pull — unrelated host processes can steal the port

**File:** `internal/create/create.go:175` vs `:267`; `internal/create/port.go:25-38`
**Issue:** `AllocatePort` releases the listener before the caller uses the port (port.go:29, documented D-20 acceptance). The acceptance rationale is that the global flock serializes dcontext creates — but the window here is not the bind-test; it spans **steps 4 → 9**, i.e. the entire (multi-minute on a cold cache) image pull plus the bootstrap + context-create phase. Any unrelated host process binding `127.0.0.1:<port>` in that window makes the env container's dockerd fail to bind, which surfaces only as a 60s wait-ready timeout, a failed create, and a stuck `creating` state. The intended mitigation (flock) only covers dcontext processes, and the code comment ("concurrent allocation can race it — accepted") understates the exposure.
**Fix:** Move `AllocatePort` to immediately before step 9 (`EnvContainerConfig`), after the pull and bootstrap teardown. The port is only consumed at dockerd start; allocating late shrinks the race window from minutes to milliseconds.

### WR-04: State hint references `docker dcontext remove`, which does not exist in this phase

**File:** `internal/create/create.go:124`
**Issue:** Every rollback error ends with `clean up with 'docker dcontext remove'`, but `remove` is not implemented until Phase 3 (cmd/dcontext/root.go registers only list + create). A user hitting any post-write-ahead failure in Phase 2 is told to run a command that does not exist; the only actual recovery is manual `rm -rf ~/.dcontext/environments/<name>`. Combined with CR-01 this makes the failure state effectively unrecoverable through the tool.
**Fix:** Until `remove` ships, phrase the hint as: `data preserved in ~/.dcontext/environments/<name> — delete that directory manually (or run 'docker dcontext remove' once available in v1.0)`.

### WR-05: Ambiguous context-create failure orphans the context

**File:** `internal/contextops/create.go:31-37`; `internal/create/create.go:254-257`
**Issue:** If the `docker context create` re-exec succeeds but the follow-up `ContextExists` check fails (transient CLI error, output decode error), `contextops.Create` returns an error — and `create.Run` sets `ctxCreated = true` only on nil return. The rollback then does **not** remove the context, leaving an orphaned `dcontext-<name>` context that permanently blocks a retry (pre-check line 155-161). The create-vs-verify failure is indistinguishable at the call site even though the context may exist.
**Fix:** In `create.Run`, on context-create error, probe existence before giving up:
```go
if err := opts.Ctx.Create(ctx, name, port, certDir); err != nil {
    if ok, exErr := opts.Ctx.Exists(ctx, ctxName); exErr == nil && ok {
        ctxCreated = true // created despite the error — must be torn down
    }
    return rollback(fmt.Errorf("context create: %w", err))
}
```

## Info

### IN-01: Dead code — `HostVersion` never called

**File:** `internal/create/tag.go:28-34`
**Issue:** `HostVersion(ctx, *client.Client)` is defined and covered by the compile-time assertion, but nothing calls it — production reads the version via `opts.Host.ServerVersion` (create.go:164). Dead export.
**Fix:** Remove it, or wire `Run`'s step 3 through it to justify its existence.

### IN-02: Rollback error wraps the cause with `%v`, not `%w`

**File:** `internal/create/create.go:229`
**Issue:** `fmt.Errorf("create failed: %v; …", cause, …)` — the wrapped cause cannot be unwrapped with `errors.Is/As`, so programmatic callers cannot distinguish failure classes (e.g., name-collision vs. registry outage).
**Fix:** `fmt.Errorf("create failed: %w; cleanup: %s — environment '%s' %s", cause, cleanup, name, stateHint)`.

### IN-03: WaitReady cert pre-check conflates any stat error with "missing"

**File:** `internal/create/wait.go:44-49`
**Issue:** `os.Stat` failure of any kind (including EACCES on a root-owned/0700 dir) is reported as "TLS client cert missing". A permission problem would mislead debugging.
**Fix:** Use `errors.Is(err, fs.ErrNotExist)` for the missing case and wrap other errors distinctly.

### IN-04: Comma-joined `--docker` descriptor breaks on home paths containing a comma

**File:** `internal/contextops/create.go:21-27`
**Issue:** `host=…,ca=…,cert=…,key=…` is comma-delimited; docker CLI parses it by splitting on commas. A `$HOME` containing a comma (e.g. `/home/user,2`) silently mis-parses the cert paths and the context create fails with an obscure error.
**Fix:** Not directly fixable with this descriptor format — acceptable for v1; at minimum document the limitation or check `strings.ContainsAny(certDir, ", ")` and error clearly.

---

_Reviewed: 2026-08-13T14:30:00Z_
_Reviewer: the agent (gsd-code-reviewer)_
_Depth: standard_
