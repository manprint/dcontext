# Phase 1: Scaffold, Registry & List - Research

**Researched:** 2026-08-13
**Domain:** Docker CLI plugin (Go) — plugin contract, per-environment state registry, reconciled list view
**Confidence:** HIGH (all core claims verified against module source read this session + live probes against Docker 29.7.2)

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions

#### Registry (stato per-ambiente)
- **D-01:** Stato per-env: un `env.json` per ambiente in `~/.dcontext/environments/<name>/` — dati accanto al bind mount, export/import semplice, nessun lock globale sul registry — **Reversibility:** costly — export/import (Phase 4) e `list` dipendono dalla posizione; spostare dopo richiede migrazione dati
- **D-02:** Campi env.json: `schemaVersion`, `name`, `version` (versione dind), `createdAt`, `status`, `previousContext` (settato al primo activate), `port` (allocata in Phase 2), `digest` immagine (Phase 2). Nessuna cache size nel file (D-08 risolve size live)
- **D-03:** Discovery lista via scan della dir `~/.dcontext/environments/`: ogni sottodir è un ambiente; dir senza env.json leggibile mostrata come `partial`
- **D-04:** Identità canonica = dir ambiente. Se la dir sparisce l'ambiente è morto; il nome ambiente coincide con il nome della dir
- **D-05:** Scrittura atomica: temp file + rename, con fsync. Flock globale (`~/.dcontext/.lock`) per comandi che mutano stato (Phase 1: nessuno, ma infra preparata); letture senza lock
- **D-06:** Schema versionato: campo `schemaVersion` in ogni env.json; struttura stabile documentata (ARCHITECTURE.md), migrazione su bump

#### Output list
- **D-07:** 7 colonne: NAME, STATUS, ACTIVE, VERSION, IMAGE, SIZE, CREATED; ordine ambienti: per stato (running/stopped/missing/partial), poi alfabetico
- **D-08:** Stile tabella docker (spazi, stile `docker context ls`, tabwriter); SIZE calcolata dal demone dind (du via docker exec), `-` se ambiente fermo
- **D-09:** Flag `--format table|json` e `-q` in Phase 1; JSON con campi stabili `name/status/active/version/image/size/created` (niente `sizeCache`)
- **D-10:** ACTIVE = `*` accanto all'ambiente il cui context `dcontext-<name>` è il `currentContext` attuale in `~/.docker/config.json`
- **D-11:** 4 stati: `running`/`stopped`/`missing` (container assente ma dir+env.json presenti)/`partial` (dir senza env.json valido); hint di riparazione mostrati come nota (es. "remove per pulire")

#### Politica reconcile
- **D-12:** Reconcile on-demand: ogni comando riconcilia (rilegge container/context live), aggiorna il file solo se necessario; `list` è read-only e compone la vista da live + env.json — **Reversibility:** reversible
- **D-13:** Mai distruggere stato: env.json corrotto (JSON invalido) → `partial` con hint "corrotto"; stato ambiguo mai riscritto automaticamente; nessuna auto-cancellazione — **Reversibility:** one-way — cancellare dati è irreversibile, quindi la politica è per design
- **D-14:** Hint di riparazione sì, auto-repair no: container/context mancanti → stato `missing` + hint; nessun ricreamento automatico di context/container

#### Install & layout
- **D-15:** Install via Makefile: `make install` → `go build` + `install -m 755` a `~/.docker/cli-plugins/docker-dcontext`
- **D-16:** Aggiornamento = overwrite binario; il plugin funziona anche con ambiente attivo (re-exec usa la CLI originale via `DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND`)
- **D-17:** Layout: modulo singolo Go con `cmd/dcontext` (main + plugin.Run) e package interni `internal/dockerops` (host client pinnato), `internal/contextops` (re-exec CLI per context store), `internal/registry` (env.json), `internal/list` — **Reversibility:** costly — molti call site dipendono dai nomi package; rinominare dopo Phase 3+ tocca tutto
- **D-18:** Entrypoint: framework plugin ufficiale `github.com/docker/cli/cli-plugins/plugin.Run` — metadata subcomando hidden auto-registrato, stdout pulito, gestione flag globali
- **D-19:** Test unitari obbligatori: registry (atomicità, corruzione, dir scan) + golden test output list (table, json, -q, zero ambienti)

### the agent's Discretion
- Nessuna area ha delegato scelte all'agente: tutte le decisioni sono esplicite sopra. Restano discrezionali solo dettagli implementativi (nomi file, helper funzioni, messaggi errore non definiti).

