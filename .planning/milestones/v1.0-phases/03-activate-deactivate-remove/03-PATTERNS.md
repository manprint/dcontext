# Phase 3: Activate, Deactivate & Remove — Pattern Map

**Mapped:** 2026-08-13
**Files analyzed:** 13 (10 new internal + 3 new command + shared)
**Analogs found:** 12 / 13 (1 no-analog → use RESEARCH.md patterns: contextops/guard.go)

## File Classification

| New/Modified File | Role | Data Flow | Closest Analog | Match Quality |
|---|---|---|---|---|
| `cmd/dcontext/activate.go` | command (controller) | request-response | `cmd/dcontext/create.go` | exact |
| `cmd/dcontext/deactivate.go` | command (controller) | request-response | `cmd/dcontext/create.go` | exact |
| `cmd/dcontext/remove.go` | command (controller) | request-response | `cmd/dcontext/create.go` | exact |
| `internal/lifecycle/lifecycle.go` | service (interfaces/config) | config | `internal/create/create.go` (RunOptions + HostOps/CtxOps/Verifier, L18-69) | exact |
| `internal/lifecycle/activate.go` | service (orchestrator) | request-response (state transition) | `internal/create/create.go` (Run write-ahead pipeline, L130-299) | exact |
| `internal/lifecycle/deactivate.go` | service (orchestrator) | request-response | `internal/create/create.go` (rollback teardown order, L206-230) | role-match |
| `internal/lifecycle/remove.go` | service (orchestrator) | batch (ordered teardown) | `internal/create/create.go` (rollback teardown, L206-230) | role-match |
| `internal/lifecycle/stop.go` | utility | request-response | `internal/dockerops/container.go` (ContainerByName, L34-49) | role-match |
| `internal/lifecycle/prevctx.go` | utility | request-response | `internal/contextops/context.go` (CurrentContext, L56-61) | exact |
| `internal/lifecycle/lifecycle_test.go` | test | — | `internal/create/create_test.go` (fakes w/ error maps, L29-108) | exact |
| `internal/contextops/use.go` | service | request-response (re-exec) | `internal/contextops/create.go` (re-exec + verify, L19-38) | exact |
| `internal/contextops/guard.go` | utility | request-response | — (no env-var guard exists in codebase) | none → RESEARCH |
| `internal/dockerops/stop.go` | service (thin wrapper) | request-response | `internal/dockerops/container.go` (ContainerByName wrapper, L34-49) | exact |

## Pattern Assignments

### `cmd/dcontext/activate.go` (command, request-response)

**Analog:** `cmd/dcontext/create.go`

The command layer is the ONLY framework-touching layer (cobra + plugin SDK — root.go L7-9, main.go). `internal/lifecycle` stays framework-free; the command owns the global flock (L8-9, D-36: guard first), home/root resolution, Host construction, and stderr discipline. `activate` is the no-op-success-on-running case (A9) — the lifecycle function decides that; the command just wires seams the same way create does.

**Imports pattern** (create.go L3-15) — same group, identical alias `dcontext/internal/...`:
```go
import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"dcontext/internal/contextops"
	"dcontext/internal/create"
	"dcontext/internal/dockerops"
	"dcontext/internal/registry"
)
```

**Cobra skeleton** (create.go L43-77) — identical `Use`+`Args:cobra.ExactArgs(1)`+`RunE` shape; `newActivateCommand()` registered in root.go via `root.AddCommand`:
```go
cmd := &cobra.Command{
	Use:   "create <name>",
	Short: "Create a dind environment",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
```

**Home/root + global lock + Host** (create.go L49-68) — copy verbatim. Guard (D-37) is called INSIDE `lifecycle.Activate` (first thing — RESEARCH Pitfall 1), so the command layer stays dumb:
```go
home, err := os.UserHomeDir()
if err != nil {
	return err
}
root := filepath.Join(home, ".dcontext", "environments")
if err := os.MkdirAll(root, 0o700); err != nil {
	return fmt.Errorf("create registry root: %w", err)
}

lock, err := registry.AcquireGlobalLock(root)
if err != nil {
	return fmt.Errorf("acquire global lock: %w", err)
}
defer lock.Unlock()

host, err := dockerops.NewHost()
if err != nil {
	return err
}
defer host.Close()
```

