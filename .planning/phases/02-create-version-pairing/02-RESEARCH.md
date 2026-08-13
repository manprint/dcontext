# Phase 2: Create & Version Pairing - Research

**Researched:** 2026-08-13
**Domain:** dind environment creation — TLS, port allocation, version pairing, write-ahead + rollback
**Confidence:** HIGH (every architectural claim verified live this session: real `docker:29.7.2-dind` containers run, TLS ping with the actual moby client, context create with cert paths, two concurrent environments)

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions

#### Porta per-ambiente
- **D-20:** Scan ascendente da 2375 — bind-test `net.Listen("tcp4", "127.0.0.1:<port>")`, chiusura immediata, prima porta bindable allocata e registrata in `env.json.port`. — **Reversibility:** reversible — race TOCTOU teorica accettata (finestra tra bind-test e start del dind)
- **D-21:** Nessun flag `--port` in questa fase; la porta è sempre allocata automaticamente

#### Certificati TLS (SEC-02)
- **D-22:** Auto-generazione da parte del dind ufficiale: `DOCKER_TLS_CERTDIR=<dir-ambiente>/certs` (mount persistito); l'entrypoint ufficiale genera `ca.pem`/`server.pem` con SAN `127.0.0.1` al primo start. Zero crypto nel plugin. — **Reversibility:** costly — un cambio a pre-generazione Go (crypto/x509) richiederebbe lifecycle cert ed expiry nel plugin
- **D-23:** Context `dcontext-<name>` creato con cert paths verso i file generati; wait-ready attende i file cert prima del ping
- **D-24:** Verifica TLS end-to-end via ping con client moby dedicato: `client.New(WithHost("tcp://127.0.0.1:<port>"), WithTLSClientConfig(ca.pem, server cert paths))` — fallisce se porta aperta ma non-TLS o SAN errato

#### Wait-ready + storage driver
- **D-25:** Poll 500ms, timeout 60s: prima attesa dei file cert (auto-gen al primo start), poi ping TLS. Errore chiaro con ultimo stato
- **D-26:** Al termine del wait-ready: `docker --context dcontext-<name> info` → confronto `ServerVersion` con quella host (ri-verifica pairing) + `StorageDriver`: `vfs` → warning esplicito di performance, nessun forcing del driver
- **D-27:** Nessun forcing storage driver — il dind si adegua da solo al filesystem del bind mount (overlay2 se supportato, altrimenti vfs)

#### Rollback su fallimento (STATE-03)
- **D-28:** Write-ahead: `env.json` (status `creating`) → context create → pull immagine → container create/start → wait-ready → `env.json` (status `running`, porta + digest registrati)
- **D-29:** Teardown parziale su failure: `container rm -f` se esiste, `context rm` se esiste; dir dati MAI cancellata (D-13: dati irreversibili); `env.json` resta in `creating`/`partial` con hint. — **Reversibility:** one-way — la dir può contenere dati scritti dal dind durante il wait; la sua cancellazione è irreversibile
- **D-30:** Il teardown usa gli stessi comandi del create (container rm -f, context rm), nessuna dipendenza dalle funzioni di Phase 3 remove
- **D-31:** Nome invalido rifiutato PRIMA di qualunque mutazione di stato

#### Validazione nomi (LIFE-08)
- **D-32:** Regex `[a-z0-9._-]` + lunghezza max 63 (limite nome container docker) + divieto prefix `dcontext-` (evita ambiguità nella scan/list)
- **D-33:** Errore chiaro con caratteri consentiti esposti, prima di ogni mutazione