### Deferred Ideas (OUT OF SCOPE)
- `--format json` completo con campi estesi — rinviato a v2 (LIFE-09), in Phase 1 solo campi stabili base
- `sizeCache` nel env.json — scartato per scelta D-08 (size live dal demone)
- Auto-repair context mancanti — scartato (D-14), resta hint di riparazione
</user_constraints>

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| VER-02 | User on Docker CLI 27+ can install the plugin — metadata `SchemaVersion "0.1.0"`, binario `docker-dcontext` in `~/.docker/cli-plugins/`, entrypoint `plugin.Run` | Contract **verified live** this session (Docker 29.7.2): `plugin.Run` + metadata struct read from docker/cli v29.7.2+incompatible source; probe plugin installed → `docker help` lists `dcontext*`, `docker info` shows no invalid plugins, metadata subcommand emits pure JSON |
| LIFE-04 | `dcontext list` — tabella NAME, STATUS, ACTIVE (`*`), VERSION, IMAGE, SIZE, CREATED; `--format table|json`, `-q` | Reconcile read path fully specified: moby SDK APIs verified from source (ContainerList/Inspect, exec du + stdcopy); context check via `docker context ls --format json` (fields verified live); golden tests for table/json/-q/zero-envs (D-19) |
| STATE-01 | dcontext tracks per-environment state in `env.json` — previousContext, versione dind, createdAt, status; reconcile contro stato live a ogni comando | env.json schema locked (D-02); atomic write pattern (temp+rename+fsync, D-05) — standard os package API; corrupt/missing state → `partial` senza crash (D-13); flock helper (gofrs/flock v0.13.0 verified) |
| SEC-03 | Plugin never operates on the wrong daemon — host ops via client pinned `unix:///var/run/docker.sock` | `client.New(client.WithHost("unix:///var/run/docker.sock"))` verified live (moby client v0.5.1): ServerVersion 29.7.2 reached through pinned socket; never `FromEnv`/`dockerCLI.Client()` (ambient) |

## Summary

Phase 1 is a greenfield Go scaffold of a Docker CLI plugin with three deliverables: (1) the plugin contract itself — a binary `docker-dcontext` that `plugin.Run` (docker/cli v29.7.2+incompatible) wires into the Docker CLI with an auto-registered hidden metadata subcommand; (2) a per-environment state registry (`~/.dcontext/environments/<name>/env.json`, atomic writes, corruption-tolerant scan); (3) a read-only `list` command that reconciles env.json against live container state (moby SDK pinned to the host socket — SEC-03) and live context state (docker CLI re-exec) and renders NAME/STATUS/ACTIVE/VERSION/IMAGE/SIZE/CREATED as table, JSON, or `-q`.

Every core claim in this research was verified at the primary-source level this session: docker/cli v29.7.2+incompatible and moby/moby/client v0.5.1 module sources were downloaded from the Go proxy and read directly (plugin.go, metadata.go, client.go, version.go, container_list.go, container_inspect.go, container_exec.go, filters.go, configfile/file.go, config.go); a minimal probe plugin was compiled and installed, proving the VER-02 contract end-to-end on the local Docker 29.7.2 (help listing, `docker info` plugins, metadata JSON purity, `DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND=docker`); the pinned host client was exercised against the live daemon (ServerVersion 29.7.2, API 1.55, name filter query). The two open gaps flagged at planning time are both **resolved**: (a) moby client v0.5.1 has built-in *bounded* API negotiation `[MinAPIVersion=1.40, MaxAPIVersion=1.55]` default-on — host 20.x (API 1.41) is covered and `WithAPIVersionNegotiation()` is now a no-op; (b) Go floor: toolchain 1.26.1 installed locally, moby client requires go ≥1.24, and CVE-2026-32288 (archive/tar) dictates `go 1.25.9` as the go.mod floor — set once now.

**Primary recommendation:** scaffold exactly per locked decisions D-15..D-19 with `go 1.25.9`, `github.com/docker/cli v29.7.2+incompatible`, `github.com/moby/moby/client v0.5.1`, `github.com/spf13/cobra v1.10.2`, `github.com/gofrs/flock v0.13.0` (lock infra, D-05), `github.com/docker/go-units v0.5.0` (SIZE humanization). Build `internal/list` against small interfaces (container state, context state, size, config) so golden tests run without a daemon (D-19). Never call `dockerCLI.Client()` or `client.FromEnv` for host ops — single pinned host client in `internal/dockerops` (SEC-03).

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| Plugin discovery/install (VER-02) | Docker CLI plugin manager (`~/.docker/cli-plugins/`) | — | Contract is CLI-side: binary name, mode 0755, metadata subcommand. Verified live |
| env.json state (STATE-01) | Plugin filesystem layer (`~/.dcontext/environments/`) | — | D-01/D-03/D-04: per-env file, dir scan discovery, dir = identity. Plugin owns the only persistent truth |
| Container state reconcile | Host daemon (API tier) via `internal/dockerops` | — | Live state lives in the daemon; moby SDK pinned socket (SEC-03). Never ambient client |
| Context state reconcile + ACTIVE | Docker CLI context store via `internal/contextops` (re-exec) | `~/.docker/config.json` read (D-10) | Context store has no Engine API; CLI is the supported interface; ACTIVE from `currentContext` in config.json |
| Output rendering (table/json/-q) | Plugin CLI tier (`internal/list`) | — | stdout reserved for output (contract); tabwriter + encoding/json |
| Locking infra (D-05) | Plugin filesystem layer (`internal/registry`) | — | flock on `~/.dcontext/.lock`; no mutators in Phase 1, helper only |

## Standard Stack

### Core

| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| Go toolchain | **1.25.9+** (go.mod floor; installed: 1.26.1) | Language + build | CVE-2026-32288 (archive/tar sparse-map DoS) fixed in ≥1.25.9 — floor set once, matters for Phase 4 pipeline. moby client v0.5.1 requires go ≥1.24 (`[VERIFIED: moby/client@v0.5.1/go.mod:3]`). Plugins must be standalone executables |
| github.com/docker/cli (`cli-plugins/plugin`, `cli-plugins/metadata`, `cli/command`, `cli/config`) | v29.7.2+incompatible | Plugin framework + metadata contract | Sanctioned entrypoint `plugin.Run` auto-registers hidden `docker-cli-plugin-metadata`, handles global flags, sets `DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND`. No root go.mod → `+incompatible` tag. **Verified from source + live probe this session** |
| github.com/moby/moby/client | v0.5.1 | Docker Engine API SDK (host ops) | Canonical module post docker/docker split; `client.New(ops ...Opt)` new API (NewClientWithOpts deprecated, removed next release); negotiation **default-on and bounded** `[1.40, 1.55]` → host 20.x covered. **Verified from source + live** |
| github.com/spf13/cobra | v1.10.2 | Command tree | Required by `plugin.Run` signature `func(command.Cli) *cobra.Command`; same framework as docker CLI. Latest verified on proxy |