**RunOptions wiring** (create.go L70-74) — same seam: stderr from `cmd.ErrOrStderr()`, Host pinned, Ctx adapter struct, Waiter injected if activate needs wait-ready:
```go
return create.Run(cmd.Context(), root, args[0], create.RunOptions{
	Stderr: cmd.ErrOrStderr(),
	Host:   host,
	Ctx:    cliCreateCtxOps{},
})
```

---

### `cmd/dcontext/deactivate.go` (command, request-response)

**Analog:** `cmd/dcontext/create.go`

Identical command skeleton to activate.go. The only difference vs create.go: `--force` flag (bool) for `remove`-style override and the `cobra.ExactArgs(1)` for the name. Copy create.go L3-15 imports, L49-68 lock/home/root/host block, L70-74 RunOptions wiring — adapt types to `lifecycle.RunOptions` and `lifecycle.Deactivate`.

**Boolean flag shape** (list.go L47, L107-108) — reuse for `remove --force`:
```go
var force bool
cmd.Flags().BoolVar(&force, "force", false, "force removal even if active")
```

---

### `cmd/dcontext/remove.go` (command, request-response)

**Analog:** `cmd/dcontext/create.go` (command skeleton) + `internal/create/create.go` (rollback teardown, L206-230)

Same cobra skeleton + lock + home/root + Host wiring as create.go. Adds a `--force` bool flag (list.go L107-108). The command layer calls `lifecycle.Remove(ctx, root, name, force, opts)`; the force flag flows through to enable D-39 broken-env reconstruction.

**Lock scope** (create.go L58-62) — remove holds the global lock for the WHOLE teardown (stop → ctx rm → dir rm → env.json), matching create's pipeline lock. D-38/D-39 reconstruction (scan `dcontext-<name>` namespace) happens INSIDE the locked region so two concurrent removes don't race on partial state.

---

### `internal/lifecycle/lifecycle.go` (service/config — interfaces + RunOptions)

**Analog:** `internal/create/create.go` (RunOptions + HostOps/CtxOps/Verifier, L18-69)

This file defines the consumer-side interfaces that make the lifecycle package testable (golden tests fake them — see lifecycle_test.go). Copy the `RunOptions` + narrow-interface-per-dependency shape verbatim; production wires `dockerops.Host` + contextops funcs, tests inject fakes with error maps (create_test.go L29-41).

**RunOptions + interface shape** (create.go L18-69) — copy the seam structure. Lifecycle adds a `StateOps` interface for env.json read/write and a `Guard`/`Use` seam on CtxOps:
```go
type RunOptions struct {
	Stderr io.Writer
	Host   HostOps
	Ctx    CtxOps
	State  StateOps
}

type HostOps interface {
	ContainerState(ctx context.Context, name string) (dockerops.ContainerState, error)
	StartContainer(ctx context.Context, name string) error
	StopContainer(ctx context.Context, name string, timeoutSec int) error
}

type CtxOps interface {
	Current() (string, error)
	Use(ctx context.Context, name string) error
	Remove(ctx context.Context, name string) error
}

type StateOps interface {
	Read(path string) (registry.Env, error)
	Write(path string, env registry.Env) error
}

type waiterFunc func(...) RunOptions      // withDefaults pattern, create.go L106-120
```

**withDefaults** (create.go L106-120) — copy verbatim; defaults Stderr to `io.Discard` so package is silent unless plugged in:
```go
func (o RunOptions) withDefaults() RunOptions {
	if o.Stderr == nil {
		o.Stderr = io.Discard
	}
	return o
}
```

**HostOps.StartContainer** — NOTE: dockerops has no existing StartContainer. The closest analog for "start an existing container" is `RunContainer` (dind.go L86-99, which does ContainerCreate+ContainerStart). Phase 3 activate starts the *existing* env container via `c.ContainerStart(ctx, id, ...)` — add `StartContainer` to the `Host` facade (dockerops/dockerops.go delegation style, L32-34) and the `HostOps` interface.

