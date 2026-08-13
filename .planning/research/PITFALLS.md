# Pitfalls Research

**Domain:** Docker CLI plugin (Go) managing isolated docker-in-docker environments via native `docker context` — dind containers, bind-mount persistence, tar.zstd export/import, daemon version pairing
**Researched:** 2026-08-13
**Confidence:** MEDIUM (web sources; key claims cross-checked across GitLab incident reports, docker/cli + moby issues, LXD/Incus post-mortems, Docker official docs)

## Critical Pitfalls

### Pitfall 1: `DOCKER_HOST` / `DOCKER_CONTEXT` silently defeat activation

**What goes wrong:**
`activate` runs `docker context use dcontext-<name>` successfully, but every subsequent `docker` command still talks to the *old* daemon. The environment appears broken ("activate did nothing") and users end up running commands against the wrong daemon — possibly the host — believing they are inside the isolated environment. Conversely `deactivate` restores `default` but the shell keeps using a remote DOCKER_HOST. Precedence is: `DOCKER_HOST` > `--host` > `DOCKER_CONTEXT` > `--context` > `currentContext` in `~/.docker/config.json`.

**Why it happens:**
The plugin process inherits the user's environment, and the Docker CLI resolves the active connection from env vars *before* looking at the context stored in config.json. `docker context use` only edits config.json — it cannot override env vars. `docker version`/`docker info` display a "Context:" line but give no hint *why* that context is active (docker/cli#6151, open since 2025), so users misdiagnose. The plugin's own subprocess calls (`docker context inspect`, etc.) are equally affected.

**How to avoid:**
- At the top of `activate`/`deactivate` (and every command that switches or inspects contexts), check `os.Getenv("DOCKER_HOST")`, `DOCKER_CONTEXT`, `DOCKER_CERT_PATH`, `DOCKER_TLS_VERIFY`, `DOCKER_API_VERSION`; if any is set, refuse with a clear error listing the offending variable and the fix (`unset DOCKER_HOST`). This is already a project requirement — make it a shared preflight helper, not per-command copy-paste.
- The preflight must run *after* argument parsing but *before* any mutation (no partial state).
- Show effective resolution in `list`/`status`: run `docker context show` and compare with the expected env context; surface a warning when they diverge (e.g. user exported DOCKER_CONTEXT=other after activation).

**Warning signs:**
`docker context show` disagrees with the `*` marker in `docker context ls`; `env | grep -i docker` non-empty; `docker version` shows "Context: default" while config.json has `currentContext: dcontext-x`.

**Phase to address:**
create/activate phase — preflight guard is the very first user-facing behavior; covered by UAT "activate blocks when env vars set".

---

### Pitfall 2: Plugin talks to the *wrong daemon* because "current context" changed under it

**What goes wrong:**
Every host-level operation (create container, stop container, remove container, `docker info` for version detection, `list` status, export stop) is implemented as `docker …` or SDK calls resolved through the *current context*. When a dcontext environment is already active, the plugin quietly operates on the dind daemon instead of the host daemon: `create` launches the new dind *inside the current environment*, `remove` deletes from the wrong daemon, `docker info` returns the dind's version so version pairing picks the wrong image tag. Catastrophic but silent.

**Why it happens:**
The plugin inherits the CLI config and env — "just use docker" is the path of least resistance, and it works correctly only while the default context is active (which is exactly when tests run).

**How to avoid:**
- Define ONE explicit host client for all host-level operations: `client.NewClientWithOpts(client.WithHost("unix:///var/run/docker.sock"), client.WithAPIVersionNegotiation())` (or a pinned version list — see Pitfall 9), never `client.FromEnv`.
- Same discipline when shelling out: invoke `docker --context default …` explicitly (note: `default` context resolves through env too, so for subprocess calls export `DOCKER_HOST=unix:///var/run/docker.sock` or pass `--host`).
- Only daemon-facing commands that must hit the *environment* (readiness check, `docker info` on the env) use the env's endpoint, and they resolve it from the env's *stored* endpoint (context inspect), never from ambient state.
- `activate`-targeted operations are the only ones allowed to use `docker context use`.

**Warning signs:**
`create` works while an env is active (should be blocked or host-pinned); `list` shows sizes via `du` instead of daemon query; export starts tarring while the env daemon is still running.

**Phase to address:**
create phase — build the host-client abstraction first and use it everywhere; integration test: run `dcontext create b` while `a` is active and verify container lands on host daemon.

---

### Pitfall 3: dind storage driver surprises — vfs fallback, overlay2 refusal, containerd snapshotter (29+)

**What goes wrong:**
- The dind daemon falls back to the `vfs` storage driver (extremely slow, every layer fully copied — 10x+ disk usage) or refuses to start entirely with `driver not supported`.
- Behavior differs between hosts for the *same* environment data dir: on one host overlay2 works, on another (e.g. xfs without `ftype=1`, or certain backing stores) it silently degrades.
- Docker 29+ dind images have moved to the containerd snapshotter (`docker info` shows "Storage Driver: overlayfs, driver-type: io.containerd.snapshotter.v1") — the on-disk layout under `/var/lib/docker` is completely different from classic overlay2. An export produced by an overlay2-era environment will not restore into a 29+ dind (and vice versa), and existing data dirs may fail to start on a newer dind image.

