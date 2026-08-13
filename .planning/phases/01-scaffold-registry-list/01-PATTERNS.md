# Phase 1: Scaffold, Registry & List — Pattern Map

**Mapped:** 2026-08-13
**Files analyzed:** 20 (all NEW — greenfield project)
**Analogs found:** 0 codebase analogs / 20 — **repo contains zero production code** (no `*.go`, no Makefile; only `.git`, `.opencode`, `.planning/`). Analog source is instead the **verified reference implementations in `01-RESEARCH.md`** — each pattern was read from module source (docker/cli v29.7.2+incompatible, moby/client v0.5.1, moby/api v1.55.0) and several live-probed against Docker 29.7.2 this session. RESEARCH.md line numbers cited below are the pattern sources.

## File Classification

| New/Modified File | Role | Data Flow | Analog (in 01-RESEARCH.md) | Match Quality |
|-------------------|------|-----------|---------------------------|---------------|
| `go.mod` | config | — | RESEARCH `## Standard Stack` (L77-121) | spec-exact |
| `Makefile` | config | build | RESEARCH Installation block (L107-118) + D-15 | spec-exact |
| `cmd/dcontext/main.go` | entrypoint | request-response | **Pattern 1** plugin.Run (L194-224) | code-exact |
| `cmd/dcontext/root.go` | route | request-response | Pattern 1 cobra sketch (L210-215) | reference-partial |
| `cmd/dcontext/list.go` | controller | request-response | Pattern 4 + Render example (L286-294, L505-522) | reference-partial |
| `internal/registry/env.go` | model | CRUD | D-02 field list (L14) | spec-only |
| `internal/registry/scan.go` | service | CRUD (read) | Pattern 4 status mapping (L289-294) + Pitfall 5 | reference-partial |
| `internal/registry/write.go` | utility | file-I/O | **Pattern 3** atomic write (L249-284) | code-exact |
| `internal/registry/lock.go` | utility | file-I/O | gofrs/flock stack row (L92) | spec-only |
| `internal/registry/registry_test.go` | test | CRUD | D-19 (L37) + Pitfall 4 | spec-only |
| `internal/dockerops/client.go` | provider | request-response | **Pattern 2** pinned client (L226-247) | code-exact |
| `internal/dockerops/dockerops.go` | interface | request-response | Structure rationale (L192) | reference-partial |
| `internal/dockerops/container.go` | service | CRUD (read) | **Code Example 1** ContainerByName (L384-418) | code-exact |
| `internal/dockerops/size.go` | service | exec-io (stream) | **Code Example 2** SizeViaExec (L420-452) | code-exact |
| `internal/contextops/reexec.go` | utility | request-response | **Code Example 3** reexec fn (L496-503) | code-exact |
| `internal/contextops/context.go` | service | CRUD (read) | **Code Example 3** (L454-494) | code-exact |
| `internal/list/list.go` | service | transform | Pattern 4 reconcile (L286-294) | reference-partial |
| `internal/list/types.go` | model | transform | D-09 field lock (L23) + Row sketch (L187) | spec-only |
| `internal/list/render.go` | component | transform | **Code Example 4** renderTable (L505-522) | code-exact |
| `internal/list/golden_test.go` | test | transform | D-19 (L37) + golden list (L54) | spec-only |

## Pattern Assignments

### `cmd/dcontext/main.go` (entrypoint, request-response) — VER-02/D-18

**Analog:** RESEARCH Pattern 1 (01-RESEARCH.md L194-224) — compiled and run live this session; output JSON verified byte-exact.

**Core pattern** (copy from 01-RESEARCH.md L198-223):
```go
// cmd/dcontext/main.go
package main

import (
	"github.com/docker/cli/cli-plugins/metadata"
	"github.com/docker/cli/cli-plugins/plugin"
	"github.com/docker/cli/cli/command"
	"github.com/spf13/cobra"
)

func main() {
	plugin.Run(func(dockerCLI command.Cli) *cobra.Command {
		return &cobra.Command{
			Use:   "dcontext",
			Short: "Manage dcontext environments",
			RunE:  func(cmd *cobra.Command, args []string) error { return cmd.Help() },
		}
	}, metadata.Metadata{
		SchemaVersion:    "0.1.0", // mandatory, must be exactly this
		Vendor:           "dcontext", // mandatory
		Version:          "0.1.0",
		ShortDescription: "Manage dcontext dind environments",
	})
}
```
**Constraints:** SchemaVersion string literal `"0.1.0"` (no "metadata v2" exists — RESEARCH L78); framework auto-registers hidden metadata subcommand (do NOT hand-roll — Anti-Pattern L298). `dockerCLI` param is the single source of `ConfigFile()` (A9, verified loaded before RunE).

### `internal/dockerops/client.go` (provider, request-response) — SEC-03