---

### `internal/lifecycle/activate.go` (service, request-response — state transition)

**Analog:** `internal/create/create.go` (Run orchestration, L130-299)

Activate mirrors create's write-ahead orchestration but REVERSES the direction (start existing → context use → record running). Copy create.go's structure: validation/no-mutation pre-check first (D-31/A2), then the mutation sequence, then atomic WriteEnv status transition (L291-299), stderr progress line (L298), rollback on failure.

**Guard-first** (RESEARCH Pattern 1 / Pitfall 1) — `contextops.Guard()` is the FIRST call, before reading env.json, before any mutation:
```go
func Activate(ctx context.Context, root, name string, opts RunOptions) error {
	opts = opts.withDefaults()
	if err := contextops.Guard(); err != nil {           // D-37 — FIRST, no state touched
		return err
	}
	...
}
```

**Pre-check + A9 no-op** (create.go L142-161 pre-checks shape): read env.json via StateOps.Read, derive `ctxName := "dcontext-"+name`, check ContainerState. If `st.Running` AND `currentContext == ctxName` → no-op success (A9); print to stderr and return nil:
```go
if st.Running {
	if cur, _ := opts.Ctx.Current(); cur == ctxName {
		fmt.Fprintf(opts.Stderr, "environment '%s' already active\n", name)
		return nil
	}
}
```

**PreviousContext capture BEFORE context use** (create.go L199 WriteEnv pattern; RESEARCH Pitfall 5 — order matters):
```go
prev, err := opts.Ctx.Current()
if err != nil {
	return err
}
if prev == "" {
	prev = "default"   // A12
}
```

**Start (if stopped) + wait-ready** (create.go L265-275 — bootstrap is already started; env container start + Waiter.WaitReady reuse):
```go
if !st.Running && st.Exists {
	if err := opts.Host.StartContainer(ctx, ctxName); err != nil {
		return fmt.Errorf("start container: %w", err)          // error propagation: L90-93
	}
	if err := opts.Waiter.WaitReady(ctx, env.Port, filepath.Join(root, name, "certs")); err != nil {
		return err
	}
} else if !st.Exists {
	return fmt.Errorf("container '%s' not found — environment may be corrupt (run 'docker dcontext remove %s --force')", ctxName, name)
}
```

**Context use + verify** (contextops.Use — see use.go) + **atomic status transition** (create.go L291-299):
```go
if err := opts.Ctx.Use(ctx, ctxName); err != nil {
	return err
}
env.PreviousContext = prev
env.Status = "running"
if err := registry.WriteEnv(filepath.Join(root, name, "env.json"), env); err != nil {   // write.go L14-16
	return fmt.Errorf("write env.json: %w", err)
}
fmt.Fprintf(opts.Stderr, "environment '%s' activated (context: %s)\n", name, ctxName)   // stderr, like create.go L298
return nil
```

**Error propagation** (list.go L60-63, L96-98; create.go L90-93) — package returns errors; command layer prints. No AppError class:
```go
st, err := host.ContainerState(ctx, name)
if err != nil {
	return nil, nil, err
}
```

---

### `internal/lifecycle/deactivate.go` (service, request-response)

**Analog:** `internal/create/create.go` (rollback teardown order, L206-230)

Deactivate is "rollback in reverse for one env": restore previousContext (config.json → contextops.Use) → stop container (D-40 no-op on exited) → WriteEnv status `stopped`. The teardown ordering and error-collection style mirror create's `rollback` closure (L208-230).

**Manual-switch warning** (RESEARCH Pitfall 6 / D-36) — check currentContext BEFORE restoring; if it differs from the activation target, warn to stderr but proceed:
```go
if cur, _ := opts.Ctx.Current(); cur != ctxName {
	fmt.Fprintf(opts.Stderr, "warning: current context was manually changed from '%s' (now '%s') — restoring activation-time previous context\n", ctxName, cur)
}
```

