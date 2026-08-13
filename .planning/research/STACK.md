# Stack Research

**Domain:** Docker CLI plugin (Go) managing isolated docker-in-docker environments via native docker contexts
**Researched:** 2026-08-13
**Confidence:** MEDIUM (core decisions cross-verified against docker/cli source, pkg.go.dev, docs.docker.com, docker-library docs)

## Recommended Stack

### Core Technologies

| Technology | Version | Purpose | Why Recommended |
|------------|---------|---------|-----------------|
| Go | 1.24+ (verify exact floor at phase start) | Language | Docker CLI plugins must be standalone executables; Docker itself is Go. moby/moby client docs require "a recent version of Go" — check `go.mod` of moby/client at pin time |
| github.com/docker/cli — `cli-plugins/plugin`, `cli-plugins/metadata`, `cli/command`, `cli/config` | v29.7.2+incompatible (floor: v27.x) | Plugin framework + DockerCli | `plugin.Run()` is the sanctioned entrypoint: auto-adds the hidden `docker-cli-plugin-metadata` subcommand, handles global flag passthrough (`-D`, `--context`, `--config`), provides a `command.Cli` (config file access, client, stdio) and sets `DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND` for re-exec. 305 plugins import it. Module has no root go.mod → `+incompatible` tags |
| github.com/moby/moby/client | v0.5.1 (Jul 2026) | Docker Engine API SDK | Canonical module after the docker/docker → moby/moby split (own go.mod, docs.docker.com now says `go get github.com/moby/moby/client`). New API: `client.New(client.FromEnv)` with API-version negotiation **enabled by default** — correct behavior against host daemons of any version. Typed container/image/daemon ops; docker CLI itself uses this package. Old path `github.com/docker/docker/client` still resolves but is legacy |
| github.com/spf13/cobra | v1.9.x | Command tree | Required: `plugin.Run` signature is `func(command.Cli) *cobra.Command`. Same framework as docker CLI → help/completion behavior consistent. stdlib `flag` cannot plug into the plugin framework |
| github.com/klauspost/compress/zstd | v1.19.2 (Aug 2026) | tar.zstd export/import | De-facto standard pure-Go zstd (2,565 importers, fuzzed, STABLE). Streaming `zstd.NewWriter`/`NewReader` wrap `io.Writer`/`io.Reader` — plugs directly under `archive/tar`. No cgo → fully static binary. Output is standard zstd, interops with `zstd` CLI |

### Supporting Libraries

| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| archive/tar (stdlib) | stdlib | Export/import tarball streaming | Always — pipe `tar.NewWriter` into `zstd.NewWriter` (export) and reverse (import) |
| Re-exec of original docker CLI (`DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND` env) | n/a | `docker context create/use/remove` | Always — context management is **CLI-side only, not in the Engine API**. The env var is Docker's official mechanism for plugins to re-invoke the CLI that launched them (same version → guaranteed parity). Fallback to `docker` on PATH only if env unset (standalone run) |
| os/exec, os, path/filepath, encoding/json (stdlib) | stdlib | Exec plumbing, `~/.dcontext` paths, config.json reading | Always |
| docker/go-sdk/context | WIP (no stable tag) | Pure-Go context ops: `New(name, WithHost, WithDescription, AsCurrent)`, `Delete`, `List`, `Current`, `DockerHostFromContext` | **Only as a future refactor** — repo self-declares Work-in-Progress pre-v1.0.0 ("API may change"). Do not put the activate/deactivate path on it |

### Development Tools

| Tool | Purpose | Notes |
|------|---------|-------|
| Go toolchain 1.24+ | Build | `go build -o docker-dcontext ./cmd/dcontext` — no build tags, no special format; plain static binary |
| Makefile | build / install / test | `install -m 755 docker-dcontext ~/.docker/cli-plugins/` |
| zstd CLI (`zstd -t` / `zstd -d`) | Verify exported archives | Cheap interop check in tests: compress with Go, decompress with reference CLI |
| go vet + gofmt | Quality | stdlib-level; no extra linters needed at this size |

## Installation

```bash
# Core
go get github.com/docker/cli@v29.7.2+incompatible        # cli-plugins/plugin, cli-plugins/metadata, cli/config
go get github.com/moby/moby/client@v0.5.1                # Engine API SDK
go get github.com/spf13/cobra@latest                    # command tree (required by plugin.Run)
go get github.com/klauspost/compress@v1.19.2            # zstd for export/import

# Build + install as CLI plugin
CGO_ENABLED=0 go build -trimpath -o docker-dcontext ./cmd/dcontext
install -m 755 docker-dcontext ~/.docker/cli-plugins/
# verify: docker dcontext --help   (metadata subcommand auto-registered by plugin.Run)
```

