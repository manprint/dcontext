# Stack Research

**Domain:** Go Docker CLI plugin — curated custom-image selection (`create --custom-image <name>`)
**Researched:** 2026-08-17
**Confidence:** HIGH

## Executive Summary

The `--custom-image` feature needs **no new downloaded dependency**. Manifest inspection, digest capture, and pull of arbitrary `ghcr.io` refs already work through the existing pinned-socket `dockerops.DistributionInspect` + `PullImage` path (SEC-03) — the daemon-side registry client resolves any host and handles ghcr's anonymous token auth transparently. The curated list is a code constant (explicit requirement: no config file). The only stack change worth making is promoting `github.com/distribution/reference` from indirect to direct dependency (v0.6.0, already in `go.mod`/`go.sum` → zero new modules) so unit tests can validate curated refs with the exact grammar the Docker CLI uses. Do NOT add go-containerregistry or any other registry SDK.

## Recommended Stack

### Core Technologies

| Technology | Version | Purpose | Why Recommended |
|------------|---------|---------|-----------------|
| `github.com/moby/moby/client` + `github.com/moby/moby/api` | v0.5.1 / v1.55.0 (existing, UNCHANGED) | `DistributionInspect` on arbitrary custom refs → manifest existence check + index digest capture | Already validated in-repo (`internal/dockerops/distribution.go`); the daemon `/distribution/{name}/json` endpoint is registry-agnostic — it resolves `ghcr.io` hosts and negotiates token auth (incl. ghcr anonymous flow) daemon-side, so the pinned-socket security invariant (SEC-03) is preserved with zero new code paths |
| `github.com/distribution/reference` | v0.6.0 (promote indirect → direct) | Parse/validate curated image refs (`ParseNormalizedNamed`) | Already an indirect dep of the docker/cli graph (go.mod v0.6.0) — promotion downloads nothing new. Same reference grammar the Docker CLI itself uses, so "valid ref" means the same thing to us and to the daemon. v0.6.0 is the latest published tag (GitHub API, verified 2026-08-17) |
| `github.com/spf13/cobra` | v1.10.2 (existing, UNCHANGED) | `--custom-image` flag + help listing | Flag plumbing and `--help` rendering already in place; the tested-image list is injected into the flag's usage string (or `Long`) at command-construction from the same curated-list constant — single source of truth, no help-formatting library |

### Supporting Libraries

| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| `github.com/distribution/reference` (as direct) | v0.6.0 | Unit-test assertion that every curated ref parses, is fully qualified (domain `ghcr.io`, tag present) | Test-time validation of the curated constant list; optional one-time startup assertion. NOT for parsing user input — the flag value is a curated *name* (map lookup), never an arbitrary ref |
| `opencontainers/go-digest` (existing direct) | v1.0.0 | Typed digest of `DistributionInspectResult.Descriptor.Digest` for `env.json` | Unchanged; custom path captures digest exactly like `ResolveTag` does today |

## Installation

```bash
# Only change: promote the already-present indirect dep to direct.
# go get moves it from the indirect block to the direct require block;
# no new modules are downloaded (already in go.sum).
go get github.com/distribution/reference@v0.6.0

# Optional sanity check after implementation:
go build ./... && go vet ./... && make test-all
```

Nothing else to install. No new runtime, dev, or test dependency beyond the promotion.

## Integration Points (how the stack maps to code)

1. **Curated list** — new small package (e.g. `internal/create/custom.go`): `map[string]string{ "dind-official-full": "ghcr.io/manprint/dind-official-full:latest", "dind-official-full-minimal": "ghcr.io/manprint/dind-official-full-minimal:latest" }` plus `Resolve(name) (ref string, err error)` returning a clear error naming the valid choices. Refs are compile-time constants; full refs stay internal.
2. **Resolution branch** — `create.Run` step 3: if `RunOptions.CustomImage != ""`, resolve via the curated map and capture the digest with the **existing** `dockerops.DistributionInspect` call on the full ref (reuses the `Distributor` seam from `tag.go`, or `HostOps.DistributionInspect` directly). No host-version chain, no implicit latest. Default path (`ResolveTag`) untouched.
3. **Pull** — existing `HostOps.PullImage` on the custom ref; identical progress/stderr handling.
4. **Version-mismatch warning** — step 11 logic (`envVersion` from the running env daemon vs `hostVersion`) works unchanged for custom images; `env.Version` in `env.json` records the curated name (or full ref) instead of a dind tag — design detail for the phase, not a stack decision.
5. **Help** — flag usage string composed from the curated map at `newCreateCommand()` build time; `--help` lists the flag + tested images. No new library.
6. **Multi-arch** — `DistributionInspectResult.Platforms` is already returned by the existing call; optional unit-test assertion only, not required.