**Restore + no-op stop** (create.go L206-230 rollback + contextops/remove.go L18-26 idempotent style):
```go
prev := env.PreviousContext
if prev == "" || prev == "default" {
	prev = "default"   // A12/A10
}
if err := opts.Ctx.Use(ctx, prev); err != nil {    // A10: previous may not exist
	fmt.Fprintf(opts.Stderr, "warning: previous context '%s' not found — falling back to default\n", prev)
	if err := opts.Ctx.Use(ctx, "default"); err != nil {
		return fmt.Errorf("restore default context: %w", err)
	}
}
if err := stopEnv(ctx, opts.Host, ctxName); err != nil {   // lifecycle/stop.go
	return fmt.Errorf("stop container: %w", err)
}
env.Status = "stopped"
return registry.WriteEnv(filepath.Join(root, name, "env.json"), env)
```

---

### `internal/lifecycle/remove.go` (service, batch — ordered teardown)

**Analog:** `internal/create/create.go` (rollback teardown, L206-230)

Remove is the full reverse-creation teardown: stop (D-40) → context rm (switch away first / `--force`, D-39) → dir rm via helper (STATE-04) → env.json `removed`. The ownership-aware reverse-order teardown and error collection mirror create's `rollback` (L206-230).

**A11 block on running** (create.go L142-161 pre-check shape — check before any mutation):
```go
st, _ := opts.Host.ContainerState(ctx, ctxName)
if st.Running && !force {
	return fmt.Errorf("environment '%s' is active — deactivate it first, or use --force", name)
}
```

**Teardown order** (create.go L206-230 ownership records + contextops/remove.go L18-26 idempotent teardown). Stop is D-40 no-op on exited (Pitfall 3 — check Exists first):
```go
if st.Exists {
	if err := opts.Host.StopContainer(ctx, ctxName, 10); err != nil {
		if !force {
			return fmt.Errorf("stop container: %w", err)
		}
	}
}
// 2. Switch context AWAY (Pitfall 2 — rm on current context fails without --force)
if cur, _ := opts.Ctx.Current(); cur == ctxName {
	opts.Ctx.Use(ctx, "default")    // best-effort; fall back to --force below
}
// 3. Remove context — idempotent, ignores "does not exist" (contextops.Remove L18-26)
opts.Ctx.Remove(ctx, ctxName)
// 4. Remove root-owned data dir via helper container (Pitfall 4)
removeDataDirViaHelper(envDir)     // alpine rm -rf pattern, scripts/uat root_clean
// 5. env.json status = "removed" — even if no env.json existed (D-39)
registry.WriteEnv(envPath, env)    // write.go L14-16
```

**D-38 / D-39 broken-env reconstruction** — `remove` without `--force` reads env.json for status; if missing/unparseable, fall back to scanning the `dcontext-<name>` namespace (container by name → context by name → dir) and clean whatever exists. Building blocks: `ContainerByName` (container.go L34-49), `ContextExists`/`ContextOps.Remove` (context.go, remove.go), `registry.Scan` partial→Entry.Err (scan.go L44-57).

---

### `internal/lifecycle/stop.go` (utility — existence check + no-op on exited)

**Analog:** `internal/dockerops/container.go` (ContainerByName returns zero-value state on missing, L40-42)

Implements the D-40/Pitfall-3 two-step: existence check FIRST (no container → no-op, NOT an error), then ContainerStop (no-op on already-exited, verified live via SDK). The existence check uses the same zero-value-return-on-missing shape as ContainerByName.

**Existence-check shape** (container.go L34-42 — zero value on missing, no error):
```go
st, err := host.ContainerState(ctx, name)
if err != nil {
	return err
}
if !st.Exists {
	return nil   // D-38: no container → no-op (NOT an error)
}
```

**ContainerStop call** (dockerops/stop.go — `c.ContainerStop(ctx, name, client.ContainerStopOptions{Timeout: &t})`, RESEARCH L273-276; accepts container NAME not just ID, `trimID` only trims whitespace). 10s default timeout (D-40):
```go
_, err = c.ContainerStop(ctx, name, client.ContainerStopOptions{Timeout: &timeoutSec})
return err   // SDK returns nil on already-exited (no-op, verified)
```