**Why it happens:**
`docker:dind` historically defaulted to `--storage-driver vfs` to avoid devicemapper; auto-selection inside a container depends on kernel modules (overlay) being present and on the backing filesystem of the bind-mounted `/var/lib/docker`, which is the *host's* filesystem — not the container's. `DOCKER_DRIVER=overlay2` forces the issue but dockerd aborts if overlay is unavailable. Engine majors silently change the storage layer (29.0 snapshotter), and tag updates are not backward compatible with data layout.

**How to avoid:**
- After `create`, verify the env's actual driver: `docker --context dcontext-x info --format '{{.Driver}}'` (and, on 29+, the snapshotter field). Warn the user loudly when `vfs` (performance) or when the driver changed since creation (compatibility).
- Do not force `DOCKER_DRIVER` unconditionally; let dind auto-select, and only recommend overlay2 to users with compatible hosts. If forcing, fall back to unforced on startup failure.
- Record the engine version + storage driver in the environment's state file at creation; check it at `activate`/`start` and warn on mismatch (data may be incompatible with the newer image).
- Version pairing (dind tag == host daemon version) protects against this *within one host*, but export/import across hosts/machines still crosses driver boundaries — see Pitfall 4.
- Consider `--restart` semantics: if the dind container starts with a data dir from a different engine major, refuse with a clear message rather than letting dockerd half-initialize.

**Warning signs:**
`create` succeeds but `docker info` on the env shows `Storage Driver: vfs`; env dir `du` grows much faster than expected; after pulling a dind image with a newer major, `activate` fails with daemon startup errors; `docker info` shows "driver-type: io.containerd.snapshotter.v1" (new layout — data dirs from overlay2 era are suspect).

**Phase to address:**
create + version-pairing phase (driver check and state recording); export/import phase (driver compatibility banner).

---

### Pitfall 4: Export/import of a *live, root-owned, driver-specific* `/var/lib/docker`

**What goes wrong:**
Multiple failure modes compound here:
1. **Inconsistent archive**: tarring the data dir while the dind daemon (or nested containers) is writing produces half-written files; restore yields a corrupt environment that fails to start or loses images.
2. **Lost metadata**: `/var/lib/docker` relies on xattrs (`trusted.overlay.*`) and ACLs. Plain `tar` (or busybox tar) drops them; restoring without them breaks overlay layers (LXD move post-mortem: `lsetxattr: Operation not permitted` on `trusted.overlay.origin`). GNU tar needs `--xattrs --xattrs-include='*' --acls`.
3. **Root-owned files**: dind runs as root, so the data dir is full of root-owned files — the plugin's user cannot `chown`, and on some setups cannot even read (0700 dirs) to compute `list` sizes.
4. **Non-portable across engine versions/drivers**: a `/var/lib/docker` backup is only restorable into the *same engine major and storage driver* (documented failure: restore after engine upgrade showed empty `docker ps`; 29.x snapshotter layout is a hard break).
5. **Tar-slip / resource exhaustion on import**: a crafted archive can write outside the target dir (path traversal via `..`, absolute paths, symlink escapes — CVE-2025-3445 in mholt/archiver; CVE-2026-7774 Python tarfile symlink bypass; Go stdlib `archive/tar` CVE-2026-32288 unbounded allocation in old GNU sparse maps, fixed in Go ≥1.25.9/1.26.2). Import of an untrusted tar is arbitrary file write.
6. **zstd/tar external binaries**: relying on host `tar`/`zstd` binaries — busybox tar (alpine hosts) drops metadata; `zstd` often not installed; version differences break flags.

**Why it happens:**
"Just tar the directory" is the obvious implementation; each hidden requirement (stop the daemon, preserve xattrs, pin engine/driver, validate entries, stream compression) only surfaces in production.

**How to avoid:**
- **Stop the dind container before export** (graceful `docker stop -t 30`; dockerd flushes on SIGTERM — see Pitfall 7) and **do not restart it until the tar completes**; re-start on completion (unless exporting an inactive env).
- Do the whole pipeline **in Go**: `archive/tar` with explicit `xattr`+`ACL` headers (PAX records) + `github.com/klauspost/compress/zstd` streaming. No dependency on host `tar`/`zstd` binaries, no busybox-metadata loss. GNU-compatible PAX xattrs are what restore tools expect.
- On import: **validate every entry before writing** — reject absolute paths, `..` components, entries whose cleaned path escapes the target; reject symlink/hardlink targets that escape. Validate the whole archive into a temp dir first, or stream-extract with a strict path guard. Build with Go ≥ 1.25.9 (archive/tar sparse-map DoS fix).
- **Write to temp + atomic rename**: export → `<name>.tar.zstd.tmp` then rename; import → extract to `~/.dcontext/environments/<name>.import-tmp/`, verify, then swap dirs (stop container first, `rm` old, rename). Never extract directly into the live data dir.
- Record engine version + driver in the archive metadata (a small manifest header or filename suffix); on import, refuse or warn loudly if the current target dind major/driver differs from the archive's.
- Preserve ownership: keep tar entries as root-owned (uid/gid 0) — that is what dind expects; do NOT chown to the user on import.
- Size guard: stream, don't buffer; print progress; check free space before import (`statfs` on the env dir).

**Warning signs:**
Export runs while container `Running`; tarring with system `tar` (not Go); import accepts files from unknown sources without validation; `du -sh` on the env dir errors with permission denied; importing an export created on a different Docker major "succeeds" but `activate` then fails.

**Phase to address:**
export/import phase — this is the phase with the most failure modes; schedule a dedicated hardening pass (validation, atomicity, cross-version checks) inside it, plus a security review.

