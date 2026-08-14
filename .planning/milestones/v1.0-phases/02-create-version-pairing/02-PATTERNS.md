# Phase 2: Create & Version Pairing — Pattern Map

**Mapped:** 2026-08-13
**Files analyzed:** 18 (11 new, 4 modified, 3 test groups)
**Analogs found:** 15 / 18 (3 no-analog → use RESEARCH.md patterns)

## File Classification

| New/Modified File | Role | Data Flow | Closest Analog | Match Quality |
|---|---|---|---|---|
| `cmd/dcontext/create.go` | command (controller) | request-response | `cmd/dcontext/list.go` | exact |
| `internal/create/create.go` | service (orchestrator) | write-ahead / event-driven | `internal/list/list.go` | role-match |
| `internal/create/port.go` | utility | request-response (bind probe) | `internal/registry/scan.go` | partial |
| `internal/create/name.go` | utility | validation | — (no validator exists yet) | none |
| `internal/create/wait.go` | service | polling | — (no poll loop in codebase) | none → RESEARCH Pattern 2 |
| `internal/create/tag.go` | service | request-response | `internal/dockerops/container.go` | role-match |
| `internal/dockerops/pull.go` | service | streaming | `internal/dockerops/size.go` | role-match |
| `internal/dockerops/distribution.go` | service | request-response | `internal/dockerops/container.go` | exact |
| `internal/dockerops/dind.go` | service | CRUD | `internal/dockerops/container.go` | exact |
| `internal/dockerops/info.go` | service | request-response | `internal/dockerops/size.go` | role-match |
| `internal/contextops/create.go` | service | request-response | `internal/contextops/context.go` | exact |
| `internal/contextops/remove.go` | service | request-response | `internal/contextops/context.go` | exact |
| `internal/registry/env.go` (MOD) | model | — | self (add Port/Digest fields) | exact |
| `cmd/dcontext/root.go` (MOD) | command registration | — | self (line 18 AddCommand) | exact |
| `internal/dockerops/dockerops.go` (MOD) | service facade | — | self (Host method delegation, lines 31-38) | exact |
| `internal/create/*_test.go` | test | — | `internal/list/golden_test.go` + `internal/registry/registry_test.go` | role-match |
| `scripts/uat/t-09..t-14.sh` | test (e2e) | — | `scripts/uat/t-03-table-reconcile.sh` | exact |
| `internal/registry/registry_test.go` (MOD) | test | — | self (env.json roundtrip gains port/digest) | exact |

## Pattern Assignments

### `cmd/dcontext/create.go` (command, request-response)

**Analog:** `cmd/dcontext/list.go`

**Command shape** (list.go lines 50-54, 107-110) — same cobra skeleton, `Args: cobra.ExactArgs(1)`:
```go
cmd := &cobra.Command{
    Use:   "list",
    Short: "List dcontext environments",
    Args:  cobra.NoArgs,
    RunE: func(cmd *cobra.Command, args []string) error {
```
Structure: `newCreateCommand()` exported from cmd/dcontext (package main), registered in root.go.

**Home/root resolution** (list.go lines 59-63) — reuse verbatim:
```go
home, err := os.UserHomeDir()
if err != nil {
    return err
}
root := filepath.Join(home, ".dcontext", "environments")
```

**stderr discipline** (list.go lines 91-95) — progress/hints/warnings ONLY via `cmd.ErrOrStderr()`; stdout stays pure:
```go
for _, h := range hints {
    fmt.Fprintln(cmd.ErrOrStderr(), h)
}
out := cmd.OutOrStdout() // output ONLY via the render path
```

**Adapter seam** (list.go lines 22-34) — `cliContextOps` struct adapting package functions to consumer interfaces; create needs the same for its dependency set (host, contextops create/remove):
```go
type cliContextOps struct{}
func (cliContextOps) Exists(ctx context.Context, name string) (bool, error) {
    return contextops.ContextExists(ctx, name)
}
```