### Supporting

| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| github.com/gofrs/flock | v0.13.0 | flock helper `~/.dcontext/.lock` (D-05 infra) | Scaffold now; enforcement in Phase 4 (STATE-02). `TryLockContext(ctx, retry)` non-blocking, `Lock()` blocking. Alternative: `syscall.Flock` (linux-only, zero-dep) |
| github.com/docker/go-units | v0.5.0 | `HumanSize(float64)` for SIZE column | Humanize bytes from `du` output; same units style as docker |
| github.com/moby/moby/api | v1.55.0 (transitive) | `container.Summary`/`InspectResponse` types, `pkg/stdcopy.StdCopy` demux | Types for list/reconcile; stdcopy for exec output demultiplexing |
| stdlib: os, encoding/json, text/tabwriter, path/filepath, os/exec | — | Atomic writes, JSON output, table render, paths, re-exec | Always |

### Alternatives Considered

| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| moby client v0.5.1 `client.New` | `NewClientWithOpts` | Deprecated (`[VERIFIED: client.go:171]`); **removed in next release** — use `New` |
| `WithAPIVersionNegotiation()` opt | Hand-rolled ping negotiation loop | Option is a **no-op** in v0.5.1 (`[VERIFIED: client_options.go:391-394]`) — negotiation is default. Hand-rolling duplicates built-in bounded logic |
| docker/cli `cli/config/configfile` | Hand-parsed JSON of config.json | Framework already loads it (`dockerCLI.ConfigFile()`); struct has typed `CurrentContext` (D-10) |
| gofrs/flock | `syscall.Flock` | Both fine (Linux-only project); gofrs adds ctx-aware retry + portability, tiny dep |
| github.com/docker/docker (legacy path) | moby modules | Legacy deprecated since v29 (milestone research, moby#52404); new features land in moby only |

**Installation:**
```bash
go mod init <module>            # module path: discretion (e.g. github.com/<owner>/dcontext)
go get github.com/docker/cli@v29.7.2+incompatible
go get github.com/moby/moby/client@v0.5.1
go get github.com/spf13/cobra@v1.10.2
go get github.com/gofrs/flock@v0.13.0
go get github.com/docker/go-units@v0.5.0
# go.mod go directive: `go 1.25.9` (CVE floor; local toolchain 1.26.1 OK)
CGO_ENABLED=0 go build -trimpath -o docker-dcontext ./cmd/dcontext
install -m 755 docker-dcontext ~/.docker/cli-plugins/
```

**Version verification (this session):** all versions confirmed against Go proxy (`go list -m -versions`): docker/cli v29.7.2+incompatible exists; moby/moby/client latest v0.5.1; cobra latest v1.10.2; gofrs/flock latest v0.13.0; go-units v0.5.0 in cache. Sources downloaded and read directly — not training memory.

## Package Legitimacy Audit

> The gsd-tools legitimacy seam supports only npm/pypi/crates ecosystems — Go modules cannot be checked through it (attempted, returns SUS with null signals for all). Substitute verification performed instead:

| Package | Registry | Verification | Source Repo | Verdict | Disposition |
|---------|----------|--------------|-------------|---------|-------------|
| github.com/docker/cli | Go proxy | v29.7.2+incompatible confirmed; source read; **imported by the real docker CLI itself** | github.com/docker/cli | OK (proxy+source) | Approved |
| github.com/moby/moby/client | Go proxy | v0.5.1 confirmed; source read | github.com/moby/moby | OK (proxy+source) | Approved |
| github.com/moby/moby/api | Go proxy | v1.55.0 (dependency of client v0.5.1, go.mod:13) | github.com/moby/moby | OK (proxy+source) | Approved |
| github.com/spf13/cobra | Go proxy | v1.10.2 confirmed; **imported by docker/cli plugin.go:18** | github.com/spf13/cobra | OK (proxy+source) | Approved |
| github.com/gofrs/flock | Go proxy | v0.13.0 confirmed; source read | github.com/gofrs/flock | OK (proxy+source) | Approved |
| github.com/docker/go-units | Go proxy | v0.5.0 confirmed; source read | github.com/docker/go-units | OK (proxy+source) | Approved |

**Legitimacy reasoning:** the strongest possible signal — docker/cli v29.7.2+incompatible's own `cli-plugins/plugin/plugin.go` imports `github.com/moby/moby/client` and `github.com/spf13/cobra` (lines 17-18, read this session). A plugin built on these modules is on the exact dependency path the docker CLI itself ships. All are multi-year, canonical, high-download modules. No postinstall concept in Go. **No packages removed; none flagged.** (Milestone-research `klauspost/compress` is a Phase 4 concern, not installed in Phase 1.)

## Architecture Patterns

### System Architecture Diagram

```
docker CLI (host, 27+)
  │ resolution: ~/.docker/cli-plugins/docker-dcontext (mode 0755)
  │ validation: hidden `docker-cli-plugin-metadata` → pure JSON (SchemaVersion "0.1.0", Vendor)
  ▼ exec (sets DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND)
┌────────────────────────── dcontext plugin (Go) ──────────────────────────┐
│ cmd/dcontext (cobra): plugin.Run + `list` (only user-facing cmd, Ph1)    │
│   ├─► internal/registry ── scan ~/.dcontext/environments/<name>/env.json │
│   │     (atomic read/write temp+rename+fsync; flock helper ~/.dcontext/.lock)
│   ├─► internal/dockerops ── moby SDK, client pinned unix:///var/run/     │
│   │     docker.sock (SEC-03): ContainerList (name filter) → state;       │
│   │     exec du (running) → SIZE; never ambient client                    │
│   ├─► internal/contextops ── re-exec original docker CLI: context ls     │
│   │     --format json → context exists?; config.json currentContext →    │
│   │     ACTIVE (D-10)                                                     │
│   └─► internal/list ── compose view (live + env.json, read-only, D-12),  │
│         sort (status, alpha — D-07), render table/json/-q → stdout       │
└───────────────────────────────────────────────────────────────────────────┘
  external actors:  host daemon (socket) │ docker context store (CLI) │ ~/.dcontext (plugin-owned)
```

### Recommended Project Structure

```
dcontext/
├── go.mod                    # go 1.25.9; deps per Standard Stack
├── Makefile                  # build / install (D-15) / test
├── cmd/dcontext/
│   ├── main.go               # plugin.Run(makeCmd, metadata.Metadata{SchemaVersion:"0.1.0", Vendor:...})
│   ├── root.go               # cobra tree; list command registration
│   └── list.go               # list command: flags --format/-q, wires internal/list
└── internal/
    ├── registry/
    │   ├── env.go            # Env struct + JSON schema (D-02 fields), schemaVersion const
    │   ├── scan.go           # dir scan ~/.dcontext/environments/ → []EnvEntry (D-03)
    │   ├── write.go          # atomic write: temp+fsync+rename (D-05)
    │   └── lock.go           # flock helper on ~/.dcontext/.lock (D-05 infra)
    ├── dockerops/
    │   ├── client.go         # HostClient() pinned unix:///var/run/docker.sock (SEC-03)
    │   ├── container.go      # container state lookup by name dcontext-<name>; exec du SIZE
    │   └── dockerops.go      # interface: ContainerState(name) (State, error) — testable
    ├── contextops/
    │   ├── reexec.go         # exec original CLI (ReexecEnvvar, fallback "docker"); args slice
    │   └── context.go        # ContextExists(name) via `context ls --format json`; CurrentContext()
    └── list/
        ├── list.go           # Reconcile+compose: []Row from registry+live (read-only, D-12)
        ├── types.go          # Row struct: Name/Status/Active/Version/Image/Size/Created
        ├── render.go         # tabwriter table / JSON / -q; sort status→alpha (D-07)
        └── golden_test.go    # golden files: table, json, -q, zero envs (D-19)
```

Rationale (from D-17): only `cmd/dcontext` touches the plugin SDK; `internal/*` are pure libs, unit-testable without the CLI framework or a daemon. `internal/list` depends on narrow interfaces (`dockerops.ContainerState`, `contextops.ContextExists`, `config.CurrentContext`, size func) so golden tests inject fakes — D-19 without a live daemon.

### Pattern 1: plugin.Run Entrypoint + Metadata
**What:** `main()` calls `plugin.Run(makeCmd, metadata.Metadata{...})`; framework auto-registers hidden metadata subcommand and owns global flag parsing.
**When to use:** Always — D-18 locked. Verified: `newPluginCommand` adds `newMetadataSubcommand` (`[VERIFIED: cli-plugins/plugin/plugin.go:182-185]`), Hidden:true (line 211), RunE JSON-encodes metadata to `os.Stdout` with 5-space indent (lines 216-221).
**Example (compiled and run live this session — output was the exact JSON below):**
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
		SchemaVersion:    "0.1.0", // mandatory, must be exactly this ([VERIFIED: metadata.go:26])
		Vendor:           "dcontext", // mandatory ([VERIFIED: metadata.go:28])
		Version:          "0.1.0",
		ShortDescription: "Manage dcontext dind environments",
	})
}
```
`$ docker-dcontext docker-cli-plugin-metadata` → `{\n     "SchemaVersion": "0.1.0",\n     "Vendor": "dcontext",...}` — pure JSON on stdout (verified).

### Pattern 2: Explicit Host Client (SEC-03)
**What:** one host client for all host-daemon ops, pinned to the unix socket. Never `dockerCLI.Client()` (follows current context → when a dcontext env is active, it would talk to the dind daemon — Pitfall 2).
**When to use:** every `internal/dockerops` call.
**Example (run live this session — ServerVersion returned `29.7.2`, API `1.55`):**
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
Note: `client.NewClientWithOpts` is deprecated (`[VERIFIED: client.go:171]`); `client.New` is the v0.5.1 API (`[VERIFIED: client.go:191]`).

### Pattern 3: Atomic Write (temp + fsync + rename)
**What:** write env.json via temp file in the same directory → fsync → rename; fsync dir after. Reads never lock (D-05).
**When to use:** any env.json write (Phase 1: none on user path, but helper needed for tests + Phase 2+).
**Example:**
```go
// internal/registry/write.go — pattern (standard os package semantics)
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