**Analog:** RESEARCH Pattern 2 (L226-247) — live-probed: ServerVersion returned 29.7.2, API 1.55 through pinned socket.

**Core pattern** (copy from L231-246):
```go
// internal/dockerops/client.go
package dockerops

import (
	"github.com/moby/moby/client"
)

const hostSocket = "unix:///var/run/docker.sock"

// HostClient returns a client pinned to the host daemon socket.
// Do NOT use client.FromEnv or the plugin framework's dockerCLI.Client():
// both follow the current docker context and would target a dind env.
func HostClient() (*client.Client, error) {
	return client.New(client.WithHost(hostSocket)) // negotiation default-on, bounded [1.40,1.55]
}
```
**Anti-pattern gate:** `client.New` NOT `NewClientWithOpts` (deprecated, removed next release — L247); NO `WithAPIVersionNegotiation()` (no-op in v0.5.1 — Pitfall 1, L321-323). Grep-review gate: no `FromEnv`, no `dockerCLI.Client()` inside `internal/` (Pitfall 2, L329).

### `internal/dockerops/container.go` (service, CRUD read) — reconcile core

**Analog:** RESEARCH Code Example 1 (L384-418) — name filter probe-verified live (nonexistent name → 0 results, no error).

**Core pattern** (copy from L391-417):
```go
// internal/dockerops/container.go — types from github.com/moby/moby/api@v1.55.0
type ContainerState struct {
	Exists    bool
	Running   bool
	Image     string
	CreatedAt int64 // unix seconds
}

func ContainerByName(ctx context.Context, c *client.Client, name string) (ContainerState, error) {
	f := make(client.Filters).Add("name", name)
	res, err := c.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: f})
	if err != nil {
		return ContainerState{}, err
	}
	if len(res.Items) == 0 {
		return ContainerState{}, nil
	}
	item := res.Items[0]
	return ContainerState{
		Exists:    true,
		Running:   item.State == "running", // container.ContainerState string type
		Image:     item.Image,
		CreatedAt: item.Created,
	}, nil
}
```
**Notes:** container name derivation `dcontext-<name>` fixed by PROJECT.md (A6); no containerID in env.json (D-02).

### `internal/dockerops/size.go` (service, exec-io stream) — D-08 SIZE

**Analog:** RESEARCH Code Example 2 (L420-452) — exec demux verified from moby source (`stdcopy.StdCopy`).

**Core pattern** (copy from L425-451):
```go
// internal/dockerops/size.go
func SizeViaExec(ctx context.Context, c *client.Client, containerName string) (string, error) {
	execID, err := c.ExecCreate(ctx, containerName, client.ExecCreateOptions{
		Cmd: []string{"du", "-s", "/var/lib/docker"},
	})
	if err != nil {
		return "", err
	}
	attach, err := c.ExecAttach(ctx, execID, client.ExecAttachOptions{})
	if err != nil {
		return "", err
	}
	defer attach.Close()
	var out bytes.Buffer
	if _, err := stdcopy.StdCopy(&out, io.Discard, attach.Reader); err != nil {
		return "", err
	}
	fields := strings.Fields(out.String())
	if len(fields) == 0 {
		return "", fmt.Errorf("unexpected du output")
	}
	n, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return "", err
	}
	return units.HumanSize(float64(n)), nil // docker/go-units v0.5.0
}
```
**Error policy (Pitfall 10, L374-378):** exec only when running; parse errors → `-` + stderr note, never crash; stopped/missing/partial → `-`.

### `internal/dockerops/dockerops.go` (interface, testability seam)

**Analog:** RESEARCH structure rationale (L192): `internal/list` depends on narrow interfaces so golden tests inject fakes without a daemon (D-19).

**Interface shape** (derive from usage, no reference code — discretion):
```go
// internal/dockerops/dockerops.go — narrow seam consumed by internal/list
type ContainerState interface { ... } // or func types per call site
```
Planner: define per-consumer interfaces in `internal/list` (consumer-side interfaces), implement in dockerops/contextops.

### `internal/contextops/reexec.go` (utility, request-response) — Pitfall 8

**Analog:** RESEARCH Code Example 3 tail (L495-503).

**Core pattern** (copy from L496-502):
```go
// internal/contextops/reexec.go — args slice, never shell; honor framework env var
func reexec(ctx context.Context, args ...string) ([]byte, error) {
	bin := os.Getenv(metadata.ReexecEnvvar) // DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND
	if bin == "" {
		bin = "docker" // standalone invocation (plugin.RunningStandalone())
	}
	return exec.CommandContext(ctx, bin, args...).Output()
}
```
**Constraints:** args slice, never `sh -c` (shell-injection mitigation, Anti-Pattern L301, SEC table L597); ReexecEnvvar first, PATH fallback only (Pitfall 8).