**Command layer owns the lock** — `cmd/dcontext/create.go` acquires the global flock via `registry.AcquireGlobalLock(root)` (lock.go lines 14-19) before invoking the pipeline; internal/create stays framework-free.

---

### `internal/create/create.go` (service, write-ahead orchestration)

**Analog:** `internal/list/list.go`

**Package doc + consumer-side interface seam** (list.go lines 1-34) — copy the shape: package doc explains role, narrow interfaces are the testability seam (golden tests fake them):
```go
type HostOps interface {
    ContainerState(ctx context.Context, name string) (dockerops.ContainerState, error)
    Size(ctx context.Context, name string) (string, error)
}
```
Create needs wider narrow interfaces: e.g. `Resolver` (ServerVersion + DistributionInspect), `Puller`, `ContainerOps` (Create/Start/Remove), `CtxOps` (Exists/Create/Remove), `Waiter` (injectable pinger), `PortAllocator` — one interface per dependency, faked in create_test.go.

**Error propagation contract** (list.go lines 60-63, 96-98) — package returns errors; ONLY the command layer prints. No AppError class exists — do not introduce one:
```go
st, err := host.ContainerState(ctx, name)
if err != nil {
    return nil, nil, err
}
```

**Sort/iteration pattern** (list.go lines 104-110) — for rollback: keep a registered-resources list in creation order; teardown walks it in reverse (only observed-created resources, D-29/Pitfall 6).

**Write-ahead order** (RESEARCH Pattern 4, D-28): env.json(creating) via `registry.WriteEnv` → context create → pull → bootstrap container → env container → wait-ready → env.json(running). Rollback on any error: `ContainerRemove{Force:true}` for observed container IDs + `contextops.Remove` (ignore not-exist) + env.json left `creating`/`partial` with hint. Env dir NEVER deleted (D-29).

---

### `internal/create/port.go` (utility, bind probe)

**Analog (partial):** `internal/registry/scan.go` (ascending iteration)

**Scan-loop shape** (scan.go lines 25-32) — iterate from 2375, probe, return on first free:
```go
dirEntries, err := os.ReadDir(root)
if err != nil { ... }
```
Substitute: `for port := 2375; port < 2375+1000; port++` → `net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))`; on nil error: `ln.Close()` immediately (D-20 bind-test), return port; on `EADDRINUSE` continue; other errors propagate. `127.0.0.1` literal (loopback-only, SEC-02).

---

### `internal/create/name.go` (utility, validation)

**No analog** — first validator in codebase. Use RESEARCH D-32/D-33:
```go
var nameRe = regexp.MustCompile(`^[a-z0-9._-]+$`)
// checks: len <= 63 (docker container name limit), no "dcontext-" prefix,
// error lists allowed chars + max length; called BEFORE any mutation (D-31)
```

---

### `internal/create/wait.go` (service, polling)

**No codebase analog** (no poll loop exists) — use RESEARCH Pattern 2 verbatim (lines 252-263 of RESEARCH.md):
```go
c, err := client.New(
    client.WithHost(fmt.Sprintf("tcp://127.0.0.1:%d", port)),
    client.WithTLSClientConfig(caFile, certFile, keyFile),
)
deadline := time.Now().Add(60 * time.Second)
var lastErr error
for time.Now().Before(deadline) {
    _, lastErr = c.Ping(ctx, types.PingOptions{})
    if lastErr == nil { break }
    time.Sleep(500 * time.Millisecond)
}
if lastErr != nil { return fmt.Errorf("env not ready after 60s: %w", lastErr) }
```
Make pinger injectable (`Pinger` interface) for wait_test.go. Cert-existence pre-check (glob retry on `<env>/certs/client/{ca,cert,key}.pem`) runs first (D-23/D-25).

---

### `internal/create/tag.go` (service, tag chain)

**Analog:** `internal/dockerops/container.go` (thin typed wrapper over moby client)