### Pattern 4: Reconcile-on-Read (list composition)
**What:** `list` composes each row from env.json + live sources; it never mutates state (D-12). Container looked up by name `dcontext-<name>` (identity = dir, D-04; container name derivation fixed by PROJECT.md — no containerID needed in env.json).
**When to use:** the `list` command.
**State mapping (D-11, reconciled against live):**
- env.json unreadable/invalid/missing in existing dir → `partial` (D-13: no crash, hint "corrotto")
- env.json valid + container absent → `missing` (hint: container removed externally, "remove per pulire")
- container exists, `State.Running == false` (`[VERIFIED: api/types/container/container.go:77]`) → `stopped`
- container exists, `State.Running == true` → `running`; context absent → still `running` + hint (context is not one of the 4 locked statuses — D-11)
- ACTIVE: `*` iff `config.json.currentContext == "dcontext-<name>"` (D-10)

### Anti-Patterns to Avoid
- **Ambient client for host ops:** `dockerCLI.Client()` / `client.FromEnv` — follows context; with env active talks to dind (recursion trap). Pin the socket (Pattern 2).
- **Hand-rolled metadata subcommand:** framework auto-registers it; duplicates would collide.
- **`WithAPIVersionNegotiation()` as a "required" call:** no-op in v0.5.1 — dead code, remove from examples.
- **Logging to stdout:** stdout is the command-output channel (and the metadata contract); all logs/diagnostics → stderr.
- **Shell-interpolated exec:** re-exec with args slice, never `sh -c` (env names/dir names are external input).
- **Blocking flock with no timeout:** use `TryLock`/`TryLockContext` for the "busy" UX (Phase 4 enforcement).

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Plugin framework/entrypoint | Manual metadata subcommand, own global flag parsing | `plugin.Run` (docker/cli) | Contract strictness: hidden subcommand, stdout purity, ReexecEnvvar — all framework-owned (verified source) |
| Engine API client | exec `docker ps/inspect` per call | moby/moby client SDK | Typed, version-negotiated, streaming-aware; CLI is a thin wrapper over it |
| API version negotiation | Ping loop + version pinning | Built-in bounded negotiation [1.40, 1.55] | Default-on in v0.5.1; covers host 20.x (API 1.41) through 29.x (1.55) |
| Context store ops | Writing `~/.docker/contexts/` or config.json | re-exec `docker context ...` | Store format undocumented CLI-internal; corrupts user's whole docker config |
| config.json reading | Hand-parsed JSON | `cli/config/configfile` via `dockerCLI.ConfigFile()` | Typed struct, DOCKER_CONFIG-aware, already loaded by framework |
| Locking | Raw `open+flock` boilerplate | gofrs/flock | Context-aware retry, correct close semantics, no stale-lock edge cases |
| SIZE humanization | `fmt.Sprintf("%.2fGB")` | docker/go-units `HumanSize` | Matches docker's own unit formatting |