## Alternatives Considered

| Recommended | Alternative | When to Use Alternative |
|-------------|-------------|-------------------------|
| Daemon `DistributionInspect` (existing) | `google/go-containerregistry` v0.21.9 (`pkg/v1/remote` + `authn`) | Only if the plugin must inspect/pull images **without a local daemon** (air-gapped clients, server-side tooling). Here the daemon is the whole point (SEC-03: all daemon traffic via pinned socket) |
| `distribution/reference` (promote, v0.6.0) | No validation at all | If the curated list were guaranteed by code review alone — but refs are the contract that makes `--help` honest and `DistributionInspect` calls meaningful; parse-asserting them in tests costs nothing |
| Curated list as code constant | Config file (JSON/YAML) or env var | If the image list must be user-editable without recompiling — explicitly out of scope for v1.3 (requirement: "no config files", curated + tested) |

## What NOT to Use

| Avoid | Why | Use Instead |
|-------|-----|-------------|
| `github.com/google/go-containerregistry` (ggcr) v0.21.9 | Full OCI distribution client: heavy dependency tree, its **own** auth path (`authn.DefaultKeychain` reads `~/.docker/config.json`), a second network path that bypasses the pinned-socket invariant (SEC-03), and documented breakage churn with docker's client module split (ggcr issue #2160, docker v29). It would duplicate what the daemon already does for manifest resolution + auth + pull | Existing daemon `DistributionInspect` + `PullImage` through the pinned host client |
| `regclient` / `containers/image` SDKs | Same class of problem as ggcr — standalone registry clients, unnecessary surface, same SEC-03 violation | Daemon-side calls |
| Image-list config file (JSON/YAML/TOML) or env-var list | Explicit v1.3 requirement; adds precedence/validation/migration burden; the list is curated and TESTED, so it must move with the binary | Go map constant + unit-test assertion |
| `distribution/reference` as runtime user-input validator | The flag value is a curated *name* (map key), never an arbitrary ref string — runtime parsing of user input would be dead code | Test-time (and optional startup) validation of the constant refs |
| New CLI/help-formatting library, cobra doc generation | Overkill; Cobra flag `Usage` string + `Long` covers the tested-image listing | Flag usage string built from the curated map |

## Version Compatibility

| Package A | Compatible With | Notes |
|-----------|-----------------|-------|
| `distribution/reference` v0.6.0 | docker/cli v29.7.2, moby/moby/client v0.5.1 | Already in the module graph as indirect (resolved via the docker dependency tree) — proven build-compatible; promotion is mechanical |
| ghcr.io public images | Any modern daemon (plugin requires 27+) | Anonymous pull/inspect works without `docker login` (GitHub Container Registry docs). Known host-side failure mode: **stale** `docker login ghcr.io` credentials cause `denied` even for public images — user-facing symptom, fix `docker logout ghcr.io`; not a stack issue |

## Confidence Notes

- HIGH: everything reuses validated in-repo capabilities (tag chain, DistributionInspect, PullImage, Cobra). The codebase itself is the strongest evidence.
- MEDIUM (web-verified, cross-checked): distribution/reference v0.6.0 = latest tag (GitHub API + pkg.go.dev); ghcr anonymous access for public images (GitHub docs + multiple corroborating sources); ggcr v0.21.9 current and its docker-v29 breakage (pkg.go.dev + ggcr issue).
- LOW-flagged: none affecting the recommendation.

## Sources

- Repository: `go.mod` (distribution/reference v0.6.0 indirect), `internal/dockerops/distribution.go`, `internal/create/tag.go`, `internal/create/create.go`, `cmd/dcontext/create.go`
- pkg.go.dev `github.com/distribution/reference` — ParseNormalizedNamed/ParseDockerRef/ParseAnyReference API, v0.6.0 — MEDIUM
- GitHub API `distribution/reference` tags — v0.6.0 is latest — HIGH (verified)
- GitHub docs, "Working with the Container registry" — public images accessible anonymously; digest via inspect/pull — MEDIUM
- pkg.go.dev `github.com/google/go-containerregistry` — v0.21.9 current — MEDIUM
- ggcr issue #2160 "docker v29.0.0 breaking changes" — client module-split breakage — MEDIUM
- Stack Overflow 74656167 — stale ghcr creds cause `denied` on public images — MEDIUM
- pkg.go.dev `github.com/moby/docker/client` — DistributionInspect exists in modern client line — MEDIUM

---
*Stack research for: dcontext v1.3 custom-image milestone*
*Researched: 2026-08-17*