**Wrapper shape** (container.go lines 27-42) — package function taking `*client.Client`, zero-value-on-not-found semantics:
```go
func ContainerByName(ctx context.Context, c *client.Client, name string) (ContainerState, error) {
```
Tag.go: `ResolveTag(ctx, c *client.Client, version string)` → `DistributionInspect` walk `docker:<X.Y.Z>-dind` → `<X.Y>` → `<X>`; first hit wins; returns (tag, digest); none → clear error, NO implicit latest (D-35).

**Error mapping** (RESEARCH Pattern 3): `strings.Contains(err.Error(), "manifest unknown")` → tag-not-found (continue chain); everything else propagates (Pitfall 4). Mapper unit-testable.

---

### `internal/dockerops/pull.go` (service, streaming)

**Analog:** `internal/dockerops/size.go` (client API wrapper, never prints)

**Shape** (size.go lines 25-30) — package function over pinned client; caller supplies writer:
```go
func SizeViaExec(ctx context.Context, c *client.Client, containerName string) (string, error) {
```
Pull: `func PullImage(ctx, c *client.Client, ref string, w io.Writer) error` — caller passes `cmd.ErrOrStderr()` (stderr discipline, list.go line 92).

**Stream consumption** (RESEARCH Code Example, lines 345-353):
```go
resp, err := hostClient.ImagePull(ctx, "docker:29.7.2-dind", types.ImagePullOptions{})
if err != nil { return err }
defer resp.Close()
for m := range resp.JSONMessages(ctx) { // JSONMessage{Status, Progress, Error}
    if m.Error != nil { return fmt.Errorf("pull: %w", m.Error) }
    fmt.Fprintf(w, "  %s %s\n", m.Status, m.Progress) // stderr, not stdout
}
```
`defer resp.Close()` mirrors size.go line 38.

---

### `internal/dockerops/distribution.go` (service, request-response)

**Analog:** `internal/dockerops/container.go` (thin wrapper)

Same shape as container.go: package func `func DistributionInspect(ctx, c *client.Client, ref string) (registry.DistributionInspect, error)`; map `manifest unknown` → sentinel `ErrTagNotFound`; digest = `dist.Descriptor.Digest` (RESEARCH Pattern 3).

---

### `internal/dockerops/dind.go` (service, CRUD)

**Analog:** `internal/dockerops/container.go` (typed wrapper, exact)

Container create/start/remove via pinned client:
```go
// ContainerRemove (Force) — RESEARCH Pattern 4:
c.ContainerRemove(ctx, id, types.ContainerRemoveOptions{Force: true})
// ContainerCreate: options typed per RESEARCH Pattern 1:
//   privileged (HostConfig.Privileged=true), NetworkMode "host" (real env) or
//   default bridge (bootstrap), Binds [<env>/data:/var/lib/docker, <env>/certs:/certs],
//   Env ["DOCKER_TLS_CERTDIR=/certs"], Cmd = explicit dockerd args (real env) or
//   nil (bootstrap → official entrypoint generates certs)
```
Bootstrap container name `dcontext-<name>-bootstrap` (A6); keep `ContainerCreate` response ID for ownership-aware teardown (Pitfall 6) — teardown by ID, never by name.

---

### `internal/dockerops/info.go` (service, request-response)

**Analog:** `internal/dockerops/size.go` (role-match)

Thin wrapper: `func EnvInfo(ctx, c *client.Client) (system.Info, error)` → `c.Info(ctx)`; vfs warning at CALLER (stderr, D-26) — this package never prints (size.go lines 20-24 contract). Warn only `Driver == "vfs"`; never assert `overlay2` (Pitfall 5, 29.x reports `overlayfs`).

---

### `internal/contextops/create.go` / `remove.go` (service, request-response)

**Analog:** `internal/contextops/context.go` (re-exec seam, exact)