**Key insight:** this phase's complexity is contract-compliance (metadata, stdout, discovery) and state integrity (atomicity, corruption tolerance) — both are solved problems with canonical libraries. The only hand-rolled logic that matters is the reconcile/status mapping, which must be interface-tested (D-19).

## Common Pitfalls

### Pitfall 1: `WithAPIVersionNegotiation()` believed necessary — it's a no-op
**What goes wrong:** copied from old docker/docker-era examples; reviewer churn; false sense of "negotiation configured".
**Why:** v0.5.1 negotiation is default-on at `client.New` (`[VERIFIED: client.go:184-188]` doc); `WithAPIVersionNegotiation` returns nil, no-op (`[VERIFIED: client_options.go:391-394]`).
**How to avoid:** omit it. Use `WithAPIVersion` only if a fixed version is ever needed.
**Warning signs:** comment claiming the option "enables" negotiation.

### Pitfall 2: Host ops through the ambient client → wrong daemon (SEC-03 violation)
**What goes wrong:** with `dcontext-<env>` active, `list` inspects containers inside the dind env, not the host.
**Why:** framework client binds to current context.
**How to avoid:** single `dockerops.HostClient()` pinned to `unix:///var/run/docker.sock`; grep-review: no `FromEnv`, no `dockerCLI.Client()` in `internal/` except documented.
**Warning signs:** list shows containers that don't exist on host while env active.

### Pitfall 3: stdout pollution breaks the metadata contract / script safety
**What goes wrong:** a `fmt.Println` debug line anywhere → CLI marks plugin invalid (`docker help` hides it); logs in list output break `--format json` consumers.
**Why:** framework metadata handler prints to os.Stdout directly; CLI rejects extra text; scripts parse stdout.
**How to avoid:** all logging via stderr (or a logger bound to `cmd.ErrOrStderr()`); stdout only through the render path.
**Warning signs:** `docker help` shows "Invalid plugins"; `docker dcontext list --format json | jq .` fails.

### Pitfall 4: env.json write without same-dir temp + fsync
**What goes wrong:** rename across filesystems fails (EXDEV); torn write after crash; reordered concurrent writes.
**Why:** temp must be on the same filesystem as target; rename atomicity requires it; fsync guarantees durability.
**How to avoid:** Pattern 3 verbatim; unit test: concurrent writes leave valid JSON (D-19).
**Warning signs:** temp files leaking in env dir.

### Pitfall 5: Corrupt/partial state crashes list
**What goes wrong:** one env with broken env.json makes the whole `list` fail — violates D-13.
**Why:** scan treats decode error as fatal instead of `partial`.
**How to avoid:** scan maps per-dir errors to `partial` rows + hint; only truly unreadable registry root is fatal.
**Warning signs:** `list` errors mentioning a single env's file.