### Pitfall 5: dind startup race + TLS cert regeneration breaking the docker context

**What goes wrong:**
- `create` returns "success" (container running) but `activate` immediately fails with `Cannot connect to the Docker daemon at tcp://…` — the dind daemon is not yet up. Extremely common in CI (GitLab runner docs literally recommend `until docker info; do sleep 1; done`); dockerd startup takes 2–10s, sometimes more on cold caches, and there is no readiness contract from `docker run`.
- With TLS enabled (default on 19.03+), the dind entrypoint **generates certificates and sleeps ~16 seconds** (known v20 race) — every `activate` pays a 16s stall or fails outright if the plugin gives up earlier.
- **Cert regeneration**: certs live in `/certs` inside the container. If `/certs` is not persisted (bind mount), each container restart generates *new* certs — any docker context that stored the old CA/cert/key (via `docker context create --docker "host=tcp://…,ca=…,cert=…,key=…"`) now fails TLS verification forever. The context is permanently broken until recreated.

**Why it happens:**
`docker run -d` only guarantees the container started, not that dockerd inside is serving. TLS material is ephemeral by default. Contexts capture TLS paths at creation time and do not refresh them.

**How to avoid:**
- **Readiness loop with deadline** after `create`/`start`: poll `docker --context dcontext-x info` (or raw TCP dial to the endpoint) with backoff, e.g. 1s interval, 60–90s timeout; only then report success. Use the *stored* endpoint of the context, not ambient env.
- Decide TLS up front and be consistent:
  - **Option A (simple, localhost-only)**: `-e DOCKER_TLS_CERTDIR=""` and `dockerd -H tcp://127.0.0.1:2375` (override the entrypoint command; default binds 0.0.0.0). Context endpoint `tcp://127.0.0.1:2375`, no TLS material. Acceptable because dind runs on host network and is loopback-only — but see Pitfall 6 (port conflicts) and the security table (unauthenticated API).
  - **Option B (TLS)**: persist certs — bind mount `~/.dcontext/environments/<name>/certs` to `/certs` so certs survive restarts; then contexts stay valid. Costs: 16s startup sleep, cert path wiring, `DOCKER_CERT_PATH` handling in subprocess calls.
- Never recreate the context after creation unless the endpoint changed; treat a context as part of environment state, checked and repaired by `list`/`activate`.

**Warning signs:**
`activate` fails intermittently right after `create` (race); `docker context inspect` TLS paths point inside a container path (`/certs/…`); context error `tls: failed to verify certificate` after a host reboot restarts the dind container; `activate` always takes ~16s.

**Phase to address:**
create + activate phase — readiness loop is core `create`/`activate` behavior; TLS decision must be settled in the create phase (it changes the whole endpoint/cert plumbing), not left to hardening.

---

### Pitfall 6: Host network — port collisions, 0.0.0.0 exposure, iptables side effects

**What goes wrong:**
- Two environments cannot run simultaneously: the dind entrypoint binds `0.0.0.0:2375` (TLS off) or `0.0.0.0:2376` (TLS on) inside the host network namespace → second `create` fails with `port is already allocated` (or, worse, silently shares the port in some setups). `deactivate` stops the container, so the window is real: activate env B while env A is stopped works, but any overlap breaks.
- With host networking, the daemon is exposed on the *host's* real interfaces: `0.0.0.0:2375` without TLS is an unauthenticated remote-root API on the LAN. On hosts where the user has docker-in-docker on a bridged network by default, this is the difference between container-internal and LAN-reachable.
- Privileged dind with host networking manipulates **the host's iptables** (docker's firewall rules get applied to the host netns) — rules leak, conflicts with the host daemon's own rules, and can break host networking or the host daemon's connectivity.

**Why it happens:**
"Rete host" is a project constraint (needed so the dind daemon is reachable at 127.0.0.1 without port mapping), but the dind image defaults are written for isolated/bridged setups.

**How to avoid:**
- Bind explicitly to loopback: pass a custom command to the container, e.g. `dockerd --host unix:///var/run/docker.sock --host tcp://127.0.0.1:2375` (+ `--tls=false` if Option A), instead of the entrypoint defaults. Loopback only = no LAN exposure.
- **Per-environment port**: allocate a unique port per environment (e.g. base 2375 + increment, or a random free port found via `net.Listen("tcp", "127.0.0.1:0")`), store it in the environment state and in the context endpoint. Prevents collisions and allows two environments to run concurrently (aligns with the project decision that `deactivate` stops the container — but do not *rely* on stop: verify the port is free at create anyway).
- Document the iptables behavior; do not run the plugin on hosts where the host daemon uses `iptables`-managed port publishing to the same interfaces without telling the user (at minimum warn at `create` if the host daemon exists — it always does).
- Keep the host socket *out* of the container (no `/var/run/docker.sock` mount — project already uses TCP only; this also avoids a privileged container with host-socket access, which is root-on-host).

**Warning signs:**
`create` fails with `Error response from daemon: Ports are not available`; `ss -tlnp | grep 237[56]` shows multiple listeners; env daemon reachable from another machine on the LAN (test with `curl http://<host-ip>:2375/version`); host `iptables -L` gains docker chains while env is active.

**Phase to address:**
create phase (port allocation + loopback binding are create-time decisions); a port-collision UAT belongs in the activate/deactivate phase tests.

---

### Pitfall 7: Root-owned bind-mount data — cleanup, `du`, and SELinux