---

### `internal/lifecycle/prevctx.go` (utility — previousContext capture/restore)

**Analog:** `internal/contextops/context.go` (CurrentContext via `config.Load(config.Dir()).CurrentContext`, L56-61) + `internal/registry/env.go` (PreviousContext field, L42)

Thin helpers around the existing CurrentContext read (context.go L56-61) and the Env.PreviousContext field (env.go L42). No new mechanism.

**CurrentContext read-back** (context.go L56-61) — `config.Load` is DOCKER_CONFIG-aware, returns context NAME or `""` for default:
```go
func CurrentContext() (string, error) {
	cf, err := config.Load(config.Dir())
	if err != nil {
		return "", err
	}
	return cf.CurrentContext, nil
}
```

**PreviousContext field** (env.go L42-43) — already exists in Env, write-ahead by create.go L199:
```go
// PreviousContext is the docker context active before the first activate.
PreviousContext string `json:"previousContext,omitempty"`
```

---

### `internal/lifecycle/lifecycle_test.go` (test)

**Analog:** `internal/create/create_test.go` (fakes w/ error maps, L29-108; testOpts wiring, L122-145)

**Fake injection** (create_test.go L29-86) — `fakeHost`/`fakeCtx` structs implementing narrow interfaces with error-injection maps; record observed calls in slices so tests can assert teardown ordering:
```go
type fakeHost struct {
	sv        client.ServerVersionResult
	svErr     error
	dist      client.DistributionInspectResult
	distErr   error
	...  // copy the error-map-per-method shape
	runErr    map[string]error
	exists    map[string]bool
}
func (f *fakeHost) ContainerState(context.Context, string) (dockerops.ContainerState, error) { ... }
func (f *fakeHost) StartContainer(context.Context, string) error { ... }
func (f *fakeHost) StopContainer(context.Context, string, int) error { ... }
```

**testOpts builder** (create_test.go L122-145) — wires all fakes + defaults for the success path; tests inject errors per step:
```go
func testOpts(t *testing.T) (RunOptions, *fakeHost, *fakeCtx, *strings.Builder) {
	t.Helper()
	tWriter = t
	h := &fakeHost{...}
	c := &fakeCtx{...}
	var stderr strings.Builder
	opts := RunOptions{
		Stderr: &stderr,
		Host:   h,
		Ctx:    c,
		...
	}
	return opts, h, c, &stderr
}
```

**Pipeline-order + state-transition tests** (create_test.go pipeline tests) — for each lifecycle command: fail at each step → assert only observed/owned resources torn down, env.json ends in the correct status (`creating`/`stopped`/`removed`), dir NOT deleted. Table-driven for the `remove --force` broken-env reconstruction path (scan by `dcontext-<name>`).

---

### `internal/contextops/use.go` (service — re-exec + verify)

**Analog:** `internal/contextops/create.go` (re-exec `context create` + `ContextExists` verify, L19-38)

`Use` reuses create.go's exact re-exec + post-op verification shape, but writes the result to config.json (context use) and verifies by reading `CurrentContext` (context.go L56-61) instead of `ContextExists`.

**re-exec + verify** (create.go L19-38 + context.go CurrentContext L56-61):
```go
func Use(ctx context.Context, name string) error {
	if _, err := reexec(ctx, "context", "use", name); err != nil {
		return fmt.Errorf("context use %s: %w", name, err)
	}
	// Verify: read back currentContext from config.json (context.go L56-61).
	cur, err := CurrentContext()
	if err != nil {
		return fmt.Errorf("context use %s: verify: %w", name, err)
	}
	if cur != name {
		return fmt.Errorf("context use %s: verification failed (currentContext=%q)", name, cur)
	}
	return nil
}
```

---

### `internal/contextops/guard.go` (utility — env-var guard)

**Analog:** NONE (no env-var guard exists in codebase).