### Pitfall 6: ACTIVE misdetection when `currentContext` empty
**What goes wrong:** `*` never shown or shown wrongly.
**Why:** config.json without `currentContext` field means `default` is current (verified live: no field → `default *`).
**How to avoid:** `CurrentContext == ""` → no env is active; compare `dockerCLI.ConfigFile().CurrentContext` (D-10).
**Warning signs:** `docker context ls` shows `default *` but list marks an env active.

### Pitfall 7: context-ls JSON field names
**What goes wrong:** parsing `--format json` with docker-style lowercase keys fails.
**Why:** output is Go-struct JSON: `Current`, `Name`, `DockerEndpoint`, `Description`, `Error` (verified live this session).
**How to avoid:** define struct with those exact keys, or better — read ACTIVE from config.json (D-10) and use `context ls` only for existence.
**Warning signs:** empty Name after decode.

### Pitfall 8: `docker` from PATH when re-execing
**What goes wrong:** version mismatch with the invoking CLI; context store drift.
**Why:** PATH lookup may find another docker binary.
**How to avoid:** `os.Getenv(metadata.ReexecEnvvar)` first, fallback `"docker"` (only for standalone `RunningStandalone()`); args slice, no shell (`[VERIFIED: metadata.go:21]`).
**Warning signs:** re-exec behaves differently from `docker dcontext` invocation.

### Pitfall 9: negotiation lazy — first request pays the version probe
**What goes wrong:** first daemon call slow or failing on unreachable daemon even for trivial queries.
**Why:** negotiation happens on first request (`[VERIFIED: client.go:184-186]`).
**How to avoid:** acceptable; surface daemon errors per-command with clear message; don't pre-ping in list (read-only, D-12).
**Warning signs:** timeout logs on first list call against unreachable daemon — decide error behavior deliberately.

### Pitfall 10: SIZE via `du` semantics
**What goes wrong:** wrong unit/format; exec on stopped container errors; `-` missing.
**Why:** dind stopped → no exec possible; du output `"<bytes> /var/lib/docker"` must be parsed; container may be busybox (no `-B` flags portability).
**How to avoid:** only exec when running; parse first whitespace token as bytes; `HumanSize`; stopped/missing/partial → `-` (D-08). Parse errors → `-` + stderr note, never crash.
**Warning signs:** SIZE column shows raw du text.

## Code Examples

Verified patterns from primary sources (module cache) and live probes this session:

### 1. Container state lookup by name + running check (reconcile core)
```go
// internal/dockerops/container.go — types from github.com/moby/moby/api@v1.55.0
// container.Summary: Names []string, Image string, Created int64, State ContainerState, Status string
//   ([VERIFIED: api/types/container/container.go:92-111])
// container.State: Status ContainerState ("running","exited",...), Running bool
//   ([VERIFIED: api/types/container/container.go:75-84])
type ContainerState struct {
	Exists    bool
	Running   bool
	Image     string
	CreatedAt int64 // unix seconds
}

// ContainerByName lists host containers filtered by exact name.
// Name filter values may include a leading slash; matching is by exact
// name. (Probe verified: filter "dcontext-nonexistent" → 0 results, no error.)
func ContainerByName(ctx context.Context, c *client.Client, name string) (ContainerState, error) {
	f := make(client.Filters).Add("name", name) // client.Filters = map[string]map[string]bool ([VERIFIED: filters.go:17])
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
		Running:   item.State == "running", // ContainerState string type
		Image:     item.Image,
		CreatedAt: item.Created,
	}, nil
}
```

### 2. SIZE via docker exec du (D-08) — full demux
```go
// internal/dockerops/size.go
// ExecCreate → ExecAttach (no TTY → multiplexed stream) → stdcopy.StdCopy demux → ExecInspect for exit code.
//   ([VERIFIED: client/container_exec.go:14-29, 105-140, 162-185]; stdcopy.StdCopy at api/pkg/stdcopy/stdcopy.go:50)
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
	// du -s output: "<bytes>\t/var/lib/docker" (or "<bytes> /var/lib/docker")
	fields := strings.Fields(out.String())
	if len(fields) == 0 {
		return "", fmt.Errorf("unexpected du output")
	}
	n, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return "", err
	}
	return units.HumanSize(float64(n)), nil // docker/go-units v0.5.0 ([VERIFIED: size.go:66])
}
```

### 3. Context existence + ACTIVE (D-10)
```go
// internal/contextops/context.go
// ACTIVE source of truth: ~/.docker/config.json currentContext — read via the
// framework-loaded config file. ConfigFile.CurrentContext string `json:"currentContext,omitempty"`
//   ([VERIFIED: cli/config/configfile/file.go:52,73]); config.Dir() honors DOCKER_CONFIG
//   ([VERIFIED: cli/config/config.go:24,77])
func CurrentContext(dockerCLI command.Cli) string {
	return dockerCLI.ConfigFile().CurrentContext // "" → default is current
}

// ContextExists via re-exec: `docker context ls --format json`.
// Verified live output shape: {"Current":true,"Description":...,"DockerEndpoint":...,"Error":"","Name":"default"}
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

// internal/contextops/reexec.go — args slice, never shell; honor framework env var
func reexec(ctx context.Context, args ...string) ([]byte, error) {
	bin := os.Getenv(metadata.ReexecEnvvar) // DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND ([VERIFIED: metadata.go:21])
	if bin == "" {
		bin = "docker" // standalone invocation (plugin.RunningStandalone())
	}
	return exec.CommandContext(ctx, bin, args...).Output()
}
```