**What goes wrong:**
- `remove` fails partway with `Permission denied` while deleting the data dir: the dind daemon (root) created nested dirs/files with root ownership (often mode 0700, e.g. `/var/lib/docker` internals). `rm -rf` requires traverse permission through each dir — the user lacks it → partial deletion, orphaned context, unrecoverable half-state.
- `list` size computation via host-side `du` fails or undercounts the same root-owned tree.
- On SELinux-enforcing hosts (Fedora/RHEL), bind mounts into a privileged container are denied by default (`Permission denied` on every daemon write) unless the mount is relabeled (`:z` / `:Z`) — but `:z` relabels the *user's* `~/.dcontext` dirs (side effects on their other data) and `:Z` breaks sharing.

**Why it happens:**
Bind mounts do no uid remapping: root-inside = root-on-host. The plugin runs as the user, and Docker CLI plugins cannot self-escalate.

**How to avoid:**
- **Never `rm -rf` as the user.** Delete the data dir through a helper: `docker run --rm -v ~/.dcontext/environments/<name>:/data alpine rm -rf /data/...` (root in container can delete root-owned files) — or require sudo for removal and document it. Verify the dir is gone after; on failure, leave the env in a marked "partial" state (never a half-removed context without the dir).
- Remove order: **context first or dir first but state-marked** — after `docker context rm`, an orphaned dir is visible via `list` as "incomplete"; after dir deletion, an orphaned context is visible via `docker context ls`. Prefer: stop container → `docker context rm` → remove dir (helper) → remove state file, with each step recorded so a crash mid-remove can be resumed (`dcontext remove --resume` or idempotent remove).
- Compute sizes via the dind daemon instead of host `du`: `docker --context dcontext-x system df` (needs env running) or `du` inside the container via `docker exec` (needs container; stopped env → cache last-known size in state file).
- SELinux: detect (`getenforce`), and document/require `:z`-relabeled mounts at create time (choose once, persist in state) — do not silently relabel the user's home tree on every start.

**Warning signs:**
`remove` prints `Permission denied` midway; `list` shows `?` sizes; env works on Ubuntu but fails on Fedora with EPERM on mounts; after failed remove, `docker context ls` lists a context whose container and dir are gone.

**Phase to address:**
remove + list phase — delete-through-helper and size-via-daemon are core to those commands; SELinux decision belongs to create phase.

---

### Pitfall 8: Stale/orphaned state and "previous context" corruption on deactivate

**What goes wrong:**
- Orphans: container deleted manually (or via `docker rm`) but context+dir remain → `activate` fails on missing container; context removed but container still runs → daemon listening, no way to reach it; dir deleted but context+container remain → container restarts into a fresh empty `/var/lib/docker`, silently losing "persistent" data.
- `deactivate` restores the *wrong* previous context: it reads "the context before dcontext-x" from config.json *at deactivate time* — but the user may have run `docker context use other` in between → deactivate clobbers their choice, or the config was written by a concurrent tool (config.json has no locking; concurrent writers lose updates).
- `remove` while the env is the active context: `docker context rm` refuses ("context is in use") or, if forced, leaves `currentContext` pointing at a deleted context → every docker command errors.

**Why it happens:**
No GC in docker for contexts; state is spread over three stores (container, config.json, filesystem dir) with no transactional relationship; plugins get no hook for "user changed context in another terminal".