## Alternatives Considered

| Recommended | Alternative | When to Use Alternative |
|-------------|-------------|-------------------------|
| moby SDK for engine ops (container create/inspect, image pull, ServerVersion) | Exec `docker` CLI for engine ops | Never — SDK is typed, version-negotiated, and the CLI itself is a thin wrapper over it; exec adds parsing + version-coupling for nothing. Keep exec only for `docker context *` (no API exists) |
| Re-exec original CLI (`DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND`) for context ops | docker/go-sdk/context package | When go-sdk reaches v1.0.0 stable — pure-Go, no subprocess. Re-evaluate at a later milestone; not now |
| klauspost/compress zstd (pure Go) | DataDog/zstd (cgo wrapper) | If CPU-bound export of huge environments becomes the bottleneck and cgo is acceptable — it costs static-binary purity |
| cobra | stdlib `flag` | If abandoning the plugin framework entirely — not viable: `plugin.Run` mandates cobra |
| github.com/docker/docker/client (legacy import path) | github.com/moby/moby/client | Never for new code — legacy path is frozen; new features land in moby module |

## What NOT to Use

| Avoid | Why | Use Instead |
|-------|-----|-------------|
| docker/cli internal packages `cli/command/context`, `cli/context/store` | Internal, unstable API; pulls a massive dependency tree (whole docker CLI command layer) into the plugin binary | Re-exec original CLI for `docker context create/use/remove` |
| Manual writes to `~/.docker/contexts/meta/<sha256>/meta.json` | Undocumented storage format; silently breaks across CLI versions — exactly the "never break daemon pointer" failure mode of this project | `docker context` commands via re-exec |
| docker/go-sdk on the activate/deactivate critical path | WIP, API unstable, pre-v1.0.0 — context switching is the core value, cannot ride a moving API | Re-exec; revisit after go-sdk v1.0.0 |
| DataDog/zstd | Requires cgo — kills static-binary simplicity | klauspost/compress (pure Go) |
| Exec `docker` resolved from PATH when `DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND` is set | PATH lookup may find a different CLI version than the one running the plugin → context store version mismatch | Always honor `DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND` first |
| gzip/tar.gz for export | Requirement is tar.zstd; gzip is ~30% worse ratio and no faster at default levels | klauspost zstd |

## Stack Patterns by Variant

**If exact `docker:<X.Y.Z>-dind` tag doesn't exist for the host daemon version (e.g. host is newer than latest published image):**
- Fall back `docker:<X.Y.Z>-dind` → `docker:<X.Y>-dind` → `docker:<X>-dind` → abort with clear error
- Because docker-library publishes `<full>`, `<major.minor>`, `<major>` tag families per release; a missing full-patch tag is the only realistic gap (image publish lags daemon releases)

**If plugin must manage the host daemon while a dcontext environment is currently active (e.g. `list`/`remove` of other envs):**
- Build the management client explicitly: `client.New(client.WithHost("unix:///var/run/docker.sock"))` — do NOT use `dockerCLI.Client()`, which follows the currently-selected context and would silently target the dind daemon
- This is the central integration trap of the plugin; see PITFALLS/ARCHITECTURE research

**If user invokes plugin standalone (`docker-dcontext ...` directly, not via `docker`):**
- `plugin.RunningStandalone()` → exec `docker` from PATH instead of `DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND`

## Version Compatibility