### 4. Render: tabwriter table (docker context ls style)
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
Sort order: by status rank `running(0) → stopped(1) → missing(2) → partial(3)`, then `name` (D-07). `-q` prints names only, one per line (docker convention). JSON: `encoding/json` encoder to stdout, fields per D-09 (`name/status/active/version/image/size/created`), `active` as bool, `size` as human string, `created` as RFC3339 (format choices are the agent's discretion — locked field names only).

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| `client.NewClientWithOpts(WithHost(...), WithAPIVersionNegotiation())` | `client.New(client.WithHost(...))`; negotiation default-on | moby client v0.5.x (2026) | v0.5.1: NewClientWithOpts deprecated, removed next release; WithAPIVersionNegotiation no-op |
| Unbounded auto-negotiation (footgun) | Bounded negotiation `[1.40, 1.55]` built into client | v0.5.x (moby#46890 guidance adopted) | Host 20.x (API 1.41) through 29.x (1.55) supported with zero config — resolves the planning gap |
| github.com/docker/docker client | github.com/moby/moby/client + api | Docker v29 (moby#52404) | Legacy path frozen; new code must use moby modules |
| Hand-rolled metadata subcommand | Auto-registered by `plugin.Run` | docker/cli 19.03+ | Contract unchanged: SchemaVersion "0.1.0" (no "metadata v2" exists) |

**Deprecated/outdated:**
- `NewClientWithOpts` — removed in next moby client release; use `New`
- `WithAPIVersionNegotiation()` — no-op in v0.5.1; omit
- `github.com/docker/docker/client` — legacy; moby modules only
- `container.Summary.Latest`/`Since` options — non-functional; use `Limit`/filters (`[VERIFIED: container_list.go:27-34]`)

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|-------|---------|---------------|
| A1 | IMAGE column derived from env.json `version` as `docker:<version>-dind` (D-02 stores `version`, not `image`; container inspect `Image` field available when container exists) | List/IMAGE column | Low — cosmetic column; container inspect can override when present |
| A2 | JSON list output formats: `active` bool, `size` human string, `created` RFC3339 | List/JSON | Low — D-09 locks field names only; formats are executor discretion, golden test pins them |
| A3 | go.mod `go 1.25.9` floor (CVE-2026-32288); local toolchain 1.26.1 satisfies | Stack | Low — safe overshoot; moby client needs ≥1.24 |
| A4 | Module path (e.g. `github.com/<owner>/dcontext`) — greenfield, unset | Structure | Low — trivially renameable before first release |
| A5 | `du -s /var/lib/docker` inside dind outputs `"<bytes> <path>"` (GNU/busybox du) | SIZE | Medium — unverified live (no dind container running this session); parser tolerates tab/space, errors → `-` |
| A6 | Container identified by name `dcontext-<name>` (no containerID in env.json per D-02) | Reconcile | Low — name derivation fixed by PROJECT.md; name filter verified live |
| A7 | `-q` wins over `--format` when both given (docker convention) | List flags | Low — executor discretion; pin in golden test |
| A8 | Context existence check via `docker context ls --format json` works without daemon access (context store is local CLI state) | Reconcile | Medium — verified live on this machine (works); failure mode: `docker` binary missing when standalone |
| A9 | `dockerCLI.ConfigFile()` is loaded by the framework before list's RunE executes (PersistentPreRunE → Initialize) | ACTIVE | Low — framework contract; probe verified plugin.Run path works |

## Open Questions

1. **Env.json write paths in Phase 1** — no command mutates state (D-05: "Phase 1: nessuno"). Does Phase 1 ship the atomic-write helper + flock helper *used only by unit tests*? Recommendation: yes (D-19 tests atomicity; helper lands now, enforcement Phase 4). Planner should make this an explicit task, not implicit.
2. **VERSION column format** — raw dind version from env.json (`29.7.2`) or prefixed (`v29.7.2`)? Recommendation: raw string as stored; golden test pins it. (Discretion.)
3. **`list` behavior when host daemon unreachable** — full error, or degrade (sizes `-`, statuses from env.json only)? Recommendation: clear error on stderr + exit non-zero (state from live is the product promise); planner decides per D-12 read-only semantics. Flag for user if a degraded mode is preferred.
4. **Context-missing hint wording** — D-11 mandates hints (es. "remove per pulire") but exact strings are discretion. Golden tests pin them; keep English (tooling) vs Italian (user) — pick once. Recommendation: English error/hint text, consistent with docker CLI.

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|------------|------------|-----------|---------|----------|
| Go toolchain | Build/tests | ✓ | 1.26.1 (≥1.25.9 floor) | — |
| Docker CLI | Plugin invocation/discovery, context re-exec | ✓ | 29.7.2 | — |
| Docker daemon | `list` reconcile (host socket), SEC-03 probe | ✓ | 29.7.2, API 1.55, socket `/var/run/docker.sock` | — |
| `~/.docker/cli-plugins/` | Install target (D-15) | ✓ writable (docker-dvol, docker-scout present; probe plugin installed/removed OK) | — | — |
| `~/.docker/config.json` | ACTIVE read (D-10) | ✓ exists, no `currentContext` field → default current | — | — |
| Go proxy network | `go get` dependencies | ✓ (all modules downloaded this session) | — | vendored fallback |
| `~/.dcontext/` | Registry root (D-01) | ✗ does not exist yet — registry scan must tolerate missing root (zero envs case) | — | plugin creates on demand |
| dind container | SIZE exec path (A5) | ✗ no dind running (Phase 2 concern) | — | `-` for all rows until create lands |

**Missing dependencies with no fallback:** none — all Phase 1 external deps present.
**Missing dependencies with fallback:** `~/.dcontext/` absent → zero-env path (success criterion 3 explicitly covers zero environments); dind absent → SIZE `-` (D-08 stopped semantics).

## Security Domain

> security_enforcement: true in `.planning/config.json` (absent-as-enabled). ASVS L1.

### Applicable ASVS Categories

| ASVS Category | Applies | Standard Control |
|---------------|---------|-----------------|
| V2 Authentication | no | CLI plugin, no auth surface |
| V3 Session Management | no | Stateless per-invocation |
| V4 Access Control | partial | `~/.dcontext/` created with user-own 0755/0600 semantics; env.json never world-writable |
| V5 Input Validation | yes | Dir names from filesystem scan joined with `filepath.Join` (no path traversal — ReadDir names cannot contain `/`); re-exec args as slice (no shell); env names validated in Phase 2 (LIFE-08) |
| V6 Cryptography | no | No TLS/crypto in Phase 1 (SEC-02 lands Phase 2) |
| V7 Security Logging | partial | All diagnostics → stderr; stdout reserved (contract) |
| V8 Data Protection | yes | Atomic writes (temp+fsync+rename) protect state integrity; D-13 never destroys corrupt state |

### Known Threat Patterns for {stack}

| Pattern | STRIDE | Standard Mitigation |
|---------|--------|---------------------|
| Wrong-daemon operations (host ops routed into active dind env) | Spoofing / Tampering | SEC-03: single pinned host client `client.New(client.WithHost("unix:///var/run/docker.sock"))`; never `FromEnv`/`dockerCLI.Client()`; code-review grep gate |
| Shell injection via env/dir names in exec | Tampering / RCE | `exec.Command` with args slice; no `sh -c`; names never interpolated into shell strings (Anti-Pattern 3) |
| Plugin binary tampering in `~/.docker/cli-plugins/` | Tampering | Install via `install -m 755` (user-owned dir, 0755); `make install` overwrite (D-16); document dir ownership as the trust boundary (standard Docker CLI contract) |
| stdout injection breaking scripts/metadata contract | Repudiation (functional) | Logs → stderr only; metadata subcommand framework-owned; JSON output via encoder |
| Registry state corruption (concurrent/partial writes) | Tampering (data) | Atomic temp+rename+fsync; flock helper scaffolded (D-05); corrupt file → `partial`, never auto-rewrite (D-13) |

## Sources

### Primary (HIGH confidence — read/executed this session)
- `github.com/docker/cli@v29.7.2+incompatible` module source (Go proxy download): `cli-plugins/plugin/plugin.go` (Run:88, RunPlugin:33, metadata subcommand:182-224, RunningStandalone:227), `cli-plugins/metadata/metadata.go` (ReexecEnvvar:21, Metadata struct:25-38), `cli/config/configfile/file.go` (ConfigFile:52, CurrentContext:73), `cli/config/config.go` (EnvOverrideConfigDir:24, Dir:77)
- `github.com/moby/moby/client@v0.5.1` module source: `client.go` (NewClientWithOpts deprecated:171, New:191, default negotiation doc:184-188, MaxAPIVersion "1.55":112, MinAPIVersion "1.40":116), `client_options.go` (FromEnv:90, WithHost:118, WithAPIVersionNegotiation no-op:391), `version.go` (ServerVersion:56), `container_list.go` (Options/Result:13-60), `container_inspect.go` (ContainerInspect:30), `container_exec.go` (ExecCreateOptions:14, ExecStart:75, ExecAttach:105, ExecInspectResult:162-185), `filters.go` (Filters map:17)
- `github.com/moby/moby/api@v1.55.0` module source: `types/container/container.go` (State:75-84, Summary:92-111, InspectResponse:117), `pkg/stdcopy/stdcopy.go` (StdCopy:50)
- `github.com/gofrs/flock@v0.13.0` + `github.com/docker/go-units@v0.5.0` source (API verified)
- **Live probes on Docker 29.7.2 / daemon 29.7.2 (API 1.55, min 1.40):** probe plugin build+install → `docker help` lists `dcontext*`, `docker info` Plugins section clean, metadata JSON pure, `DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND=docker`; pinned client ServerVersion + name-filter ContainerList + Ping; `docker context ls --format json` field shape
- Go proxy registry: `go list -m -versions` for docker/cli, moby/moby/client, cobra, gofrs/flock

### Secondary (MEDIUM confidence)
- `.planning/research/{SUMMARY,STACK,ARCHITECTURE,PITFALLS}.md` — milestone research (cross-verified against primary sources above where overlapping; CVE-2026-32288 Go floor, moby#52404 deprecation, moby#46890 bounded negotiation rationale, docker/cli#1534 plugin design)
- docs.docker.com SDK/plugin documentation (per milestone research)

### Tertiary (LOW confidence)
- du output format in dind images (busybox vs GNU) — assumption A5, parser tolerant

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH — versions + APIs verified from module source and live probes this session
- Architecture: HIGH — contract and SDK behaviors verified; only discretionary formats (A1/A2/A7) and du parsing (A5) unproven live
- Pitfalls: MEDIUM-HIGH — most grounded in verified source behavior; operational ones (du, negotiation timing) from milestone research

**Research date:** 2026-08-13
**Valid until:** 2026-09-12 (30 days; moby client API is moving — re-verify if bumping beyond v0.5.x)