**Use** RESEARCH Pattern 1 / Code Example L451-480 verbatim. `os.Getenv` on all four D-37 variables (precise per-variable error messages — RESEARCH "Don't Hand-Roll" L388 rejects `os.Environ` scan). Returns a single joined error listing the offending vars + a copy-paste `unset` line with all four names.

**RESEARCH Guard example** (no codebase analog to point at):
```go
func Guard() error {
	var set []string
	for _, kv := range [4][2]string{
		{"DOCKER_HOST", os.Getenv("DOCKER_HOST")},
		{"DOCKER_CONTEXT", os.Getenv("DOCKER_CONTEXT")},
		{"DOCKER_TLS_VERIFY", os.Getenv("DOCKER_TLS_VERIFY")},
		{"DOCKER_CERT_PATH", os.Getenv("DOCKER_CERT_PATH")},
	} {
		if kv[1] != "" {
			set = append(set, fmt.Sprintf("%s=%q", kv[0], kv[1]))
		}
	}
	if len(set) > 0 {
		return fmt.Errorf("environment variables override docker context — "+
			"activate/deactivate/remove would have no effect.\n"+
			"Offending: %s\n"+
			"Fix: unset %s",
			strings.Join(set, ", "),
			"DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH")
	}
	return nil
}
```

---

### `internal/dockerops/stop.go` (service — thin SDK wrapper)

**Analog:** `internal/dockerops/container.go` (thin package func over `*client.Client`, L34-49) + `internal/dockerops/dind.go` (RemoveContainer SDK call, L107-110)

Follows the exact thin-wrapper shape: package function taking `*client.Client`, never prints, returns `(T, error)` or `error`. Add as a `Host` facade method (dockerops.go L31-34 delegation style).

**Thin-wrapper shape** (container.go L34-39; dind.go RemoveContainer L107-110):
```go
package dockerops

import (
	"context"
	"github.com/moby/moby/client"
)

// StopContainer stops a container by name with the given timeout (D-40).
// No-op on already-exited containers (verified: SDK returns nil); callers
// must check existence before stopping if a missing container = success (D-38).
func StopContainer(ctx context.Context, c *client.Client, name string, timeoutSec int) error {
	_, err := c.ContainerStop(ctx, name, client.ContainerStopOptions{Timeout: &timeoutSec})
	return err
}
```

**Host facade delegation** (dockerops.go L31-34):
```go
func (h *Host) StopContainer(ctx context.Context, name string, timeoutSec int) error {
	return StopContainer(ctx, h.c, name, timeoutSec)
}
```

## Shared Patterns

### Env-var guard (D-37, SEC-01)
**Source:** `internal/contextops/guard.go` (new — RESEARCH Pattern 1 L204-231)
**Apply to:** cmd/dcontext/activate.go, deactivate.go, remove.go (command layer) → called FIRST in lifecycle.Activate/Deactivate/Remove before reading env.json or any mutation. Blocking, no state mutation on failure.

### Pinned host client (SEC-03)
**Source:** `internal/dockerops/client.go` L19-29
**Apply to:** `internal/dockerops/stop.go` (direct `*client.Client`), `internal/lifecycle/*` (via `dockerops.Host` facade). Guarantees host-daemon ops never follow the current docker context (the recursion trap).
```go
const hostSocket = "unix:///var/run/docker.sock"
func HostClient() (*client.Client, error) {
	return client.New(client.WithHost(hostSocket))
}
```

### Atomic state write (D-05)
**Source:** `internal/registry/write.go` L14-48
**Apply to:** lifecycle activate/deactivate/remove (status transitions `creating→running→stopped→removed`). Temp + fsync + rename + dir fsync; mode 0600.
```go
func WriteEnv(path string, env Env) error {
	return atomicWriteJSON(path, env)
}
```

### Global flock (D-05)
**Source:** `internal/registry/lock.go` L14-20
**Apply to:** cmd/dcontext/{activate,deactivate,remove}.go — lock held for the whole pipeline/teardown to serialize concurrent env mutations (D-20 distinct ports / D-39 reconstruction).