### `internal/contextops/context.go` (service, CRUD read) — D-10 ACTIVE + existence

**Analog:** RESEARCH Code Example 3 (L454-494) — `ctxRow` JSON shape verified live (`Current`, `Name`, `DockerEndpoint`, `Description`, `Error` — Go-struct keys, not lowercase; Pitfall 7).

**Core patterns** (copy from L461-493):
```go
// ACTIVE source of truth: ~/.docker/config.json currentContext
func CurrentContext(dockerCLI command.Cli) string {
	return dockerCLI.ConfigFile().CurrentContext // "" → default is current
}

type ctxRow struct {
	Name           string
	Current        bool
	Description    string
	DockerEndpoint string
	Error          string
}

func ContextExists(ctx context.Context, name string) (bool, error) {
	out, err := reexec(ctx, "context", "ls", "--format", "json")
	if err != nil {
		return false, err
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var row ctxRow
		if err := dec.Decode(&row); err == io.EOF {
			break
		} else if err != nil {
			return false, err
		}
		if row.Name == name {
			return true, nil
		}
	}
	return false, nil
}
```
**Pitfall 6 (L350-354):** `CurrentContext == ""` → no env active; never treat empty as a match.

### `internal/registry/write.go` (utility, file-I/O) — D-05 atomic writes

**Analog:** RESEARCH Pattern 3 (L249-284) — standard os-package semantics, only helper; no mutating command in Phase 1 (Open Question 1: ship now for tests, enforcement Phase 4).

**Core pattern** (copy from L255-283):
```go
// internal/registry/write.go
func atomicWriteJSON(path string, v any) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".env.json.tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // no-op after successful rename
	if err := json.NewEncoder(f).Encode(v); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil { // fsync file data
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync() // fsync directory entry
}
```
**Pitfall 4 (L338-342):** temp must live in target dir (same filesystem — EXDEV); unit test concurrent writes leave valid JSON (D-19).

### `internal/registry/env.go` (model) — D-02 schema

**Analog:** spec-only. Fields locked (D-02, RESEARCH L14): `schemaVersion`, `name`, `version`, `createdAt`, `status`, `previousContext`; `port` + `digest` land Phase 2 — do NOT include in Phase 1 struct. `schemaVersion` const; format discretion (JSON tags `snake_case` per D-09 convention). Keep env.json never world-writable (V4, RESEARCH L586).

### `internal/registry/scan.go` (service, CRUD read) — D-03/D-13 discovery

**Analog:** RESEARCH Pattern 4 status mapping (L289-294) + Pitfall 5 (L344-348).