| Package | Compatible With | Notes |
|---------|-----------------|-------|
| moby/moby/client v0.5.1 | Docker daemons 27+ | API negotiation default → speaks whatever API level the daemon supports; client-vs-server version skew handled automatically |
| docker/cli v29.7.2+incompatible | Docker CLI 27+ (binary) | Plugin framework stable since 19.03; building against newer cli module is fine — plugin framework is version-independent at runtime |
| Metadata SchemaVersion "0.1.0" | Docker CLI 19.03 → current | **No "plugin metadata v2" exists.** CLI <28.4.1 hard-rejects anything but `"0.1.0"`; CLI 28.4.1+ additionally accepts 0.x/1.x with major <2. Stay on `"0.1.0"` for maximum compatibility — nothing in the project needs a schema bump |
| klauspost zstd v1.19.2 output | zstd CLI / libzstd (any recent) | Standard zstd frame format; no dictionary use → universal interop |
| ServerVersion().Version (e.g. "27.5.1") | docker:dind tags | Use `ServerVersion` result, **never `Ping().APIVersion`** (that's the API level like "1.47", not the daemon version) |
| dind + host daemon pairing | Same-engine guarantee | dind runs the same dockerd version as host → client/demone coherence inside the environment; images `docker:<X.Y.Z>-dind` maintained for all supported lines (27.x → 29.x confirmed Aug 2026) |
| CGO_ENABLED=0 static build | Any Linux distro | All deps (moby client, docker/cli framework, cobra, klauspost) are pure Go — no cgo needed |

## Integration Points (for the roadmap)

1. **Entrypoint:** `main()` → `plugin.Run(func(dockerCLI command.Cli) *cobra.Command {...}, metadata.Metadata{SchemaVersion: "0.1.0", Vendor: "...", Version: "...", ShortDescription: "..."})`. Framework adds the required hidden metadata subcommand automatically.
2. **Env-var guard (activate):** check `DOCKER_HOST` and `DOCKER_CONTEXT` from `os.Getenv` before switching; both override the context → block with clear error (project decision).
3. **Previous-context tracking (deactivate):** read `dockerCLI.ConfigFile().CurrentContext` before `docker context use dcontext-<name>`; restore that value, not hard-coded `default`.
4. **Context ops:** re-exec via `os.Exec`-style `exec.Command(os.Getenv(metadata.ReexecEnvvar), "context", "create", ...)` with stdio passthrough; check exit codes only (commands are silent on success).
5. **Host-daemon ops:** `client.New(client.FromEnv)` when env is not a dcontext env; pinned `client.WithHost("unix:///var/run/docker.sock")` for management commands that must run while a dcontext env is active.
6. **Daemon version for dind pairing:** `ServerVersion(ctx, client.ServerVersionOptions{})` → `.Version` → tag chain `docker:<v>-dind`.
7. **Export:** stop dind → `tar.NewWriter(zstd.NewWriter(outFile))` walking `~/.dcontext/environments/<name>/` → restart on activate. Import is the reverse. `zstd.Encoder.Close()` must be called to finalize the frame.
8. **dind container config:** `client.ContainerCreateOptions` with `HostConfig{Privileged: true, NetworkMode: "host", Binds: [<dir>:/var/lib/docker]}`; run with `DOCKER_TLS_CERTDIR` empty/unset so dockerd listens on `tcp://localhost:2375` (context endpoint `host=tcp://localhost:2375`).

## Sources

- docker/cli source `cli-plugins/metadata/metadata.go`, `cli-plugins/plugin/plugin.go`, `cli-plugins/manager/{manager,plugin}.go` (v29.5.3, master) — metadata schema, discovery order, plugin-name regex, SchemaVersion validation rules, ReexecEnvvar, framework behavior. HIGH confidence (primary source)
- pkg.go.dev/github.com/docker/cli@v29.7.2+incompatible/cli-plugins/plugin — module versioning (`+incompatible`), `plugin.Run` API. HIGH
- docs.docker.com/reference/api/engine/sdk/ + sdk/examples — canonical Go SDK usage, module path change to `github.com/moby/moby/client`, ImagePull draining, API negotiation. HIGH
- pkg.go.dev/github.com/moby/moby/client v0.5.1 — new `client.New`, option-struct API surface, `ServerVersion`/`Ping`, `WithHost`. HIGH
- pkg.go.dev/github.com/klauspost/compress@v1.19.2/zstd — streaming API, levels, concurrency, stability status. HIGH
- github.com/docker/go-sdk README + context/README — WIP status, context package API (New/WithHost/AsCurrent/Delete/Current). MEDIUM (self-declared unstable)
- github.com/docker-library/docs docker/README.md + hub.docker.com/_/docker — dind tag families, current versions (29.7.1-dind), `docker:<X>-dind` pattern. HIGH
- github.com/docker-library/docker/issues/520 — Dec 2024 manifest incident on dind/latest tags → version pinning rationale. MEDIUM
- github.com/docker/cli/issues/1534 — plugin design doc: discovery rules, validation tests, global flag passthrough. HIGH

---
*Stack research for: dcontext — Docker CLI plugin with dind environments via native docker contexts*
*Researched: 2026-08-13*