### stderr discipline (stdout purity)
**Source:** `cmd/dcontext/list.go` L91-95 + `internal/dockerops/size.go` L20-24 (package never prints — caller passes writer)
**Apply to:** command + lifecycle + dockerops layers. Progress/warnings/hints/success lines ONLY via `opts.Stderr` / `cmd.ErrOrStderr()`; stdout stays machine-parseable.
```go
for _, h := range hints {
	fmt.Fprintln(cmd.ErrOrStderr(), h)
}
```

### Re-exec for context store (D-16)
**Source:** `internal/contextops/reexec.go` L27-32
**Apply to:** `contextops.Use` (new), `contextops.Guard` (new), reuses `contextops.Create`/`Remove`. Args as slice, never shell (injection mitigation, reexec.go L25-26); honors `metadata.ReexecEnvvar` first (reexec.go L22-24).
```go
func reexec(ctx context.Context, args ...string) ([]byte, error) {
	bin := os.Getenv(metadata.ReexecEnvvar)
	if bin == "" {
		bin = "docker"
	}
	return exec.CommandContext(ctx, bin, args...).Output()
}
```

### Read-back verification after context use
**Source:** `internal/contextops/context.go` L56-61 (`CurrentContext` via `config.Load`) + `internal/contextops/create.go` L31-34 (verify via `ContextExists` after re-exec)
**Apply to:** `contextops.Use` — after `docker context use <name>`, read `config.Load(config.Dir()).CurrentContext` and confirm it equals `name`. `config.Load` is DOCKER_CONFIG-aware; `""` means default is current.

### Consumer-side interface seam (testability)
**Source:** `internal/create/create.go` L18-69 (RunOptions + HostOps/CtxOps/Verifier)
**Apply to:** `internal/lifecycle/lifecycle.go` — narrow interface per dependency, faked in tests. Production wires `dockerops.Host` + contextops funcs; tests inject fakes with error maps.

### Error propagation (no AppError)
**Source:** `internal/list/list.go` L60-63, L96-98 + `internal/create/create.go` L90-93
**Apply to:** all `internal/` packages. Package returns plain errors; ONLY the command layer returns them to cobra (cobra prints to stderr, non-zero exit). Hints for recoverable conditions via stderr. No AppError class introduced.
```go
st, err := host.ContainerState(ctx, name)
if err != nil {
	return nil, nil, err
}
```

### Idempotent teardown
**Source:** `internal/contextops/remove.go` L18-26 (`"does not exist"` → nil)
**Apply to:** lifecycle remove/deactivate context-rm step; lifecycle stop.go existence check. Teardown never mistakes a "already gone" state for an error.

## No Analog Found

| File | Role | Data Flow | Reason |
|------|------|-----------|--------|
| `internal/contextops/guard.go` | utility | request-response | No env-var guard pattern exists in the codebase (first env-var inspection); use RESEARCH Pattern 1 / Code Example L451-480 verbatim (`os.Getenv` on all 4 D-37 vars) |

## Metadata

**Analog search scope:** `cmd/dcontext/` (create.go, list.go, root.go, main.go), `internal/{create,contextops,dockerops,registry,list}/` (read in full)
**Files scanned (analogs):** 14 analogs read in full — cmd/dcontext/{create,list,root,main}.go; internal/create/{create,wait}.go + create_test.go; internal/contextops/{context,create,remove,reexec}.go; internal/dockerops/{container,dind,dockerops,client}.go; internal/registry/{env,write,lock,scan}.go + registry_test.go; internal/list/list.go; 02-PATTERNS.md
**Pattern extraction date:** 2026-08-13
**Key structural facts:** framework-free internal/ (only cmd/dcontext touches plugin SDK — root.go L7-9); no AppError class — plain error propagation (list.go L60-63); registry schema additive-only (A3) with PreviousContext already present (env.go L42); no new external dependencies (RESEARCH Standard Stack L84-88); Pinned host client never follows current context (client.go L19-11); env.json writes atomic (write.go L20-47).