**Status mapping to implement** (no code reference — logic is the phase's hand-rolled core, interface-test it):
- dir without readable env.json → `partial` + hint "corrotto" (never fatal — Pitfall 5)
- valid env.json + container absent → `missing` (hint "remove per pulire")
- container `State.Running == false` → `stopped`
- container running → `running` (context absent → still running + hint; context not a 4th locked status)
- missing registry root `~/.dcontext/` → zero envs, NOT error (Environment table L570)
- security: dir names from `os.ReadDir` joined with `filepath.Join` — ReadDir names cannot contain `/` (V5, L587)

### `internal/registry/lock.go` (utility, file-I/O) — D-05 infra

**Analog:** spec-only. `gofrs/flock v0.13.0` on `~/.dcontext/.lock` (stack row L92). Phase 1: helper only, no callers (Open Question 1). Use `TryLock`/`TryLockContext` for busy-UX (Anti-Pattern L302), blocking `Lock()` acceptable in Phase 1 since unused.

### `internal/list/render.go` (component, transform) — D-07/D-08/D-09

**Analog:** RESEARCH Code Example 4 (L505-522) — docker `context ls` style.

**Core pattern** (copy from L508-521):
```go
// internal/list/render.go — table via text/tabwriter, docker-style spacing
func renderTable(w io.Writer, rows []Row) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tSTATUS\tACTIVE\tVERSION\tIMAGE\tSIZE\tCREATED")
	for _, r := range rows {
		active := ""
		if r.Active {
			active = "*"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			r.Name, r.Status, active, r.Version, r.Image, r.Size, r.Created)
	}
	tw.Flush()
}
```
**Sort (D-07):** status rank `running(0) → stopped(1) → missing(2) → partial(3)`, then name. **JSON:** `encoding/json` to stdout, fields `name/status/active/version/image/size/created`, `active` bool, `size` human string, `created` RFC3339 (A2 — formats are discretion, golden test pins). **`-q`:** names only, one per line; `-q` wins over `--format` (A7).

### `internal/list/list.go` (service, transform) — D-12 reconcile-on-read

**Analog:** RESEARCH Pattern 4 (L286-294). Read-only: composes each row from env.json + live sources, NEVER mutates state. Injection seams per L192: `ContainerState(name)`, `ContextExists(name)`, `CurrentContext()`, size func — fakes for golden tests. Daemon-unreachable behavior: planner decision per Open Question 3 (recommend clear stderr error + non-zero exit).

### `cmd/dcontext/root.go` + `cmd/dcontext/list.go` (route/controller)

**Analog:** Pattern 1 cobra sketch (L210-215) — `plugin.Run` callback returns cobra root; `list` registered as child with flags `--format table|json`, `-q` (D-09). `cmd/` is the ONLY layer touching the plugin SDK (`dockerCLI command.Cli`); `internal/*` stay framework-free (structure rationale L192). stdout only through render path; diagnostics → `cmd.ErrOrStderr()` (Pitfall 3).

### `go.mod` + `Makefile` (config)

**Analog:** RESEARCH Standard Stack + Installation (L77-121, L107-118):
```
go 1.25.9                                    # CVE-2026-32288 floor; local 1.26.1 OK
github.com/docker/cli v29.7.2+incompatible   # plugin framework
github.com/moby/moby/client v0.5.1           # host SDK
github.com/spf13/cobra v1.10.2               # command tree
github.com/gofrs/flock v0.13.0               # lock infra
github.com/docker/go-units v0.5.0            # SIZE humanization
# moby/moby/api v1.55.0 transitive
```
Makefile targets (D-15/D-16): `build` → `CGO_ENABLED=0 go build -trimpath -o docker-dcontext ./cmd/dcontext`; `install` → `install -m 755 docker-dcontext ~/.docker/cli-plugins/`; `test`. Module path: discretion (A4, e.g. `github.com/<owner>/dcontext`).

### Tests (D-19)

- `internal/registry/registry_test.go` — atomicity (concurrent writes leave valid JSON, Pitfall 4), corruption tolerance (invalid JSON → partial, no crash, Pitfall 5), dir scan (incl. missing root → zero envs). Fakes not needed — pure filesystem.
- `internal/list/golden_test.go` — golden files for table, json, `-q`, zero envs; inject fakes through `internal/list` interfaces; no daemon, no CLI framework (L192). Golden pins: status order, sort, hint strings (Open Question 4: English), VERSION format (Open Question 2), A2/A7 format choices.

## Shared Patterns

### Pinned host client (SEC-03)
**Source:** 01-RESEARCH.md Pattern 2 (L231-246)
**Apply to:** all `internal/dockerops` callers; single `HostClient()` per command invocation.
Gate: grep `FromEnv|dockerCLI.Client()` in `internal/` → must be zero hits.

### stdout/stderr discipline (plugin contract)
**Source:** 01-RESEARCH.md Pitfall 3 (L332-336)
**Apply to:** every file. stdout = command output only (and framework metadata); all logs/hints/errors → stderr. Violation = "Invalid plugins" in `docker help` + broken `--format json | jq`.

### Re-exec safety (context store)
**Source:** 01-RESEARCH.md Code Example 3 (L496-502)
**Apply to:** all `internal/contextops`. Args slice, no shell; `metadata.ReexecEnvvar` first, `"docker"` fallback.

### Corruption-tolerant state (D-13)
**Source:** 01-RESEARCH.md Pitfall 5 (L344-348)
**Apply to:** `internal/registry/scan.go` + `internal/list`. Per-env errors → `partial` row + hint; only unreadable registry root is fatal. Never auto-rewrite ambiguous state.

### Atomic write (D-05)
**Source:** 01-RESEARCH.md Pattern 3 (L255-283)
**Apply to:** `internal/registry/write.go`; same-dir temp + fsync + rename + dir fsync. Reads never lock.

## No Analog Found (codebase)

Repo is greenfield — **zero existing production files**. Every file above is NEW; closest analog = the verified reference implementation in `01-RESEARCH.md` (module-source reads + live probes, dated 2026-08-13, valid until 2026-09-12). Planner should NOT search for other in-repo patterns; RESEARCH.md L194-522 is the canonical pattern source.

Files where research gives prose/spec only (planner freedom, test-pinned): `env.go`, `lock.go`, `list.go`, `types.go`, `root.go`, `list.go` (cmd), tests, Makefile details.

## Metadata

**Analog search scope:** repo root (all files — only `.git`, `.opencode`, `.planning/` present); milestone research `.planning/research/{SUMMARY,STACK,ARCHITECTURE,PITFALLS,FEATURES}.md` for cross-refs (naming `dcontext-<name>`, precedence, guard patterns)
**Files scanned:** 0 production files (greenfield verified: no `*.go`, no Makefile)
**Pattern extraction date:** 2026-08-13
**Primary analog source:** `01-RESEARCH.md` L194-522 (verified patterns), L77-121 (stack), L107-118 (install)