**re-exec** (reexec.go lines 28-33) — reuse `reexec` unexported (same package):
```go
func reexec(ctx context.Context, args ...string) ([]byte, error) {
    bin := os.Getenv(metadata.ReexecEnvvar)
    if bin == "" {
        bin = "docker"
    }
    return exec.CommandContext(ctx, bin, args...).Output()
}
```
Args as slice, never shell (injection mitigation, reexec.go lines 25-27).

**Create** (RESEARCH Code Example lines 395-400):
```go
reexec(ctx, "context", "create", "dcontext-"+name,
    "--docker", fmt.Sprintf("host=tcp://127.0.0.1:%d,ca=%s,cert=%s,key=%s",
        port, caPath, certPath, keyPath))
// cert paths: <env>/certs/client/{ca,cert,key}.pem (D-23)
```
Verify success via `ContextExists` after (context.go lines 28-46).

**Remove** — `reexec(ctx, "context", "rm", name)`; exit 1 containing "does not exist" → treat as success (verified live, RESEARCH Pattern 4). Doc-comment style: copy context.go's rationale comments (lines 24-27).

---

### `internal/registry/env.go` (MOD, model)

**Analog:** self — add two fields per D-34, same doc style (env.go lines 29-41):
```go
// Port is the loopback TCP port the env daemon listens on (D-20).
Port int `json:"port,omitempty"`
// Digest is the resolved dind image manifest digest (D-35).
Digest string `json:"digest,omitempty"`
```
SchemaVersion stays "1" — additive change, no migration (A3). Update comment at env.go lines 26-28 ("Port and image digest land in Phase 2" → remove that sentence).

---

### `cmd/dcontext/root.go` (MOD)

**Analog:** self — register create (root.go line 18):
```go
root.AddCommand(newListCommand())
root.AddCommand(newCreateCommand())
```

---

### `internal/dockerops/dockerops.go` (MOD)

**Analog:** self — Host facade gains methods, same delegation style (dockerops.go lines 31-38):
```go
func (h *Host) ContainerState(ctx context.Context, name string) (ContainerState, error) {
    return ContainerByName(ctx, h.c, name)
}
```
Add: `Pull`, `DistributionInspect`, `RunContainer`/`RemoveContainer`, `EnvInfo`, `ServerVersion` — each one-liner delegating to the new package functions on `h.c`.

---

### Tests (`internal/create/*_test.go`, `internal/registry/registry_test.go` MOD)

**Analog:** `internal/list/golden_test.go` + `internal/registry/registry_test.go`

**Fake injection** (golden_test.go lines 30-57) — fakeHost/fakeCtxOps structs implementing narrow interfaces with error-injection maps:
```go
type fakeHost struct {
    states  map[string]dockerops.ContainerState
    stateEr map[string]error
    ...
}
func (f *fakeHost) ContainerState(ctx context.Context, name string) (dockerops.ContainerState, error) {
    if err := f.stateEr[name]; err != nil { return dockerops.ContainerState{}, err }
    return f.states[name], nil
}
```
**Pipeline order + rollback tests** (research Test Strategy): fail at each step → assert only observed-created resources removed, env.json ends `creating`/`partial`, dir kept. **Table-driven validation tests** (registry_test.go style, lines 15-23): `t.TempDir()`, no mutation proof. **Roundtrip test** (registry_test.go lines 98-134) gains port/digest fields.

---

### `scripts/uat/t-09-create-basic.sh` … `t-14-create-teardown.sh` (e2e)

**Analog:** `scripts/uat/t-03-table-reconcile.sh` (exact)