#### Porta & digest nello stato (D-02 completion)
- **D-34:** `env.json` guadagna `port` (int, da D-20) e `digest` (string, digest manifest dell'immagine dind risolta) come da D-02 Phase 1

#### Version pairing (VER-01, research locked)
- **D-35:** Rilevazione `ServerVersion()` del demone host; tag chain `docker:<X.Y.Z>-dind` → `<X.Y>` → `<X>` con verifica manifest; mai `latest`; tag risolto + digest registrati in env.json. Se nessun tag della chain esiste → errore chiaro, niente fallback implicito

### the agent's Discretion
- Meccanismo esatto di attesa dei file cert (glob retry) e formato messaggi di progresso del pull — libertà implementativa del planner
- Comando esatto per la verifica pairing `info` (re-exec vs client TLS) — flusso wait-ready usa client TLS per il ping, la verifica finale pairing può usare re-exec o TLS a scelta planner (consistente con D-24/D-26)

### Deferred Ideas (OUT OF SCOPE)
- `--image-version` override (LIFE-10) — v2
- Warning storage driver `vfs` come feature autonoma (LIFE-14) — v2 (nota: D-26 include GIÀ il warning in create, quindi LIFE-14 resta per i comandi successivi)
</user_constraints>

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| LIFE-01 | `dcontext create [name]` — container `docker:<ver>-dind` privileged, rete host, bind mount `~/.dcontext/environments/<name>/` su `/var/lib/docker`, context `dcontext-<name>` | Full create pipeline verified live (two concurrent envs, host network, explicit dockerd CMD); bind `<env>/data` → `/var/lib/docker` + `<env>/certs` → `/certs`; context create + TLS cert paths verified |
| LIFE-08 | Nomi validi `[a-z0-9._-]` — invalidi rifiutati con errore chiaro | Regex + 63-char + `dcontext-` prefix ban (D-32) unit-testable; rejection BEFORE any mutation (D-31) verified as the pipeline's first step |
| VER-01 | dind version pairs with host daemon — `ServerVersion()`, tag chain `docker:<X.Y.Z>-dind` → `<X.Y>` → `<X>`, manifest verification, digest in state | `DistributionInspect` via host client verified live: exists → `Descriptor.Digest` (index digest, == `RepoDigests[0]` after pull); missing → "manifest unknown"; chain tags 29.7.2/29.7/29 all currently resolve |
| SEC-02 | TLS dind ON, SAN `127.0.0.1`, certs persisted (bind mount `/certs`), context with cert paths, daemon exposed only on loopback | Entrypoint cert generation verified (files, SAN, timing); explicit dockerd CMD binds `127.0.0.1:<port>` ONLY (loopback-only, verified via `ss`); TLS ping with moby client verified; docker-proxy TLS pitfall documented |
| STATE-03 | Failed partial create leaves no orphans | Write-ahead order verified viable (context create succeeds with dead endpoint); idempotent teardown commands verified (`docker context rm` not-exist → exit 1, ignorable; `ContainerRemove Force`); ownership-aware teardown guidance (see Pitfall 6) |
</phase_requirements>

## Summary

Phase 2 delivers `dcontext create <name>`: a working, TLS-secured, persistent, host-version-paired dind environment with write-ahead state and rollback. The phase's critical architectural discovery, made by live spike this session: **the official dind entrypoint binds a FIXED `tcp://0.0.0.0:2376` (TLS) — it ignores any allocated port and cannot be coaxed onto a custom port by env var.** With the project's locked host networking, two default-entrypoint environments cannot coexist (EADDRINUSE on 2376), which would silently defeat D-20's per-environment port allocation and the product's core value ("N dind paralleli").

The verified solution (Option B, proven live end-to-end): a two-phase start. **(1) Bootstrap:** a short-lived, bridge-network container from the same dind image with `DOCKER_TLS_CERTDIR=<env>/certs` lets the OFFICIAL entrypoint auto-generate the CA/server/client certs (~1-2s) — zero crypto in the plugin, exactly per D-22. **(2) Real run:** the environment container starts on host network with an explicit dockerd command binding `--host=tcp://127.0.0.1:<allocated-port>` + `--tlsverify` + the entrypoint-generated cert paths. The daemon then listens loopback-only on the D-20-allocated port; TLS ping (moby client `WithTLSClientConfig`), context creation with cert paths, `ServerVersion` pairing and two simultaneous environments on distinct ports were all verified live on docker:29.7.2-dind. The bridge+port-map alternative (Option A) was tested and is **broken on this host** (docker-proxy TLS connection reset; dind's nested-netns iptables blocks direct host→container connections) — documented as a blocker, not the recommended path.

Everything else fell out cleanly from primary sources: moby client v0.5.1 provides every needed API (`ImagePull` with JSON progress stream, `DistributionInspect` for manifest/digest verification, `Ping`, `ServerVersion`, `Info` with `Driver` for the vfs warning, `ContainerCreate/Start/Remove`) — **no new dependencies**. Wait-ready is ~10s of real dind boot against a 60s budget (500ms poll verified comfortable). Rollback is idempotent via `ContainerRemove{Force:true}` + re-exec `docker context rm` (ignoring "does not exist"), with an ownership caveat: teardown must remove only resources this create observed creating (never a pre-existing conflicting container).

**Primary recommendation:** implement create exactly per D-20..D-35 with the two-phase start (bootstrap certs → explicit dockerd CMD on the allocated loopback port). Flag for user confirmation: the bootstrap container mechanism is a new implementation detail not spelled out in D-20/D-22 (Open Question 1) — it is the only way found to satisfy D-20 (daemon binds the allocated port) + D-22 (official entrypoint generates certs) + host networking + multi-env concurrency simultaneously.

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| Port allocation (D-20) | Plugin process (bind-test on host loopback) | `env.json.port` (state) | `net.Listen("tcp4","127.0.0.1:P")` probe is a plugin-side decision; the port is passed to dockerd via the container CMD and recorded in state |
| TLS material (SEC-02/D-22) | Official dind entrypoint (bootstrap container) | Bind-mounted `<env>/certs` | Entrypoint auto-generates CA/server/client certs; plugin never touches crypto (D-22); certs persist on the bind mount |
| Daemon endpoint | dind dockerd (explicit CMD, host network) | — | `--host=tcp://127.0.0.1:<port>` loopback-only binding; TLS verify with entrypoint certs |
| Context with TLS (D-23) | Docker CLI context store (re-exec) | `<env>/certs/client/*.pem` paths | `docker context create --docker "host=tcp://127.0.0.1:<port>,ca=...,cert=...,key=..."` — CLI is the only supported context-store interface |
| Wait-ready (D-25) | Plugin (moby client TLS ping loop) | — | 500ms/60s poll; cert-existence pre-check (trivially satisfied post-bootstrap), then TLS `Ping` |
| Version pairing (D-35/D-26) | Host daemon via pinned socket (ServerVersion, DistributionInspect) + env daemon via TLS client | env.json `version` + `digest` | Host ops NEVER via ambient client (SEC-03); env verification via explicit TLS client (env-immune, unlike re-exec which DOCKER_HOST can redirect) |
| Storage driver check (D-26) | Env daemon `Info` (TLS client) | — | `Info.Info.Driver`: "vfs" → warning; no forcing (D-27) |
| Write-ahead + rollback (D-28..D-31) | Plugin orchestrator | env.json atomic writes (Phase 1 `registry.WriteEnv`) | State transitions creating → running recorded before/after mutations; teardown only removes observed-owned resources |

## Standard Stack

### Core

| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| Go toolchain | **1.25.9+** (go.mod floor, already set) | Language | No new floor concerns; all APIs used are stdlib + already-pinned modules |
| github.com/moby/moby/client | v0.5.1 (already pinned, Phase 1) | All engine ops: `ImagePull`, `DistributionInspect`, `Ping`, `ServerVersion`, `Info`, `ContainerCreate/Start/Remove` | Every Phase 2 daemon interaction verified in this module's source this session; no new module needed |
| github.com/docker/cli v29.7.2+incompatible (`cli-plugins/metadata`) | already pinned | `ReexecEnvvar` for context ops re-exec | Reuse Phase 1 `contextops.reexec` |
| stdlib: net, net/http, crypto/tls (via client), os/exec, encoding/json, time | — | Port bind-test, TLS ping (via moby opts), teardown exec, state writes | Always |

**No new dependencies for Phase 2.** The tag-chain manifest check uses `client.DistributionInspect` (daemon-proxied registry API — verified live, returns `Descriptor.Digest`); the TLS wait-ready uses `client.New(WithHost(tcp://…), WithTLSClientConfig(ca,cert,key))` (verified live); pull progress uses `ImagePullResponse.JSONMessages` iterator (source-verified). A re-exec `docker manifest inspect` fallback is possible but unnecessary — `DistributionInspect` is typed, env-immune (pinned host client), and returns the digest directly.

### Supporting

| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| github.com/gofrs/flock | v0.13.0 (already pinned) | Global lock around create (state mutation) | Phase 1 scaffolded the helper; create is Phase 2's first real mutator — hold the global lock for the whole pipeline (STATE-02 enforcement is Phase 4, but the lock exists now) |
| github.com/docker/go-units | v0.5.0 | Pull progress size humanization (optional) | Discretion: progress format |

### Alternatives Considered

| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| `DistributionInspect` (daemon-proxied registry API) for tag existence + digest | re-exec `docker manifest inspect` | Both verified working live; DistributionInspect returns the digest typed and is env-immune; re-exec adds parsing + DOCKER_HOST influence for zero gain |
| TLS client for final pairing verify (D-26) | re-exec `docker --context dcontext-<name> info` | Both verified live; **TLS client is immune to ambient DOCKER_HOST** (which overrides even `--context`), re-exec is not. Recommend TLS client; re-exec acceptable only if create documents the DOCKER_HOST caveat |
| Bootstrap container for certs | Pre-generate certs with crypto/x509 in the plugin | Violates locked D-22 ("zero crypto nel plugin", reversibility "costly"); bootstrap keeps certs 100% official-entrypoint-generated |
| Explicit dockerd CMD on host network (Option B) | Bridge network + `-p 127.0.0.1:P:2376` (Option A) | Option A tested: **broken on this host** (docker-proxy TLS connection reset; dind nested-netns iptables: host→container direct connect "no route to host"); also revises locked "rete host". Option B verified working with two concurrent envs |
| Default entrypoint, one env at a time (fixed 2376) | — | Violates D-20 (port never bound) and the core value (N dind paralleli); second env fails with EADDRINUSE |

**Version verification (this session):** all modules already in go.mod (Phase 1, verified on proxy); moby client v0.5.1 source read from module cache; docker CLI 29.7.2 live; docker:29.7.2-dind pulled live (digest sha256:12e683a161823b2a839aeea999b9d960e6e1f9a97b1679ad6b441982e2d9cf07).

## Package Legitimacy Audit

> No NEW external packages are introduced by Phase 2. The audit therefore covers the (already-approved, Phase 1) module set as re-confirmed this session — no new attack surface, no new supply-chain items. The gsd-tools legitimacy seam does not support Go modules (Phase 1 finding); Go-module verification is by proxy + source read instead.

| Package | Registry | Verification | Source Repo | Verdict | Disposition |
|---------|----------|--------------|-------------|---------|-------------|
| github.com/moby/moby/client v0.5.1 | Go proxy | Source read this session (distribution_inspect.go, image_pull.go, ping.go, version.go, system_info.go, container_create.go, container_remove.go, client_options.go, client.go) | github.com/moby/moby | OK | Approved (re-confirmed) |
| github.com/moby/moby/api v1.55.0 | Go proxy | Source read this session (types/registry/registry.go DistributionInspect, types/system/info.go Driver, types/container/hostconfig.go) | github.com/moby/moby | OK | Approved (re-confirmed) |
| github.com/docker/cli v29.7.2+incompatible | Go proxy | Used for re-exec env var only; no new surface | github.com/docker/cli | OK | Approved (re-confirmed) |
| github.com/gofrs/flock v0.13.0 | Go proxy | Lock helper (Phase 1 approved) | github.com/gofrs/flock | OK | Approved (re-confirmed) |
| stdlib net/net/http/os/exec | — | Standard library | go.googlesource.com/go | OK | Approved |

**Packages removed due to [SLOP] verdict:** none (no new packages).
**Packages flagged as suspicious [SUS]:** none.
**Postinstall scripts:** n/a (Go).

## Architecture Patterns

### System Architecture Diagram

```
dcontext create <name>  (plugin process, pinned host client SEC-03, global flock held)

  ┌─────────────────────────────── VALIDATION (no mutation yet — D-31) ─────────────────────────────┐
  │ name: regex [a-z0-9._-] + ≤63 + not dcontext-* (D-32)  ·  env dir absent  ·  no container/context │
  └──────────────────────────────────────────────────────────────────────────────────────────────────┘
            │
            ▼
  ┌────────────────────────── WRITE-AHEAD (D-28) ───────────────────────────────┐
  │ 1. ServerVersion() (host daemon, pinned socket)  →  tag chain resolution    │
  │    DistributionInspect docker:<X.Y.Z>-dind → <X.Y> → <X>  →  digest (D-35)  │
  │ 2. Port scan 2375+ bind-test 127.0.0.1:P (D-20)                             │
  │ 3. env.json {status: creating, port, version: resolved-tag}  (atomic write) │
  │ 4. re-exec docker context create dcontext-<name>                            │
  │    --docker "host=tcp://127.0.0.1:P,ca=…/certs/client/ca.pem,               │
  │               cert=…/certs/client/cert.pem, key=…/certs/client/key.pem"     │
  │ 5. ImagePull docker:<resolved>-dind (host client, progress → stderr)        │
  └──────────────────────────────────────────────────────────────────────────────┘
            │
            ▼
  ┌────────────────── BOOTSTRAP CERTS (D-22 — official entrypoint) ─────────────┐
  │ create+start container dcontext-<name>-bootstrap (bridge netns, privileged) │
  │   image docker:<resolved>-dind, env DOCKER_TLS_CERTDIR=<env>/certs,         │
  │   bind <env>/certs → /certs, no data bind, no ports                         │
  │ wait: <env>/certs/client/{ca,cert,key}.pem exist (~1–2s)  →  rm -f bootstrap│
  └──────────────────────────────────────────────────────────────────────────────┘
            │
            ▼
  ┌────────────────── REAL ENVIRONMENT (host network, loopback-only) ───────────┐
  │ create+start container dcontext-<name>:  privileged, network host,          │
  │   binds: <env>/data → /var/lib/docker,  <env>/certs → /certs               │
  │   env:  DOCKER_TLS_CERTDIR=<env>/certs                                      │
  │   CMD:  dockerd --host=unix:///var/run/docker.sock                          │
  │              --host=tcp://127.0.0.1:P --tlsverify                           │
  │              --tlscacert=/certs/server/ca.pem                               │
  │              --tlscert=/certs/server/cert.pem                               │
  │              --tlskey=/certs/server/key.pem                                 │
  └──────────────────────────────────────────────────────────────────────────────┘
            │
            ▼
  ┌──────────────────────── WAIT-READY (D-24/D-25) ─────────────────────────────┐
  │ TLS client client.New(WithHost("tcp://127.0.0.1:P"),                        │
  │                       WithTLSClientConfig(client ca/cert/key))              │
  │ poll Ping 500ms, timeout 60s (verified: daemon ready ~10s)                  │
  └──────────────────────────────────────────────────────────────────────────────┘
            │
            ▼
  ┌──────────────────────── VERIFY + COMMIT (D-26) ─────────────────────────────┐
  │ TLS Info(): ServerVersion == host ServerVersion (else warning + record      │
  │ actual); Driver == "vfs" → performance warning (stderr)                     │
  │ env.json {status: running, port, version: resolved tag, digest}  (atomic)   │
  └──────────────────────────────────────────────────────────────────────────────┘
            │
      FAILURE AT ANY STEP ──► ROLLBACK (D-29/D-30): remove ONLY resources this
      create observed creating: bootstrap container → env container → context
      (re-exec docker context rm, ignore "does not exist"); env dir + env.json
      (creating/partial + hint) NEVER deleted. Zero orphans verified by design.
```

Entry point: `dcontext create <name>` (cobra, `cmd/dcontext`). External deps: host daemon (pinned unix socket), docker CLI context store (re-exec), docker:*-dind image registry. Data flow: state (env.json) precedes every external mutation; the TLS endpoint is the last thing created and the first thing verified.

### Recommended Project Structure

```
internal/
├── create/                  # NEW package — orchestration (framework-free, like list)
│   ├── create.go            # Run(ctx, name, root) — pipeline, write-ahead, rollback
│   ├── port.go              # AllocatePort(ctx) — D-20 scan 2375+
│   ├── wait.go              # WaitReady(ctx, endpoint, certs) — D-25 500ms/60s poll
│   ├── tag.go               # ResolveTag(ctx, hostClient, version) — D-35 chain + digest
│   └── create_test.go       # unit: pipeline steps w/ fake dockerops+contextops
├── dockerops/               # existing (Phase 1) — ADD:
│   ├── pull.go              # ImagePull + JSONMessages progress → stderr
│   ├── distribution.go      # DistributionInspect wrapper (digest, manifest-unknown mapping)
│   ├── dind.go              # RunBootstrapContainer / RunEnvironmentContainer /
│   │                        # RemoveContainer (Force) — typed container options
│   └── info.go              # Info wrapper (ServerVersion already exists; add Driver)
├── contextops/              # existing (Phase 1) — ADD:
│   ├── create.go            # Create(ctx, name, endpoint, certPaths) — re-exec, verify via ContextExists after
│   └── remove.go            # Remove(ctx, name) — re-exec, ignore "does not exist"
└── registry/                # existing — env.go gains Port int, Digest string (D-34)
cmd/dcontext/create.go       # cobra command: `dcontext create [name]` (Args: cobra.ExactArgs(1))
scripts/uat/t-0{9..1?}-*.sh  # e2e scenarios (see Test Strategy)
```

### Pattern 1: Two-Phase dind Start (bootstrap certs → explicit dockerd CMD)

**What:** The official entrypoint's TLS branch binds a FIXED `tcp://0.0.0.0:2376` (verified in `docker-library/docker` master/29/dind/dockerd-entrypoint.sh: `--host=tcp://0.0.0.0:2376`). No env var overrides it. To honor D-20 (bind the ALLOCATED port) with D-22 (official cert auto-gen) on host network with N concurrent envs: generate certs in a throwaway bridge-netns container (entrypoint cert branch runs BEFORE dockerd and finishes in ~1–2s), then run the real container with `$1="dockerd"` + explicit args — the entrypoint's `[ "$1" = 'dockerd' ]` branch skips default-args and cert regen, and `exec "$@"` passes our CMD through unchanged.
**When to use:** every create. Verified live: certs generated in ~1–2s, daemon ready ~10s, two envs on 23762/23763 concurrently, loopback-only (`ss -tlnp` inside: `127.0.0.1:23762` only).
**Example (verified live — bootstrap):**
```bash
docker run -d --name dctx-boot --privileged \
  -e DOCKER_TLS_CERTDIR=/certs \
  -v /tmp/env1/certs:/certs \
  docker:29.7.2-dind          # default entrypoint → generates certs, exits (bridge, no -p)
# wait for /tmp/env1/certs/client/cert.pem (existence poll, ~1-2s) → docker rm -f dctx-boot
```
**Example (verified live — real container, explicit CMD):**
```bash
docker run -d --name dctx-real --privileged --network host \
  -e DOCKER_TLS_CERTDIR=/certs \
  -v /tmp/env1/data:/var/lib/docker \
  -v /tmp/env1/certs:/certs \
  docker:29.7.2-dind dockerd --host=unix:///var/run/docker.sock \
    --host=tcp://127.0.0.1:23762 --tlsverify \
    --tlscacert=/certs/server/ca.pem --tlscert=/certs/server/cert.pem \
    --tlskey=/certs/server/key.pem
```
Key facts verified: `_tls_san()` = all container interface IPs + hostname + `DOCKER_TLS_SAN` — always includes 127.0.0.1 (TLS ping to `127.0.0.1:23762` succeeded ⇒ SAN covers loopback); CA is 825 days, `cert.pem` certs 365 days (regen only on cert-file absence); server certs have `keyUsage/extKeyUsage=serverAuth` (2025+), client certs are usages-free — TLS client auth works with both.

### Pattern 2: Wait-Ready with TLS Client (D-24/D-25)

**What:** dedicated moby client against the env endpoint; `tlsConfig() != nil` selects `https` scheme (client.go:245). Existence-poll cert files (trivially satisfied post-bootstrap), then `Ping` every 500ms until success or 60s timeout; on timeout report last error + hint (status/state to check). Verified: daemon ready in ~10s.
**When to use:** mandatory — this is the ONLY place a TLS handshake failure (wrong port, wrong SAN, non-TLS listener) surfaces (D-24).
**Example (verified live — probe.go, `PING OK: {APIVersion:1.55 OSType:linux …}`):**
```go
client, err := client.New(
    client.WithHost("tcp://127.0.0.1:23762"),
    client.WithTLSClientConfig(caFile, certFile, keyFile),
)
for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline); {
    _, err = client.Ping(ctx, types.PingOptions{})
    if err == nil { break }
    time.Sleep(500 * time.Millisecond)
}
```

### Pattern 3: Tag Chain Resolution + Digest (D-35)

**What:** `hostClient.DistributionInspect(ctx, "docker:29.7.2-dind", types.DistributionInspectOptions{})` → `registry.DistributionInspect{Descriptor: ocispec.Descriptor{Digest}, Platforms: []ocispec.Platform}`; missing tag → daemon error `manifest unknown` (map to "not found"). Walk `docker:<X.Y.Z>-dind` → `docker:<X.Y>-dind` → `docker:<X>-dind`; first existing tag wins; none → clear error, no implicit latest. Digest recorded in env.json (D-34). Verified live: 29.7.2/29.7/29 all resolve to the same index digest `sha256:12e683a161823b2a839aeea999b9d960e6e1f9a97b1679ad6b441982e2d9cf07`; after pull, `ImageInspect(...).RepoDigests[0]` == that digest (matches).
**When to use:** every create, before pull (pull the RESOLVED tag — so `docker pull docker:29.7-dind` when the daemon is 29.7.2).

### Pattern 4: Write-Ahead + Ownership-Aware Rollback (D-28..D-31)

**What:** env.json(creating) is written BEFORE any external mutation; each mutation step registers the resource it created; on any failure, teardown removes exactly the registered set (bootstrap container, env container via `ContainerRemove{Force:true}`, context via re-exec `docker context rm` ignoring "does not exist"); dir + env.json(creating/partial + hint) are never deleted. Pre-create existence checks (dir/container/context absent) are part of D-31's "no mutation on invalid input". Verified: `docker context rm nonexistent` → exit 1 "context does not exist" (safe to ignore); context create with dead endpoint succeeds → rollback removes it.
**When to use:** the entire pipeline; also reuse for Phase 3 remove (D-30 says teardown shares commands with create).

### Anti-Patterns to Avoid
- **Default-entrypoint dind on host network:** binds 0.0.0.0:2376 — second env fails, allocated port never bound, violates D-20. Use explicit CMD.
- **Bridge + `-p 127.0.0.1:P:2376`:** broken on this host (docker-proxy TLS "connection reset by peer" for all TLS clients; dind nested-netns iptables blocks direct host→container "no route to host"). Also conflicts with locked host-network design.
- **Teardown deleting pre-existing resources:** if `dcontext-<name>` container existed before create, `rm -f` would destroy a foreign resource — never delete unobserved resources; pre-check existence and error early instead.
- **Re-exec for the final pairing verify:** ambient `DOCKER_HOST` (or `-H`) redirects `docker --context … info` away from the env endpoint — use the TLS client (verified precedence: DOCKER_HOST wins over --context).
- **Binding `tcp://0.0.0.0:P` in the explicit CMD:** reopens the env port on all interfaces, weakening SEC-02. Bind `127.0.0.1` exactly.

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| TLS cert generation | crypto/x509 in plugin | Official dind entrypoint (bootstrap container, `DOCKER_TLS_CERTDIR`) | Locked D-22 ("zero crypto nel plugin"); official CA/SAN/expiry semantics for free; verified working |
| TLS client / ping | raw net.Dial + tls.Dial + manual handshake | moby client `WithHost` + `WithTLSClientConfig` + `Ping` | Scheme selection `https` when TLS config set (client.go:245), verified; hand-rolled TLS probing has no server-version/ping semantics |
| Manifest/digest verification | parsing `docker manifest inspect` output via re-exec | `DistributionInspect` on the pinned host client | Typed `Descriptor.Digest` + `Platforms`; env-immune; daemon-proxied (no registry auth surface) |
| Image pull with progress | shelling to `docker pull` | `ImagePull` + `JSONMessages` iterator → progress lines to stderr | Typed events, no TTY parsing; stdout stays clean (list already reserves stdout for render — same discipline) |
| Context create/rm | editing `config.json` in DOCKER_CONFIG directly | re-exec `docker context create/rm` (existing contextops reexec seam) | CLI is the supported writer of the context store; format is internal |
| Port scanning | random/static port | D-20 bind-test scan from 2375 | Locked; race TOCTOU explicitly accepted |
| Wait loop | one-shot sleep-then-ping | 500ms poll with 60s deadline + last-error reporting | D-25 locked; dind boot is ~10s (verified), so 60s budget is comfortable |

**Key insight:** the entire Phase 2 daemon surface already exists in the pinned moby client v0.5.1 — the risky custom code would be TLS/registry/pull plumbing, all of which the client provides typed and verified this session.

## Common Pitfalls

### Pitfall 1: Fixed 0.0.0.0:2376 bind in the official entrypoint
**What goes wrong:** env container starts with the default entrypoint, daemon listens on 0.0.0.0:2376, NOT the D-20-allocated port; a second env fails EADDRINUSE; the env is reachable on all interfaces (SEC-02 regression).
**Why it happens:** entrypoint TLS branch hardcodes `--host=tcp://0.0.0.0:2376`; no env override exists.
**How to avoid:** explicit CMD with `--host=tcp://127.0.0.1:<P>` + cert flags (verified live); certs pre-generated via the bootstrap container so the explicit CMD needs no entrypoint cert logic.
**Warning signs:** `ss -tlnp` in the container shows `0.0.0.0:2376`; second create fails "address already in use".

### Pitfall 2: docker-proxy TLS connection reset (bridge + port-map path)
**What goes wrong:** Option A (bridge + `-p 127.0.0.1:P:2376`) fails with `read tcp …: connection reset by peer` for the moby client, curl, and docker CLI alike (openssl s_client succeeds) — a 29.x docker-proxy TLS quirk, not a code bug.
**Why it happens:** docker-proxy TLS handling on this host/kernel combination; plus dind's nested-netns iptables blocks direct host→container connects ("no route to host").
**How to avoid:** host network + explicit CMD (Option B, verified). Do not debug Option A further in this phase.
**Warning signs:** TLS reset on the FIRST handshake for every client; daemon unreachable even though the port is open.

### Pitfall 3: Cert regeneration / missing client certs
**What goes wrong:** the real container's entrypoint re-generates certs when the bind-mounted certdir is missing files (starts over ~1-2s — benign), or fails when a cert file EXISTS but is a 0-byte/partial artifact; worse, `--tlscert` paths in the CMD must match the generated layout exactly (`/certs/server/*` + `/certs/client/*`).
**Why it happens:** entrypoint regenerates only on missing files; races happen when the bootstrap container is killed mid-generation.
**How to avoid:** wait for all three client files (`client/ca.pem`, `client/cert.pem`, `client/key.pem` — plus server trio) before rm -f bootstrap; mount `<env>/certs` → `/certs` in the real container with the same paths. CMD cert paths verified to match the generated layout.
**Warning signs:** dockerd exits "certificate … open /certs/server/…: no such file"; regenerated CA (context certs stop matching).

### Pitfall 4: `manifest unknown` vs real registry errors
**What goes wrong:** a missing tag is indistinguishable from a network error by error text alone if the code checks for `manifest unknown` substring sloppily; conversely, mapping ALL errors to "tag missing" hides registry outages.
**Why it happens:** daemon returns opaque strings; the registry API is proxied through the daemon.
**How to avoid:** treat `manifest unknown`-containing errors as tag-not-found (chain walk continues / final clear error per D-35); everything else propagates as a daemon/network failure. Unit-test the mapper with both error classes.
**Warning signs:** chain walk "skips" a tag that actually failed on network; or a transient outage produces a misleading "tag not found".

### Pitfall 5: Storage driver reports "overlayfs" not "overlay2"
**What goes wrong:** `Info.Info.Driver` on 29.x reports `overlayfs` (kernel driver) where older docs say `overlay2`; a check coded for `overlay2` emits spurious warnings.
**Why it happens:** Docker 29.x renames the reported driver string.
**How to avoid:** warn ONLY on `vfs` (D-26), never hardcode `overlay2` as the "good" value. Verified live on this host: `Driver=overlayfs`.
**Warning signs:** unit test asserting `overlay2` as expected value.

### Pitfall 6: Rollback deleting a pre-existing container/context
**What goes wrong:** teardown `rm -f dcontext-<name>` deletes a container the USER created before this create ran (name collision); create-with-existing-name then "succeeds" by destroying foreign state.
**Why it happens:** D-29's "rm -f se esiste" is intended for resources THIS create made; naive teardown removes by name.
**How to avoid:** pre-check existence (dir/container/context) and error BEFORE mutations (D-31); teardown removes only the resources the pipeline observed creating (container ID from ContainerCreate response; context only if our own create returned success).
**Warning signs:** teardown logs a removal for a resource it never created.

### Pitfall 7: Root-owned files inside `<env>/certs` / `<env>/data`
**What goes wrong:** dind (root in container) writes `data/` and `certs/` as root on the host; plugin runs as user — later reads (`certs/client/*.pem` for context paths) need read access; env dirs can't be `rm -rf`'d by the user.
**Why it happens:** bind mounts share the container's UID namespace; dind runs as root.
**How to avoid:** rely on world-readable perms for certs (entrypoint chmods client certs 0644 — verified); do NOT delete env dirs in this phase (D-29 forbids); e2e suites must use isolated HOME so leftover root-owned dirs never hit the user's real `~/.dcontext`.
**Warning signs:** `Permission denied` reading `cert.pem`; e2e cleanup failures.

## Code Examples

Verified patterns from official sources + live probes:

### Pull with progress (moby client v0.5.1 — source-verified API shape)
```go
// Source: module cache github.com/moby/moby/client@v0.5.1 image_pull.go / api
resp, err := hostClient.ImagePull(ctx, "docker:29.7.2-dind", types.ImagePullOptions{})
if err != nil { return err }
defer resp.Close()
for m := range resp.JSONMessages(ctx) { // JSONMessage{Status, Progress, Error}
    if m.Error != nil { return fmt.Errorf("pull: %w", m.Error) }
    fmt.Fprintf(cmd.ErrOrStderr(), "  %s %s\n", m.Status, m.Progress) // stderr, not stdout
}
```

### DistributionInspect — tag chain + digest (verified live, probe6.go)
```go
// Source: moby api@v1.55.0 types/registry/registry.go; live-verified probe6.go
dist, err := hostClient.DistributionInspect(ctx, "docker:29.7.2-dind", types.DistributionInspectOptions{})
if err != nil {
    if strings.Contains(err.Error(), "manifest unknown") { return "", nil, errTagNotFound }
    return "", nil, err
}
digest := dist.Descriptor.Digest // "sha256:12e683a16182…" — index digest, matches RepoDigests[0]
```

### TLS wait-ready (verified live — probe.go `PING OK`)
```go
// Source: moby client v0.5.1 client.go:245 (https when tlsConfig != nil) + live probe
c, err := client.New(
    client.WithHost(fmt.Sprintf("tcp://127.0.0.1:%d", port)),
    client.WithTLSClientConfig(caFile, certFile, keyFile), // client_options.go:240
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

### Pairing + driver check (verified live — env server 29.7.2, Driver overlayfs)
```go
// Source: moby client v0.5.1 system_info.go; live-verified via `docker --context spike2 info`
sv, _ := c.ServerVersion(ctx)         // env daemon — compare with host ServerVersion (D-26)
info, err := c.Info(ctx)              // SystemInfoResult{Info system.Info}
if info.Info.Driver == "vfs" {        // warn only vfs (D-26); 29.x reports "overlayfs"
    fmt.Fprintln(cmd.ErrOrStderr(), "warning: storage driver is vfs — degraded performance")
}
```

### Context create with TLS cert paths (verified live — `docker context create spike2 …`)
```bash
# Source: docker CLI 29.7.2 live run; re-exec with DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND (contextops/reexec.go)
docker context create dcontext-<name> \
  --docker "host=tcp://127.0.0.1:<port>,ca=<env>/certs/client/ca.pem,cert=<env>/certs/client/cert.pem,key=<env>/certs/client/key.pem"
# Note: create does NOT validate the endpoint (verified: dead endpoint accepted); validation happens in wait-ready.
```

### Idempotent teardown (verified live — `docker context rm nonexistent` → exit 1)
```go
// contextops.Remove: re-exec docker context rm <name>; ignore exit 1 containing
// "does not exist" (verified live). dockerops: client.ContainerRemove(ctx, id, types.ContainerRemoveOptions{Force: true})
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| dind on bridge + published port | dind on host network + loopback TLS + explicit dockerd args | This phase (tested this session) | D-20 port allocation is honored; N concurrent envs (verified: 2 live); SEC-02 loopback-only; docker-proxy TLS bug avoided |
| Manual cert generation (openssl/crypto) | Official entrypoint auto-gen via bootstrap container | This phase | Zero crypto in plugin (D-22); official SAN incl. 127.0.0.1; CA 825d / server 365d expiry |
| `overlay2` driver string | `overlayfs` on 29.x | Docker 29.x | Warn on `vfs` only (D-26); don't assert `overlay2` |
| Registry tag check via `docker manifest inspect` (CLI, parse) | `DistributionInspect` typed digest | This phase | Env-immune, typed, pull of resolved tag only |

**Deprecated/outdated:**
- docker-proxy TLS for dind on this host: broken (connection reset) — do not adopt the bridge+port-map pattern.
- `docker manifest inspect` for this phase's needs: works but redundant; DistributionInspect covers it.
- DOCKER_TLS_SAN/network-name SAN tricks: unnecessary — 127.0.0.1 always in SAN.

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|-------|---------|---------------|
| A1 | Bootstrap container is an acceptable mechanism for D-22 cert generation (Open Question 1 resolved in favor) | Architecture Pattern 1 | Locked D-22 says only "auto-generazione da parte del dind ufficiale" — the bootstrap IS the official entrypoint generating certs, so compliant; risk is user interpretation, not technical |
| A2 | `dcontext create <existing-env-name>` → hard error (dir/container/context pre-checks, D-31) | Pattern 4, Pitfall 6 | If user expects re-create/update semantics, create would need a different behavior — but no update path exists in this milestone |
| A3 | `schemaVersion` stays `"1"` with additive `port`+`digest` (D-34); no migration needed | Standard Stack / D-34 | Phase 1 env.json files lack port/digest; list tolerates missing fields (Phase 1 code reads what exists); risk: a future phase requiring all-envs-complete fields would need migration |
| A4 | Version-mismatch at pairing verify (D-26) = warning + record actual version, not hard error | Pattern (Verify+Commit) | If pairing is treated as a contract (VER-01), a mismatch could be an error; tag chain guarantees match unless registry/daemon drift |
| A5 | Pull progress renders as plain `Status Progress` lines to stderr (no TTY bars) | Code Example (pull) | Cosmetic; JSONMessages provides full fields if fancy progress is wanted later |
| A6 | `dcontext-<name>-bootstrap` container naming is safe w.r.t. list/scan (exact-name matching, Phase 1) and UAT pre-flight (`dcontext-*` filter catches leaks — GOOD) | Pattern 1, Test Strategy | If Phase 1 list ever prefix-scans, bootstrap containers would need exclusion |
| A7 | The `dctx-dbg` container on this host (alpine, created 2026-08-13T10:10, exited) is not a dcontext resource (prefix `dctx-`, not `dcontext-`) and does not block UAT pre-flight | Environment Availability | If it were a leftover from earlier development, it is harmless to Phase 2; flagged for user awareness only |

## Open Questions (RESOLVED)

1. **Bootstrap container mechanism vs locked decision wording (needs user confirmation)**
   - What we know: D-22 mandates official-entrypoint cert auto-gen with `DOCKER_TLS_CERTDIR=<env>/certs`; D-20 mandates the daemon bind the allocated port; host networking is locked; the official entrypoint hardcodes `0.0.0.0:2376` — these four constraints cannot be satisfied by a single default-entrypoint container (verified live).
   - What's unclear: the two-container design (bootstrap certs → explicit-CMD env container) is a new implementation detail not anticipated by the locked decisions.
   - Recommendation: accept the two-phase start as the D-20/D-22-compliant implementation (bootstrap is exactly "auto-generazione da parte del dind ufficiale"); document it in ARCHITECTURE.md as the standard start sequence. Planner should add a `checkpoint:human-verify` on this single decision before execution.
2. **`dcontext create` on an existing env name**
   - What we know: not explicitly decided in D-20..D-35; D-31 forbids mutation on invalid input; D-04/D-13 treat the dir as identity.
   - What's unclear: error vs overwrite semantics.
   - Recommendation: hard error "environment already exists" before any mutation (Assumption A2). Cheap to revisit.
3. **e2e pre-flight on THIS host**
   - What we know: `scripts/uat/run.sh` aborts if any `dcontext-*` container/context or `/tmp/dctx-uat.*` exists (verified in source); this host currently has none.
   - What's unclear: nothing — the `dctx-dbg` container (prefix `dctx-`) does not match the pre-flight filter.
   - Recommendation: no action; flag `dctx-dbg` to the user for optional manual cleanup.
4. **Pull progress format (discretion)**
   - Recommendation: plain `Status Progress` lines to stderr; revisit only if UX review demands bars.

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|------------|------------|-----------|---------|----------|
| Host Docker daemon | All ops (pinned `unix:///var/run/docker.sock`, SEC-03) | ✓ | 29.7.2, API 1.55 | — |
| docker CLI (context ops re-exec) | D-23 context create/rm | ✓ | 29.7.2 | — |
| Go toolchain | build/unit | ✓ | 1.25.9 | — |
| docker:*-dind image | env containers | ✓ (pulled this session; cached) | 29.7.2-dind digest sha256:12e683… | first e2e run pulls ~180MB |
| jq | UAT harness assertions (lib.sh `need_jq`) | ✓ | (harness check) | — |
| iptables in containers (dind requirement) | env daemon startup | ✓ | (verified live) | — |
| privileged + host-network container permission | env daemon | ✓ | (verified live) | — |

**Missing dependencies with no fallback:** none.
**Missing dependencies with fallback:** none.
**Host hygiene notes:** `dctx-dbg` (alpine, created 2026-08-13T10:10, exited) is a pre-existing, non-dcontext resource on this host — left untouched; suite pre-flight does not match it (`dcontext-*` filter). All spike artifacts (`dcontext-spike*`, `spike2`, `deadcheck` contexts, `/tmp/opencode/dind-spike*`) cleaned this session.

## Test Strategy

> `.planning/config.json` sets `workflow.nyquist_validation: false` — the formal Validation Architecture section is omitted per config. Test strategy below follows the project's automation contract (PROJECT.md + `test_automation: true`, `host_clean_tests: true`): unit suite (`go test ./...`) + e2e scenarios in `scripts/uat/` run by `run.sh` (pre-flight abort on pre-existing `dcontext-*` resources, post-cleanup verify, isolated HOME + DOCKER_CONFIG — verified in harness source).

### Unit tests (`go test ./...`, seconds)
| Target | Behavior | Notes |
|--------|----------|-------|
| `internal/create/port.go` | ascending scan from 2375; skips taken port (bind real listener); returns first free | race-free single-threaded tests |
| `internal/create/name.go` | regex `[a-z0-9._-]`, ≤63, no `dcontext-` prefix (D-32/D-33) | table-driven; rejection BEFORE any mutation |
| `internal/create/tag.go` | chain walk with fake DistributionInspect (exists/missing); `manifest unknown` → tag-not-found; other errors propagate; digest passthrough; no-tag-final-error (D-35) | fake interface `{ DistributionInspect(ctx, ref, opts) (registry.DistributionInspect, error) }` |
| `internal/create/wait.go` | 500ms poll; success on first ping; timeout after deadline with last error | injectable pinger interface |
| `internal/create/create.go` | pipeline order + rollback: fake dockerops/contextops; failure at each step → only observed-created resources removed; env.json ends `creating`/`partial` + hint; dir never deleted (D-28..D-31) | write-ahead assertions on env.json content (port/digest fields present, D-34) |
| `internal/dockerops/dind.go` | container options: privileged, NetworkMode host, Binds data+certs, Cmd explicit dockerd args, Env DOCKER_TLS_CERTDIR | golden-string test on generated Cmd/options |
| vfs warning | fake Info with Driver "vfs" → warning; "overlayfs" → no warning (D-26) | |

### e2e scenarios (`scripts/uat/t-*.sh`, real daemon; isolated HOME/DOCKER_CONFIG; host-clean)
| Scenario | Asserts | Notes |
|----------|---------|-------|
| t-09-create-basic.sh | create ok → env.json `running` + `port` + `digest`; container `dcontext-<name>` running, privileged, host network; context `dcontext-<name>` exists; TLS verify: `docker --context dcontext-<name> version` reaches env; ServerVersion == host; no vfs warning | the 60-90s happy path (pull cached after first run) |
| t-10-create-invalid-name.sh | bad names (`UPPER`, `with space`, 64 chars, `dcontext-x`) rejected; NO dir/container/context/env.json created | mutation-free proof (D-31) |
| t-11-create-duplicate.sh | pre-existing env dir → error; pre-existing `dcontext-<name>` container (suite-created) → error, foreign container UNTOUCHED; pre-existing context → error | rollback ownership (Pitfall 6) |
| t-12-create-concurrent.sh | two creates in parallel → distinct ascending ports, both reachable via TLS, both running | the D-20/SEC-02 value proof (~2-4 min) |
| t-13-create-tls-negative.sh | after create: TLS connect WITHOUT client cert fails (server requires client cert); plain-text connect to port fails | SEC-02 end-to-end negative |
| t-14-create-teardown.sh | suite kills daemon mid-boot? (inject: pre-create a container named `dcontext-<name>` AFTER context create? — simplified: fail via dead image tag path) → assert partial state + teardown leaves no containers/contexts, env.json `creating` + hint, dir kept | deterministic failure injection preferred over timing races |

**Host-clean contract:** pre-flight/post-cleanup already in run.sh (`dcontext-*` containers/contexts + `/tmp/dctx-uat.*`); e2e must additionally clean env dirs (isolated HOME handles that) and never touch `/tmp/opencode/*`.

## Security Domain

> `security_enforcement: true` in `.planning/config.json` — ASVS L1 applies.

### Applicable ASVS Categories

| ASVS Category | Applies | Standard Control |
|---------------|---------|-----------------|
| V2 Authentication | yes | mTLS to env daemon: `--tlsverify` server + client certs (entrypoint-generated); TLS ≥1.2 via moby `WithTLSClientConfig` (ExclusiveRootPools, verified in client_options.go) |
| V3 Session Management | no | no sessions; per-call TLS connections |
| V4 Access Control | yes | loopback-only binding (`127.0.0.1:<port>`, verified via ss); host ops pinned to unix socket (SEC-03); never ambient client |
| V5 Input Validation | yes | name regex/length/prefix (D-32) BEFORE mutation; port from bind-test; env var sources: only DOCKER_TLS_CERTDIR in container env (no injection surface) |
| V6 Cryptography | yes | **zero crypto in plugin** (D-22); official entrypoint CA/certs; no hand-rolled TLS/keys |
| V8 Client-side (config) | partial | `~/.dcontext/environments/<name>/env.json` written atomically by Phase 1 writer; hint text on partial state |

### Known Threat Patterns

| Pattern | STRIDE | Standard Mitigation |
|---------|--------|---------------------|
| Env daemon exposed on all interfaces | Information disclosure / Tampering | explicit CMD binds `127.0.0.1` only; mTLS `--tlsverify`; verified loopback-only live |
| Ambient `DOCKER_HOST`/`DOCKER_CONTEXT` hijacking plugin host ops | Spoofing | pinned `unix:///var/run/docker.sock` client (SEC-03) for ALL host ops incl. DistributionInspect/pull; TLS client for env ops; re-exec only for context store |
| Rollback destroying foreign resources | Tampering / DoS | pre-checks + ownership-aware teardown (Pitfall 6) |
| Privileged container abuse | Elevation | privileged required by dind (nested dockerd); bounded: host-network loopback TLS only, certs/data confined to `<env>/` bind mounts; bootstrap container short-lived |
| Tag confusion (registry drift / missing tag fallback) | Tampering | D-35 chain with manifest verification, digest recorded, never `latest`, no implicit fallback |

## Sources

### Primary (HIGH confidence — verified live and/or source-read this session)
- Live spikes on host Docker 29.7.2 (this session): docker:29.7.2-dind; entrypoint behavior (fixed 0.0.0.0:2376, cert layout, SAN, timing); explicit-CMD loopback TLS daemons on 23762/23763 (2 concurrent); moby TLS ping; context create with cert paths (dead-endpoint acceptance); `docker --context` info (ServerVersion 29.7.2, Driver overlayfs); DistributionInspect 5-tag probe incl. 2 missing; context rm not-exist semantics.
- Module cache `/home/fabio/go/pkg/mod/github.com/moby/moby/client@v0.5.1/` — client.go:245 (https scheme), client_options.go:240 (WithTLSClientConfig), image_pull.go, distribution_inspect.go, ping.go, version.go, system_info.go, container_create.go, container_remove.go.
- Module cache `/home/fabio/go/pkg/mod/github.com/moby/moby/api@v1.55.0/` — types/registry/registry.go (DistributionInspect), types/system/info.go (Driver), types/container/hostconfig.go:418-446 (Binds/Privileged/NetworkMode).
- docker-library/docker `dind` entrypoint (master/29, dockerd-entrypoint.sh) — TLS branch `--host=tcp://0.0.0.0:2376`, `_tls_san`, `_tls_generate_certs`, 825d/365d certs, client chmod 0644.
- Repo sources read this session: `cmd/dcontext/list.go:63` (root `~/.dcontext/environments`), `internal/registry/env.go` (`EnvSchemaVersion = "1"`, no port/digest yet), `internal/contextops/reexec.go`, `internal/dockerops/client.go` (pinned host socket), `scripts/uat/{lib.sh,run.sh}` (isolated HOME/DOCKER_CONFIG, pre/post-clean filters), `Makefile` (test/test-e2e/test-all), `.planning/config.json`.
- `scripts/uat/run.sh` pre-flight/post-cleanup filters; `docker context create/rm` CLI 29.7.2 live semantics.

### Secondary (MEDIUM confidence)
- Docker CLI precedence rules (DOCKER_HOST vs --context) — PITFALLS.md (repo, prior milestone research).
- .planning research docs (STACK/ARCHITECTURE/FEATURES/PITFALLS) — D-01..D-17 locked context.

### Tertiary (LOW confidence)
- None — all architectural claims verified live or source-read this session.

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH — no new dependencies; every API source-read and most exercised live.
- Architecture: HIGH — the two-phase start, wait-ready, tag chain, and rollback were all run against real docker:29.7.2-dind this session.
- Pitfalls: HIGH — the two top risks (fixed 2376 bind, docker-proxy TLS reset) are observed failures, not hypotheticals.

**Research date:** 2026-08-13
**Valid until:** 2026-09-12 (dind entrypoint/cert logic stable for years; re-verify on Docker 30+ / dind entrypoint changes)