**How to avoid:**
- **Persist authoritative state in `~/.dcontext/environments/<name>/state.json`**: container name/id, context name, endpoint, port, engine version, driver, previous-context name (captured at *activate* time), sizes, timestamps. Derive nothing from config.json except "is this env the current context?" (read-only, for `list`/`status`).
- `deactivate`: restore the context recorded at activation (fall back to `default` if it no longer exists), then `docker context use` it; verify with `docker context show`.
- **Idempotent repair in `list`/`activate`**: diff the three stores (container exists? context exists? dir exists? state exists?) and report "incomplete" states with a suggested fix (`activate --repair`, `remove --cleanup`) instead of crashing.
- `remove` blocks when env is active (project decision) — additionally block when *any* dcontext env is active? No: only the target env matters; but warn when removing an env whose context is the current one in another shell (can't detect — document).
- Config.json race: use `docker context use` (the CLI's own write path) rather than editing config.json directly; never hold it open or read-modify-write it yourself. Accept the small race window between the CLI's own commands (same as two terminals running `docker context use` simultaneously — known, rare, low impact).

**Warning signs:**
`docker context ls` shows `dcontext-x` but `docker ps -a` doesn't (or vice versa); `activate` errors `No such container`; `docker context show` returns a deleted context name; `remove` leaves a lingering dir/context after "success".

**Phase to address:**
activate/deactivate + remove/list phase — state file is the backbone; introduce it in create and validate repair logic in list.

### Pitfall 9: Version pairing — missing dind tags, breaking majors, and the Go SDK deprecation trap

**What goes wrong:**
- `docker:dind-<hostver>` tag doesn't exist (host on `20.10.x` → `docker:20.10.x-dind` exists for most, but: RC/rcN versions have no dind tags; very old versions get pruned from Docker Hub; `-dind` suffixes vary: `-dind`, `-dind-alpine3.x`, `-dind-rootless`). `create` fails with `manifest unknown` — and auto-fallback to `latest` silently breaks the pairing guarantee.
- **Major-version breaks**: Docker 29.0 dropped API ≤1.43 and switched storage to the containerd snapshotter (GitLab production incident: floating `:dind` tags broke pipelines overnight; fix = pin). Host upgrade 28→29 re-pairs environments to 29 images → existing data dirs (overlay2 layout) may not start (Pitfall 3). The *client* (host CLI/SDK) and *daemon* (dind) pair is the project's core promise, but "same major" is not the same as "same data layout".
- **Go SDK landmine**: `github.com/docker/docker` (client+api) is **deprecated as of Docker v29** (moby/moby discussion #52404, 2026) — it will no longer be updated; the new modules are `github.com/moby/moby/client` and `github.com/moby/moby/api`, with breaking API changes in v29 (option structs, renamed methods, negotiation changes). A plugin written against the old module pins itself to old daemon support and gets no updates; blindly migrating to the v29 SDK breaks older-daemon compatibility and has no `WithAPIVersionNegotiation` equivalent.
- Client-server API skew: the plugin's SDK defaults to its *own* latest API version; against an older dind (host 20.x) it fails with `client version 1.4x is too new` unless negotiation is enabled.

**Why it happens:**
"Pin to host version" sounds trivial but tag space is irregular and versions move; SDK ecosystem churn is a moving target that a greenfield project must pick once, correctly.

**How to avoid:**
- Detect host daemon version via explicit host client (`ServerVersion`), normalize (strip `-ce`, `-ee`, `~` suffixes; for RC suffixes refuse with a clear message), then **verify the tag exists** before `create`: `docker manifest inspect docker:dind-<ver>` (or registry API). If missing, fall back to the latest *patch* for that major (try `docker:dind-<major>.<minor>` then `docker:dind-<major>`) — and record what was actually pulled in state.json so `list` shows the true version.
- Pin behaviorally: never use `docker:dind`/`docker:dind-latest` tags. Store the resolved digest in state.json.
- **SDK decision**: pin the SDK to the *oldest daemon version you promise to support* (host 20.10 ⇒ moby client module line supporting API 1.41+, or the last `github.com/docker/docker` release if v29 support isn't needed). Enable API negotiation with a **bounded version list** (per moby #46890 guidance: unbounded auto-negotiation is a footgun; prefer explicit supported range, e.g. negotiate within [1.41, 1.51]). Revisit at every milestone; do not float to `@latest`.
- UAT matrix: at least host 20.x (old dind) and 28/29 (snapshotter) — the two data-layout eras.

**Warning signs:**
`docker manifest inspect docker:dind-20.10.23` fails; `create` pulls `docker:dind` (unpinned) per `docker images`; plugin `go.mod` pulls `github.com/docker/docker` at a v29-era pseudo-version; `client version is too new` errors when the host is old.

**Phase to address:**
create phase (tag resolution + manifest check) and a dedicated version-pairing milestone task; SDK choice is a Phase 1 (scaffold) decision with ripple effects.

---

### Pitfall 10: Plugin packaging — metadata contract, stdout pollution, shadowed binaries

**What goes wrong:**
- Plugin invisible: `docker help` doesn't list `dcontext`, `docker dcontext` errors `docker: 'dcontext' is not a docker command.` — caused by: binary not named `docker-dcontext`, not in `~/.docker/cli-plugins/`, or **missing executable bit** (the single most common cause).
- Plugin listed but *invalid*: `docker-cli-plugin-metadata` subcommand outputs anything besides the JSON document (a `fmt.Println` debug line, a log line, a trailing newline is fine but extra text is not) → CLI shows "CLI plugin is invalid" and hides it from help.
- Metadata schema errors: `SchemaVersion` must be `"0.1.0"`, `Vendor` mandatory; a plugin without metadata is rejected; wrong `Name` in metadata vs binary name → confusion.
- stdout pollution of *normal* commands: `docker dcontext list` output parsed by scripts (`--format`) breaks if the plugin prints logs/diagnostics to stdout; docker CLI itself doesn't parse plugin command output, but *users' scripts* do, and `docker help dcontext`-style flows do parse plugin output (help text).
- Path shadowing: a broken `docker-dcontext` earlier in the CLI plugin search path shadows a good one elsewhere (higher-priority dirs win even when broken) — user "can't fix it by reinstalling".
- Name collision: plugin named `docker-dcontext` collides with nothing today, but a top-level `docker dcontext` must not collide with a future builtin; also the plugin must not try to register subcommands named like existing docker commands.

**Why it happens:**
The plugin contract (docker/cli plugin API v2) is strict and unforgiving, and the failure modes are all "silently not working".

**How to avoid:**
- Install step: `install -m 0755` explicitly, verify with `test -x`, and add a self-check: run the binary with `docker-cli-plugin-metadata` and assert the JSON parses before writing it to the plugins dir.
- Structure main() as: if `os.Args[1] == "docker-cli-plugin-metadata"` → print metadata JSON, return; all logging to stderr; all diagnostics to stderr; stdout reserved for command output.
- Provide `docker dcontext --help`, `--version` (docker help invokes plugin with `help`/`--help`); keep the vendor short (truncated at 12 chars in help listing).
- Test in CI: after install, run `docker help` and `docker info` and assert no "Invalid plugins" section; run `docker dcontext list --format json`.
- Note the plugin inherits `DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND` — use it when re-invoking docker (Pitfall 2) rather than assuming `docker` is on PATH.

**Warning signs:**
`docker dcontext` → "not a docker command"; `docker help` shows "Invalid plugins"; `docker info` prints a plugin warning; `ls -l ~/.docker/cli-plugins/docker-dcontext` shows mode 0644.

**Phase to address:**
Phase 1 (scaffold/install) — packaging contract is the first acceptance criterion; verify at milestone demo.

---

## Technical Debt Patterns

Shortcuts that seem reasonable but create long-term problems.

| Shortcut | Immediate Benefit | Long-term Cost | When Acceptable |
|----------|-------------------|----------------|-----------------|
| Shell out to `tar`/`zstd` binaries instead of Go stdlib+klauspost | Less code in MVP | Metadata loss on busybox hosts, missing `zstd`, flag drift across distros; export/import silently corrupts environments | Never for export/import (core promise) |
| Use ambient `DOCKER_HOST`/current context in plugin instead of pinned host client | Works in the happy path | Wrong-daemon bugs that corrupt data (Pitfall 2) and are impossible to repro | Never |
| Store previous-context in config.json or read it at deactivate time | No state file needed | Restores wrong context after user switches manually; config.json races (Pitfall 8) | Never — state file from activation time |
| Edit `~/.docker/config.json` directly (read-modify-write) | "One less exec" | Config schema evolution, concurrent-writer lost updates, breaks `currentContext` invariants | Never — always `docker context use` |
| `docker:dind` / `:latest` / unpinned tag | Create never fails on missing tag | Pairing promise broken; storage layout breaks on major bump (Pitfall 3/9) | Never |
| `rm -rf` of env dir as user, ignoring errors | Simpler remove | Partial deletion, orphaned contexts, unrecoverable state (Pitfall 7) | Only as a "best-effort cleanup" that reports failure clearly, never as the primary path |
| Force `DOCKER_DRIVER=overlay2` at create | Predictable driver | dockerd refuses to start on non-overlay hosts; no fallback (Pitfall 3) | Never unconditionally; auto-select with warning |
| TLS off + 0.0.0.0 bind "to keep it simple" | No cert plumbing | LAN-exposed unauthenticated root API (Pitfall 6/security table) | Only with explicit loopback bind (`127.0.0.1`) — i.e., never 0.0.0.0 |
| Fixed port 2375 for all environments | Simple context endpoints | Two envs can't run concurrently; collisions with host daemons (Pitfall 6) | MVP single-env demos only; schedule port allocation early |

## Integration Gotchas

Common mistakes when connecting to external services.

| Integration | Common Mistake | Correct Approach |
|-------------|----------------|------------------|
| Host daemon (all host-level ops) | Resolving via current context / env | Explicit client pinned to `unix:///var/run/docker.sock`, never `FromEnv` (Pitfall 2) |
| dind daemon (env ops) | Connecting with host certs / host context | Use env context's stored endpoint + TLS material from the env (persisted certs dir) |
| `docker context create` | Building endpoint string with wrong schema (`tcp://` vs `unix://`), missing TLS params | Build from state: `host=tcp://127.0.0.1:<port>` + ca/cert/key paths (TLS) or plain host (no-TLS); verify with `docker --context dcontext-x info` before reporting success |
| `docker context use` | Called while env vars override it (Pitfall 1) | Preflight env check first; verify with `docker context show` after |
| Docker Hub tag lookup | Assuming `docker:dind-<ver>` exists | `docker manifest inspect` before pull; fallback major→minor→patch; record resolved digest |
| dind entrypoint | Accepting default `0.0.0.0:2375/2376` bind | Override command: loopback bind + chosen TLS mode (Pitfall 6) |
| Host firewall / iptables | Ignoring that privileged dind in host netns manipulates host iptables | Warn at create on hosts with active host daemon; document; test host connectivity after env start |
| SELinux hosts | Bind mount without relabel → EPERM at runtime | Detect `getenforce`, apply `:z` at create (persist choice), document side effect on `~/.dcontext` |
| Concurrent terminals | Two dcontext commands or user `docker context use` racing on config.json | Delegate writes to `docker context use`; accept small known race; never hand-edit config.json |
| `du`/filesystem size APIs | Computing sizes as user on root-owned data | Query via env daemon (`system df`) or `docker exec du`; cache in state file |

## Performance Traps

Patterns that work at small scale but fail as usage grows.

| Trap | Symptoms | Prevention | When It Breaks |
|------|----------|------------|----------------|
| vfs storage driver in dind | `create`+first `pull` very slow; env dir grows to 5–10× image size | Driver check at create + warning; recommend overlay2-compatible hosts (Pitfall 3) | Immediately at first image pull on non-overlay hosts |
| Tarring env dir into memory (non-streaming export) | OOM / massive RAM on big envs; no progress feedback | Stream `archive/tar` → zstd writer to temp file; progress via file offset | Envs with >~2 GB images/volumes |
| `du -sh` on every `list` call | `list` takes seconds and fails on root-owned dirs | Cached sizes in state.json + daemon-side query when running | >3–4 envs, or any root-owned dir |
| Readiness poll with fixed small timeout | Intermittent "daemon not ready" on slow disks | 60–90s deadline with backoff; report "started but not ready" distinctly | Cold caches, first run after image pull |
| Import extracting directly into live env dir | Half-restored env on failure; cross-version corruption | Extract to sibling temp dir, verify, atomic swap (Pitfall 4) | Any interrupted import |
| Many environments × TLS cert regeneration | Contexts break after every host reboot (certs regenerated in container) | Persist certs via bind mount or use loopback no-TLS (Pitfall 5) | As soon as second env exists |

## Security Mistakes

Domain-specific security issues beyond general web security.

| Mistake | Risk | Prevention |
|---------|------|------------|
| dind daemon bound to `0.0.0.0` without TLS on host network | Unauthenticated remote root API on the LAN (anyone can `docker run` on the host netns — full host compromise via privileged containers) | Always bind `127.0.0.1`; if TLS used, generate/ persist certs and wire into context (Pitfall 6) |
| Unvalidated tar extraction on import (tar-slip) | Arbitrary file write outside env dir: overwrite `~/.ssh/authorized_keys`, `.bashrc`, etc. (CVE-2025-3445 family) | Strict path validation (reject `..`, absolute, symlink/hardlink escapes); extract-to-temp + verify; Go ≥1.25.9 for archive/tar sparse-map DoS fix (CVE-2026-32288) |
| Importing archives from untrusted sources silently | Malicious images/daemon config injected into a "trusted" env | Treat every import as untrusted input: validation + user confirmation with source attribution; sign/checksum exports (SHA-256 manifest) |
| Trusting env-var-free preflight only at activate | DOCKER_HOST set in a later shell silently redirects user's docker commands away from the env | Warn in `list`/`status` when `docker context show` ≠ expected env context; document |
| Removing active context / deleting dir of running container | Host daemon state corruption, orphaned privileged container with host-netns access | Block remove when active; stop container before dir removal; helper-container deletion (Pitfall 7/8) |
| Shelling out to `docker` with inherited env for host ops | Commands executed against attacker-influenced DOCKER_HOST (e.g. user runs plugin inside env context) | Always explicit `--context`/`--host`/pinned SDK client for host ops (Pitfall 2) |

## UX Pitfalls

Common user experience mistakes in this domain.

| Pitfall | User Impact | Better Approach |
|---------|-------------|-----------------|
| `activate` fails with raw "Cannot connect to the Docker daemon" | User can't tell whether env is broken, still starting, or port conflicted | Distinct messages: "still starting (waiting for daemon…)", "daemon failed to start (log: …)", "port <p> already in use by …" |
| Silent `DOCKER_HOST` override | User believes commands run in env; they run on host (data-destroying potential) | Block at activate + surface a warning banner in `list`/`status` (Pitfall 1) |
| `create` succeeding while daemon not ready | Immediate `activate` failure → "create is broken" | Readiness loop with progress output (Pitfall 5) |
| `remove` asking nothing, deleting everything | Irreversible loss of images/volumes | Confirmation + `--force`, show size + "will delete" summary; verify dir actually removed (Pitfall 7) |
| Orphan states shown as normal | "Why is my env gone?" | `list` renders `incomplete`/`repair` states explicitly with a one-command fix (Pitfall 8) |
| Export taking minutes with no feedback | User thinks it hung | Progress bar (bytes/%, phase "stopping daemon / archiving / compressing") |
| Version mismatch only discovered on activate | Env unusable after host upgrade | Detect at `list`/`start`: state's engine/driver vs current pairing → warn before starting (Pitfall 3/9) |

## "Looks Done But Isn't" Checklist

Things that appear complete but are missing critical pieces.

- [ ] **Plugin install:** binary mode 0755 verified, `docker help` lists dcontext, `docker info` shows no plugin warning, metadata subcommand emits pure JSON — CI-asserted
- [ ] **create:** readiness verified before success (not just container start); driver checked + recorded; port allocated + free; resolved dind tag manifest-checked + digest recorded; host-client used (not ambient context)
- [ ] **activate:** env-var preflight blocks; previous context recorded in state file *at activation*; `docker context show` verified after switch
- [ ] **deactivate:** restores recorded previous context (not current); container stopped with `-t 30`; graceful timeout not SIGKILL
- [ ] **list:** works when env stopped (cached sizes), when daemon dead (error column), when state inconsistent (repair hints); `--format json` clean
- [ ] **remove:** blocks when active; deletes root-owned dirs via helper; verifies deletion; idempotent resume after crash
- [ ] **export:** container stopped first and held stopped during tar; xattrs+ACLs preserved (PAX); streamed; temp+rename; checksum manifest
- [ ] **import:** path-traversal-safe extraction; temp-dir + atomic swap; engine/driver compatibility check vs archive manifest; free-space check; never extracts into live dir
- [ ] **Version pairing:** works with host 20.x (old dind, negotiation), 28.x, 29.x (snapshotter); missing tag handled with fallback + recorded truth
- [ ] **Concurrency:** two envs run simultaneously on distinct ports; two parallel `create` don't corrupt state; remove during activate is blocked

## Recovery Strategies

When pitfalls occur despite prevention, how to recover.

| Pitfall | Recovery Cost | Recovery Steps |
|---------|---------------|----------------|
| Env vars overriding context (P1) | LOW | `unset DOCKER_HOST DOCKER_CONTEXT`; plugin preflight prints exact command; re-run |
| Wrong daemon targeted (P2) | MEDIUM | Stop env containers; `docker context use default`; verify `docker context show`; audit what was created where |
| vfs / driver mismatch (P3) | MEDIUM-HIGH | If data compatible: re-create container with different driver on fresh dir. If not: export must happen with the *original* dind version (pull old tag manually), then import |
| Corrupt/partial export (P4) | MEDIUM | Re-export after stopping container; keep `*.tmp` files (don't delete on failure — inspect, retry) |
| Broken context after cert regen (P5) | LOW-MEDIUM | Recreate context from state (endpoint+TLS paths), or switch to persisted certs / no-TLS loopback |
| Port collision (P6) | LOW | `deactivate`/stop other env or re-create with new port; error message names the conflicting listener |
| Partial remove, root-owned leftovers (P7) | MEDIUM | Run helper-container `rm -rf` manually on the dir; `docker context rm` leftover; state file removal |
| Orphaned env (P8) | LOW-MEDIUM | `dcontext remove --cleanup` path: reconcile container/context/dir from state.json; or manual: `docker rm -f` + `docker context rm` + delete dir |
| Wrong previous context restored (P8) | LOW | `docker context use <what user wanted>`; state file keeps the true previous name for re-deactivate |
| Import on wrong engine major (P9) | HIGH | Only fixable by importing the archive into a dind of the archived engine version (create env with `--version` override, import, export, re-import) — document this loop |

## Pitfall-to-Phase Mapping

How roadmap phases should address these pitfalls.

| Pitfall | Prevention Phase | Verification |
|---------|------------------|--------------|
| P1 env-var override blocks activate | Phase: activate/deactivate | UAT: `DOCKER_HOST=… dcontext activate x` → clear error, no state change |
| P2 wrong-daemon operations | Phase: create (host-client abstraction) | Test: activate env A, `dcontext create B`, assert container on host daemon (`docker ps` on host socket) |
| P3 dind storage driver | Phase: create + version pairing | Test on xfs-without-ftype and ext4 hosts: driver warning present; 29.x data layout recorded |
| P4 export/import integrity + security | Phase: export/import (+ hardening pass) | Golden test: create env, pull image, export, destroy, import, assert images/containers identical; malicious-tar test in CI |
| P5 startup race + TLS certs | Phase: create + activate | Test: activate immediately after create ×20, zero failures; context survives container restart |
| P6 port collisions + loopback | Phase: create | Test: create 2 envs concurrently → distinct ports; `ss` shows 127.0.0.1 only |
| P7 root-owned dirs / SELinux | Phase: remove + list (+ create SELinux) | Test: remove env after nested containers ran (root-owned files) → dir fully deleted |
| P8 orphans + previous-context | Phase: activate/deactivate + list/remove | Test: manual `docker rm` of env container → `list` shows repair hint; deactivate after user switched contexts → restores activation-time context |
| P9 version pairing + SDK | Phase: scaffold (SDK) + create (tag resolution) | Test matrix: host 20.x, 28.x, 29.x; `docker manifest inspect` fallback exercised; go.mod uses moby modules with bounded negotiation |
| P10 plugin packaging | Phase: scaffold/install | CI: `docker help` lists plugin; `docker dcontext --help` works; mode 0755 asserted |

## Sources

- Docker CLI plugin design & contract: github.com/docker/cli#1534 (2018), docker/cli docs `docs/extend/plugin_api.md`, `pkg.go.dev/github.com/Docker/cli/cli-plugins/metadata` (v29.5.3) — MEDIUM
- Context precedence & config.json semantics: docs.docker.com/engine/manage-resources/contexts, docs.docker.com/reference/cli/docker/context/use, docker/cli#6151 (2025, open) — MEDIUM (official docs HIGH for precedence: DOCKER_HOST > DOCKER_CONTEXT > currentContext)
- `docker context use` no-op due to env vars: StackOverflow 68120970 (2021, 15k views, canonical answer) — HIGH (community-verified)
- dind storage driver / vfs default: docker-library/docker#88 (2017), SO 75093142 (dind picks vfs until bind mount fixed), LXD forums (overlay2 "driver not supported" on zvol; vfs workaround for move) — MEDIUM
- containerd snapshotter in 29.x dind: GitLab forum dind 29.0.0 job log ("Storage Driver: overlayfs, driver-type: io.containerd.snapshotter.v1") — MEDIUM
- Docker 29 API/snapshotter breaking change + pinning: GitLab Support article "Docker API Version Mismatch Errors in CI/CD Pipelines" (2025–2026, incident #20827) — MEDIUM-HIGH
- Startup race: GitLab Runner docs/troubleshooting ("Cannot connect… before fully started"; `until docker info` pattern; 16s TLS sleep race in dind v20 — SO 61105333) — HIGH (widely reproduced)
- Bind-mount xattr/ACL loss: LXD/Incus move post-mortem (trusted.overlay.origin EPERM), SO 73782128 (/var/lib/docker restore fails after engine upgrade), offen/docker-volume-backup docs — MEDIUM
- Tar-slip / extraction CVEs: CVE-2025-3445 (mholt/archiver), CVE-2026-7774 (Python tarfile symlink bypass), CVE-2026-32288 (Go archive/tar unbounded sparse allocation, Go <1.25.9/<1.26.2) — HIGH (advisory DBs)
- Go SDK deprecation: moby/moby discussion #52404 (2026-04, pinned), moby/moby#46890 (bounded negotiation guidance) — HIGH
- dind TLS default + /certs + 16s sleep + privileged requirements: docker-library/docker entrypoint history, GitLab troubleshooting, Docker hardened images guide — MEDIUM
- iptables/host-network side effects of privileged dind: general docker-library knowledge, GitLab runner configs (FF_NETWORK_PER_BUILD workarounds) — MEDIUM

---
*Pitfalls research for: dcontext — Docker CLI plugin (Go) managing dind environments via docker context*
*Researched: 2026-08-13*