**Skeleton** (t-03 lines 1-4, 26):
```bash
# t-03: table reconcile — running (size-ok) vs stopped (SIZE "-").
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-03-table-reconcile
need_daemon "${ID}"
...
pass "${ID}"
```
**Assertions** (lib.sh lines 16-24): `assert_contains`, `assert_not_contains`, `assert_json`, `fail`, `pass`, `need_jq`. **Isolated HOME/DOCKER_CONFIG** auto-set by lib.sh lines 9-11; env dirs under `${HOME}/.dcontext` (cleanup via lib.sh line 46 `trap cleanup EXIT`). **Pre-flight/post-cleanup** already filter `dcontext-*` containers/contexts + `/tmp/dctx-uat.*` (run.sh lines 20-48) — bootstrap containers `dcontext-<name>-bootstrap` match the filter (A6, GOOD). t-14: deterministic failure injection (dead image tag path) preferred over timing races (Test Strategy).

---

## Shared Patterns

### Consumer-side interface seam
**Source:** `internal/list/list.go` lines 22-34
**Apply to:** `internal/create/create.go` (and its tests)
```go
type HostOps interface {
    ContainerState(ctx context.Context, name string) (dockerops.ContainerState, error)
    Size(ctx context.Context, name string) (string, error)
}
```

### stderr discipline (stdout purity)
**Source:** `cmd/dcontext/list.go` lines 91-95 + `internal/dockerops/size.go` lines 20-24
**Apply to:** pull progress, vfs warning, wait-ready errors, rollback hints
```go
for _, h := range hints {
    fmt.Fprintln(cmd.ErrOrStderr(), h)
}
```

### Pinned host client (SEC-03)
**Source:** `internal/dockerops/client.go` lines 19-29
**Apply to:** pull.go, distribution.go, dind.go, info.go, tag.go
```go
const hostSocket = "unix:///var/run/docker.sock"
func HostClient() (*client.Client, error) {
    return client.New(client.WithHost(hostSocket))
}
```

### Atomic state write (D-05)
**Source:** `internal/registry/write.go` lines 14-48
**Apply to:** write-ahead env.json writes in create pipeline (`registry.WriteEnv(path, env)` — temp + fsync + rename + dir fsync)

### Global flock (D-05)
**Source:** `internal/registry/lock.go` lines 14-19
**Apply to:** `cmd/dcontext/create.go` (hold for whole pipeline)
```go
func AcquireGlobalLock(root string) (*flock.Flock, error) {
    l := flock.New(filepath.Join(root, ".lock"))
    if err := l.Lock(); err != nil { return nil, err }
    return l, nil
}
```

### Re-exec for context store (D-16)
**Source:** `internal/contextops/reexec.go` lines 28-33
**Apply to:** contextops/create.go, contextops/remove.go (args as slice, never shell)

### Error handling
**Source:** `internal/list/list.go` lines 60-63, 96-98
**Apply to:** all internal/ packages — errors propagate to command layer; command layer returns error (cobra prints to stderr, non-zero exit). No AppError class. Hints for recoverable conditions via stderr.

## No Analog Found

| File | Role | Data Flow | Reason |
|------|------|-----------|--------|
| `internal/create/name.go` | utility | validation | No validator exists in codebase; use RESEARCH D-32/D-33 regex + table-driven tests |
| `internal/create/wait.go` | service | polling | No poll loop exists; use RESEARCH Pattern 2 verbatim (verified live) |
| `internal/create/port.go` | utility | request-response | Partial: ascending-scan shape from registry/scan.go; probe is stdlib net.Listen |

## Metadata

**Analog search scope:** `cmd/dcontext/`, `internal/{registry,list,dockerops,contextops}/`, `scripts/uat/` (all existing source + tests)
**Files scanned:** 10 analogs read in full (list.go, root.go, main.go, list/list.go, golden_test.go, registry/{env,write,lock,scan}.go, registry_test.go, dockerops/{client,container,size,dockerops}.go, contextops/{context,reexec}.go, uat/{t-03,lib,run}.sh)
**Pattern extraction date:** 2026-08-13
**Key structural facts:** framework-free internal/ (only cmd/dcontext touches plugin SDK, root.go lines 7-9); no AppError class — plain error propagation; registry schema additive-only (A3); no new dependencies (RESEARCH Standard Stack); Makefile/go.mod untouched.
