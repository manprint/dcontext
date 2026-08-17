# Project Research Summary

**Project:** dcontext v1.3 custom-image milestone
**Domain:** Go Docker CLI plugin — curated custom-image selection (`create --custom-image <name>`)
**Researched:** 2026-08-17
**Confidence:** HIGH

## Executive Summary

dcontext v1.3 adds `create --custom-image <name>`, selecting from a built-in curated tested list of custom dind images (2 entries, `ghcr.io/manprint/*`, full refs internal to the mapping). This is a **narrow, seam-respecting feature**: the existing create pipeline is linear and ref-agnostic downstream of step 3 — `ResolveTag` (the host-version chain) is the only place version-chain knowledge lives, isolated behind the `Distributor` seam. All four research tracks agree the change is **one resolution branch at step 3 + one new `RunOptions.CustomImage` field + one flag**, with zero dockerops churn and no new downloaded dependency (the only stack change is promoting already-present `github.com/distribution/reference` v0.6.0 from indirect to direct).

The recommended approach: curated name→ref map as a code constant in a new pure package `internal/create/custom.go` (single source of truth for help, validation, and resolution); `RunOptions.CustomImage string` carries the curated *name* so full refs never cross the command-layer boundary; the step-3 branch inspects the full ref via the existing `DistributionInspect` and pulls via the existing pinned-socket `PullImage` (SEC-03 preserved); digest captured **post-pull** from the local image (`RepoDigests`), not pre-pull inspect; `env.json` records the actual env daemon version (not the ref's tag) and — recommended, additive/omitempty — an `Image` field for provenance.

Two critical pitfalls drive roadmap decisions. **(1) Import substitution:** `import.go:638` rebuilds env containers as `docker:<Version>-dind`, so a custom env (pm2, java, custom entrypoint) re-imports as *stock* dind — this must be resolved in requirements (add image ref to Env + import pulls by it; reject export/import of custom envs; or document substitution — only option (a) preserves behavior). **(2) Digest TOCTOU:** both curated refs are `:latest`; pre-pull inspect can record a digest for a manifest never pulled. Capture digest after pull (`PullImageState` → `RepoDigests`) and prefer versioned tags (1.0.3 exists, verified live) or digest-pinned refs in the map. Secondary realities: the pairing warning fires on **every** custom create (29.7.2 dockerd vs host-20 daemon) so the custom UAT must not copy t-09's version-equality assertion; help must stay no-daemon/byte-stable (HLP-06); UAT pulls ~750 MB+ from ghcr per run, needing pre-flight checks and an explicit clean-host residue policy.

## Key Findings

### Recommended Stack

No new downloaded dependency. Everything reuses validated in-repo capability (DistributionInspect, PullImage, Cobra, pinned host client). Promote `distribution/reference` indirect→direct for test-time validation of curated refs with the exact grammar the Docker CLI uses. Do **not** add go-containerregistry or any registry SDK (own auth path, second network route, violates SEC-03).

**Core technologies:**
- `github.com/moby/moby/client` + `api` (v0.5.1/v1.55.0, UNCHANGED): `DistributionInspect` on arbitrary refs — daemon-side registry client resolves ghcr hosts + anonymous token auth; preserves pinned-socket invariant with zero new code paths
- `github.com/distribution/reference` (v0.6.0, promote indirect→direct): parse/validate curated refs in tests; zero new modules (already in go.sum); same grammar as Docker CLI
- `github.com/spf13/cobra` (v1.10.2, UNCHANGED): `--custom-image` flag; tested-image list injected into flag usage string from the same curated-map constant

**Avoid:** `google/go-containerregistry`, `regclient`, `containers/image` (standalone registry clients, SEC-03 violation); config-file image lists (explicit requirement: code constant); runtime user-ref parsing (flag value is a curated name, map lookup only).

### Expected Features

**Must have (table stakes):**
- `--custom-image` flag visible in `create --help` with tested list (side-effect-free, HLP-06)
- Unknown name → hard error listing valid choices, pre-mutation, non-zero exit (D-31, exact case-sensitive match)
- Custom branch: curated ref used as-is, host-version chain skipped; `ServerVersion` kept for mismatch warning
- Digest captured after pull, persisted in `env.json` `digest` (existing D-35 field)
- Version-mismatch warning preserved (stderr, non-blocking); version = recorded actual env daemon version
- Default behavior unchanged when flag absent (backward compat)
- Automated unit + UAT coverage incl. dedicated custom-image scenario (project hard contract)

**Should have (competitive):**
- Curated TESTED list, refs internal — no supply-chain surprise, distinguishes from `docker run` arbitrary refs
- Digest pinned at create time — reproducibility under mutable `:latest`
- Custom path decoupled from host-version chain — envs creatable even when chain resolution would fail
- env.json optional `Image` field (additive, omitempty, no schema bump) — provenance traceability (recommended)

**Defer (v2+):**
- Shell completion for flag values (P2 — trivial once map exists)
- `Did you mean` suggestions (P3 — only if UAT shows typo friction)
- More curated images / curation metadata (v2+ — each image needs a test gate)

**Anti-features (rejected):** arbitrary `--image <full-ref>` input; user-extensible config file; fuzzy/partial matching; interactive prompt; implicit `latest` fallback; exposing full refs in help/list.

### Architecture Approach

Branch at the existing step-3 resolution seam — not a pipeline fork, not a resolver interface hierarchy (two modes is a branch, revisit at three). Curated map lives in `internal/create/custom.go` (image-domain knowledge, same home as `tag.go`), not the command layer. `RunOptions.CustomImage` passes the curated name only; resolution + digest capture stay in one place (Run step 3). Command layer validates early for fast pre-lock errors; Run re-validates (defense in depth, D-31 pattern). `env.json` Version = actual env daemon version on both paths (behavior-identical on default path, only honest value on custom path); optional additive `Image` field via the A3/D-34 omitempty precedent.

**Major components:**
1. `internal/create/custom.go` (NEW) — curated name→ref map + `CustomImageRef` + `CustomImageNames`; pure, unit-testable, sorted names
2. `internal/create/create.go` (MODIFIED) — `RunOptions.CustomImage` field; step-3 branch; `imageRef` construction; recordedVersion restructure
3. `cmd/dcontext/create.go` (MODIFIED) — `--custom-image` flag, early validation, dynamic help listing
4. `internal/registry/env.go` (MODIFIED, optional) — additive `Image string` omitempty field, no schema bump
5. `internal/dockerops/*`, `tag.go`, `contextops`, `write.go`/`lock.go` (UNTOUCHED) — all ref-string-agnostic

### Critical Pitfalls

1. **Import rebuilds custom envs as stock docker:dind** (CRITICAL) — `import.go:638` derives image from `Version` alone; "Version uniquely identifies the image" breaks for custom envs. Decide in requirements: (a) add image ref to Env + import pulls by recorded ref verbatim (only behavior-preserving option), (b) reject export/import of custom envs, (c) document substitution. Phase 11 decision, Phase 12 implementation.
2. **latest-tag digest TOCTOU** (CRITICAL) — pre-pull inspect can record a digest never pulled; `:latest` moves undermine "tested" claim. Capture digest **post-pull** from local image (`RepoDigests`); prefer versioned tags (1.0.3) or digest-pinned refs; document multi-arch digest semantics (index vs platform manifest).
3. **Pairing warning fires on every custom create** — curated images run dockerd 29.7.2 vs host-20; mismatch is the default state, not an exception. Custom UAT must assert warning-present + recorded 29.7.2, NOT t-09's version-equality; warn on vfs, never assert (inherited v1.0 rule).
4. **Unknown-name validation** — must fail loudly with valid choices before locks/ports/pull (D-31); never silently fall back to default image; test with panic-on-call fake Host.
5. **Help must stay no-daemon/byte-stable** — HLP-06: static names from the in-code map; extend help-matrix UAT under isolated HOME/no-daemon.
6. **e2e registry/clean-host** — UAT pulls ~750 MB+ from ghcr per run; pre-flight reachability check (never silently skip), one pull per variant, explicit residue policy (owned-marker `docker rmi` or documented acceptance), prefer versioned tag in tests.
7. **Bootstrap 30s cert window** — custom entrypoint layers pm2 startup after socket-ready; verify both images produce certs well inside 30s on the real host-20 machine; keep force-remove-on-certs design.
8. **Security/trust** — curated images run `--privileged` + host network; entrypoint source review is the vetting evidence (done for both, record it); optionally assert listener set post-boot; digest-pin closes the "vetted ≠ pulled" gap.
9. **pm2 never supervises the env daemon** — `exec` dispatch bypasses the interactive branch; docs must not promise pm2 supervision; rely on docker stop/start.
10. **Two divergent entrypoint scripts** — full vs minimal differ (`dev-entrypoint.sh` vs `dev-entrypoint-minimal.sh`); UAT must exercise both variants; vetting applies per-image.

## Implications for Roadmap

Phase numbering continues from existing ROADMAP.md (next phase = 11). The pitfall-to-phase mapping, build order, and dependency structure converge on three phases:

### Phase 11: Requirements & Design Decisions (custom-image core contract)
**Rationale:** Two decisions MUST be locked before any code: the import-substitution schema policy (P1) and the digest/tag-pin policy (P2). Both gates on Phase 12's implementation shape. Also grounds the flag/map/help contract (P4, P5).
**Delivers:** Curated map contract (2 names, internal refs, pin decision: versioned tags 1.0.3 recommended), Env schema decision (additive `Image` field — recommended), flag validation + help-listing requirements, vetting record for both entrypoints (P8 evidence), pm2 docs wording (P9), digest capture point (post-pull `RepoDigests`, P2), stale-pidfile restart decision (P11).
**Addresses:** FEATURES.md P1 items (flag, map, validation, help) as requirements; pin policy (P2); import policy (P1).
**Avoids:** P1 (import substitution decided pre-code), P4 (validation contract), P5 (help no-daemon contract), P8 (unvetted images), P9 (pm2 promises).

### Phase 12: Core Implementation (resolution branch + digest capture)
**Rationale:** Build order from ARCHITECTURE.md: leaf changes first, no ordering constraints between them; dockerops never touched. Custom path reuses every seam verbatim — well-documented patterns, no new research needed.
**Delivers:** `internal/create/custom.go` (map + lookups + unit tests), `RunOptions.CustomImage` + step-3 branch + recordedVersion restructure (create.go), additive `Image` field + scan/write test (env.go), `--custom-image` flag + pre-lock validation + dynamic help (cmd/dcontext), post-pull digest capture seam (`PullImageState` → `RepoDigests`), import path honoring recorded ref (P1 fix).
**Addresses:** All FEATURES.md P1 implementation items; ARCHITECTURE.md components 1-4 + import integration.
**Avoids:** P2 (post-pull capture), P3 (recordedVersion = actual env version, not host), P7 (bootstrap timing verification on real host), P8 (listener assertion decision).

### Phase 13: UAT / e2e (custom-image scenario + help matrix)
**Rationale:** Depends on all of Phase 12; gates on the project's automated-acceptance contract. The custom scenario is genuinely new territory (first external-registry dependency in the suite) and needs its own assertions, not t-09 copies.
**Delivers:** `scripts/uat/t-XX-custom-image.sh` self-cleaning scenario: create with **both** names, assert env running + env.json digest (`sha256:` prefix)/version (29.7.2) + warning-present on stderr, unknown-name error exit non-zero, `--help` lists both names under no-daemon/isolated HOME (HLP-06 matrix extension), stop→start lifecycle clean shutdown (P9/P11), export→import roundtrip asserting image identity (P1 verification), bootstrap timing implicit (P7), runner PRE-FLIGHT ghcr reachability + POST-CLEANUP residue policy (P6).
**Addresses:** FEATURES.md UAT/help-matrix items; PITFALLS.md P3, P6, P10 (both variants), P11 verification.
**Avoids:** P3 (inverted assertions), P6 (offline/rate-limit/residue), P10 (minimal-variant coverage gap).

### Phase Ordering Rationale

- **Decisions precede code:** P1 (import substitution) and P2 (digest pinning) change what Phase 12 builds — both are requirements-phase decisions, verified live against GHCR (versioned tags exist) and source (`import.go:638`).
- **Leaf-first build order:** custom.go → create.go → env.go → cmd → e2e respects the create→dockerops→registry dependency structure; dockerops is provably untouched (all ref-string-agnostic).
- **UAT last, own assertions:** the custom scenario cannot reuse t-09 (version pairing inverted by design); it also owns the only network-dependent work (ghcr pulls), so it lands after the plugin behavior is stable.

### Research Flags

Phases likely needing deeper research during planning:
- **Phase 11:** import-substitution schema policy (Env field vs reject vs document — product decision with data-fidelity stakes) and digest semantics (index vs platform manifest; RepoDigests behavior) — both need requirements-phase research.
- **Phase 13:** ghcr rate limits / offline CI behavior + clean-host residue policy + bootstrap 30s margin on the real host-20 machine — needs empirical verification, not just pattern reuse.

Phases with standard patterns (skip research-phase):
- **Phase 12:** everything reuses validated in-repo seams (DistributionInspect, PullImage, Cobra flag/help, fake HostOps in create_test.go); architecture research is HIGH-confidence code-reading.

## Confidence Assessment

| Area | Confidence | Notes |
|------|------------|-------|
| Stack | HIGH | In-repo capability reuse is code-verified; version compatibility proven by existing go.mod graph; web-verified v0.6.0 = latest tag |
| Features | MEDIUM-HIGH | Codebase-grounded behavior HIGH; ecosystem conventions (help/validation style, RepoDigests semantics) MEDIUM, websearch-verified |
| Architecture | HIGH | Direct reading of canonical pipeline, seams, env.json schema; feature touches exactly two seams + one field |
| Pitfalls | HIGH | Live registry inspection of both images' configs + entrypoints; official dockerd-entrypoint.sh read; source-referenced import substitution |

**Overall confidence:** HIGH

### Gaps to Address

- **Import policy (P1) is an open product decision** — only option (a) preserves behavior; must be chosen in requirements before Phase 12. No research can decide this; the user owns it.
- **Digest semantics for multi-arch** — index digest vs platform manifest digest; consumers treat digest as opaque so consistency matters more than level. Decide in Phase 11, verify in Phase 13 (two identical creates → identical digest).
- **Bootstrap 30s margin unverified on target hardware** — both images verified structurally (certs generate before dockerd starts) but empirical timing on host-20 kernel is Phase 12/13 work.
- **env.json `Image` field optional** — recommended (closes import traceability + list debuggability) but not required by milestone text; confirm scope in requirements.
- **Host-version read failure on custom path** — recommend best-effort (omit warning, proceed); open decision, flag for Phase 11.

## Sources

### Primary (HIGH confidence)
- Repository code: `internal/create/create.go` (pipeline steps 1-12, RunOptions, resolverDistributor), `internal/create/tag.go` (ResolveTag/chainCandidates), `internal/dockerops/distribution.go` (DistributionInspect, ErrTagNotFound), `internal/dockerops/pull.go` (PullImage, PullImageState), `internal/dockerops/dind.go`, `internal/registry/env.go` (Env schema, D-02/D-34), `internal/lifecycle/import.go:638`, `cmd/dcontext/create.go`, `go.mod`
- Live GHCR registry API (2026-08-17): tag lists + image config blobs + entrypoint layers for `manprint/dind-official-full` and `dind-official-full-minimal`
- docker-library/docker `master/29/dind/dockerd-entrypoint.sh` (cert idempotency, client-key 0644)
- Decisions: D-02/D-05/D-22/D-23/D-25/D-26/D-28/D-29/D-31/D-34/D-35, A3, SEC-02/SEC-03, HLP-06/07

### Secondary (MEDIUM confidence)
- pkg.go.dev: `distribution/reference` v0.6.0 (ParseNormalizedNamed), `go-containerregistry` v0.21.9, moby client DistributionInspect — verified via web
- GitHub API: distribution/reference tags — v0.6.0 latest (verified)
- GitHub docs "Working with the Container registry" — anonymous access to public images; digest via inspect/pull
- ggcr issue #2160 (docker v29 client module-split breakage)
- Docker docs "Image digests" + moby#22011 (RepoDigests only for registry-pulled images; Image ID ≠ manifest digest)
- cobra#1081 / pflag#236 (no native choices-in-help); docker CLI error style; create-vite/devcontainer curated-preset conventions
- Stack Overflow 74656167 (stale ghcr creds → `denied` on public images)

### Tertiary (LOW confidence)
- None affecting recommendations; all flagged uncertainties are empirical timing (bootstrap 30s) or product decisions (import policy), not source-quality issues.

---
*Research completed: 2026-08-17*
*Ready for roadmap: yes*