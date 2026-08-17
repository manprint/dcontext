# Phase 12: Create Pipeline Branch and CLI Surface - Research

**Researched:** 2026-08-17
**Domain:** Go — create pipeline branch (custom-image resolution + post-pull digest capture), cobra CLI flag surface, env.json schema extension, import ref honoring
**Confidence:** HIGH

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions

#### Digest Capture (post-pull)
- **D-49:** Custom path captures digest POST-pull from the local image (`RepoDigests`, via `PullImageState`) and persists it in env.json `digest` (CIM-05); a pull yielding no RepoDigests fails closed with rollback (D-41 invariant — empty digest must not reach env.json).
- **D-50:** Default path (flag absent) keeps the existing pre-pull `DistributionInspect` digest source — byte-identical default behavior (CIM-14); default pipeline and tests keep passing unchanged.

#### Version-Mismatch Warning (custom path)
- **D-51:** Custom path preserves the non-blocking stderr warning comparing env daemon version vs host version (informative — custom image is not host-paired; CIM-07).
- **D-52:** Fails safe on the custom path: host-version read failure → omit warning, proceed (no abort — the warning can't be computed; D-47).

#### env.json Image Field (provenance)
- **D-53:** env.json gains additive, omitempty `Image` field recording the curated image identity; written on the custom path only (D-46, no schema bump, D-34 precedent). Default path leaves `Image` empty.
- **D-54:** Import of a custom environment rebuilds by the recorded `Image` ref verbatim (no `docker:<Version>-dind` substitution; CIM-12). Legacy archives without `Image` fall back to `docker:<Version>-dind` (D-37, backward compatible).

#### CLI Surface (flag + validation)
- **D-55:** Flag is `--custom-image <name>` on `create` (CIM-01); an absent flag keeps host-version-paired dind behavior unchanged (CIM-14).
- **D-56:** Dual validation placement (D-31, mirroring `ValidateName`): cmd-layer pre-check (cheap, pre-lock, pre-mutation) + `create.Run` top-of-function re-validation (defense in depth for programmatic callers).
- **D-57:** Validation precedence fixed: `--custom-image` name validated first (cheap, no daemon), then env-name validation (CIM-10).
- **D-58:** `create --help` lists the `--custom-image` flag and tested names sourced from `CustomImageNames()` (same map — no drift); help remains side-effect-free (no daemon contact, no registry query, no locks, no mutation — HLP-06, D-44).

### Claude's Discretion
- Whether the custom-path digest capture is implemented by extending `HostOps.PullImage` to return `ImageState` or adding a new `PullImageState`-style seam; the exact `HostOps`/`create.go` branch shape.
- Exact wording of the custom-path stderr warning and help text (within the locked shapes above).
- Whether `env.Image` stores the full ref or the curated name+tag form (full ref recommended — provenance).

### Deferred Ideas (OUT OF SCOPE)
- Shell completion for `--custom-image` values (`RegisterFlagCompletionFunc` over the map) — FUT-CIM-01.
- "Did you mean" suggestions on unknown names — not in scope.
- More curated images / user-extensible list via config file — FUT-CIM-04.
- `Image` provenance surfaced in `list`/`inspect` display — not in scope.
</user_constraints>

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| CIM-01 | `create --custom-image <name>` selects curated ref used as-is; absent flag keeps host-paired behavior | Pattern 2 (step-3 branch): custom = `CustomImageRef` full ref, no `ResolveTag`; default = existing chain, byte-identical; flag wired in Pattern 5 |
| CIM-04 | Custom path uses full ref as-is, skips host-version chain; `ServerVersion` best-effort only for warning | Pattern 2 + Pattern 4: custom branch makes NO daemon call at resolution (pure map lookup); best-effort host read deferred to step 11 |
| CIM-05 | Digest captured post-pull from `RepoDigests`, persisted in env.json `digest`; empty → fail closed + rollback | Pattern 3: `PullImageState` (existing `[VERIFIED: dockerops.go:137-142]`) → RepoDigests extraction → fail-closed before any container mutation |
| CIM-06 | env.json records actual env daemon version on both paths; custom = real version, not host-paired tag | Pattern 4: custom `recordedVersion = envVersion` always (D-48); default keeps `tag`-then-actual semantics unchanged |
| CIM-07 | Version-mismatch warning preserved, non-blocking; fails safe when host version unreadable on custom path | Pattern 4: single warning block; custom path warns iff best-effort host read succeeded AND differs; failure → omit + proceed (D-52) |
| CIM-09 | `create --help` shows flag + tested names from same map; side-effect-free | Pattern 5: usage string built at command construction from `create.CustomImageNames()` — pure map read, no daemon (HLP-06); help_test.go pattern verified `[VERIFIED: cmd/dcontext/help_test.go:9-47]` |
| CIM-10 | Validation precedence: custom-image first, then env-name (D-57) | Pattern 5: cmd RunE order Guard → `ValidateCustomImage` → `ValidateName`; `Run` top order `ValidateCustomImage` → `ValidateName` (Pattern 2 note) |
| CIM-11 | env.json additive omitempty `Image` field; no schema migration | Pattern 6: `Env` struct + `json:"image,omitempty"` (D-34 precedent `[VERIFIED: env.go:44-46]`); schema stays `"1"` |
| CIM-12 | Import rebuilds by recorded `Image` ref verbatim; legacy fallback `docker:<Version>-dind` | Pattern 6: `imageReference` change `[VERIFIED: import.go:638]` — single function fixes all 4 call sites (377, 493, 555, 584) |
| CIM-13 | Export→import roundtrip preserves image identity and digest | Pattern 6: archive `readAuthoritativeEnv` unmarshals full `Env` struct `[VERIFIED: archive.go:868-888]` — `Image` flows through Pack/Inspect automatically; digest-mismatch check `verifyImageState` `[VERIFIED: import.go:620-636]` matches post-pull RepoDigests |
| CIM-14 | Default behavior unchanged when flag absent; existing tests keep passing | Pattern 2 + Pattern 3: branch is exclusive (custom XOR default); default path keeps `PullImage` (not `PullImageState`), pre-pull digest, empty `Image`; regression tests enumerated in Code Examples |
| CIM-15 | Full safety pipeline preserved: TLS, port, locks, write-ahead rollback, stderr-only | No pipeline reordering: D-28 write-ahead order intact on both paths (Pattern 3 addresses the only tension — digest unknown at creating-write on custom path); rollback function, ownership records, and stderr discipline unchanged |
| CIM-17 | Unit tests cover map, exact-match validation, resolution branch, post-pull digest capture, env Image field, unchanged default path | Code Examples: fake `PullImageState`, custom success/fail-closed/warning-omitted tests, byte-identical default regression, cmd-layer help + validation-order tests |

</phase_requirements>

## Summary

Phase 12 wires the Phase 11 curated map (`internal/create/custom.go`, shipped) into the create pipeline and CLI. Six discrete changes, all at verified seams: (1) `create.HostOps` gains `PullImageState` (production `dockerops.Host` already implements it — the seam is a one-line interface addition plus a fake method), (2) `create.Run` step 3 branches custom-vs-default (custom = pure `CustomImageRef` lookup, no daemon call; default = existing `ServerVersion` + `ResolveTag`, byte-identical), (3) the custom path's step-6 pull uses `PullImageState` and persists the extracted RepoDigests digest into env.json with fail-closed on empty, (4) `Env` gains `Image string \`json:"image,omitempty"\`` written on the custom path only, (5) `imageReference` in import.go honors `env.Image` verbatim with the legacy fallback, and (6) the cmd layer adds `--custom-image` with dual validation in the locked order. The version-mismatch warning is preserved on both paths; on the custom path the host-version read is best-effort (fail → omit warning, proceed).

No new dependencies. No pipeline reordering. The default path is byte-identical by construction: the branch is exclusive, default resolution/pull/write code is untouched, and the only interface addition is additive (`PullImageState` is never called on the default path). The one subtle design point — the D-28 write-ahead creating-write happens BEFORE the pull, so the post-pull digest is not known at that write — is resolved by relying on the existing `omitempty` on `Digest` (the field is absent, not empty, in the transient creating state) plus an immediate digest-persisting rewrite right after a successful pull, so any crash after the pull leaves a digest-carrying creating state.

**Primary recommendation:** Add `PullImageState` to `create.HostOps` (not a type assertion, not a `PullImage` signature change — keeps the default path calling plain `PullImage`), branch step 3 on `opts.CustomImage != ""`, extract the digest from `RepoDigests` via `strings.Cut` at `@` with fail-closed, store the full curated ref in `env.Image`, and honor it in `imageReference` with the locked fallback. Default-path byte-identity is protected by tests that assert `PullImageState` is never invoked and `Image` stays empty when the flag is absent.

## Key Decisions — Implementation Shapes

| Decision | Implementation Shape (recommended) | Seam |
|----------|-------------------------------------|------|
| D-49 (post-pull digest) | `opts.Host.PullImageState(ctx, imageRef, opts.Stderr)` on custom path; extract `strings.Cut(rd, "@")` digest from `RepoDigests`; empty/absent → `rollback` before any container mutation | `create.HostOps` + step 6 |
| D-50 (default byte-identical) | Default path keeps `PullImage` + `DistributionInspect` digest (steps 3/6 untouched); `PullImageState` never called on default | step 3/6 branch |
| D-51 (warning preserved) | Single step-11 warning block; custom path warns iff best-effort host read succeeded and `envVersion != hostVersion`; same warning text both paths | step 11 |
| D-52 (warning fails safe) | Custom path: `if sv, err := opts.Host.ServerVersion(ctx); err == nil { … }` — error → skip warning, proceed | step 11 |
| D-53 (Image field) | `Image string \`json:"image,omitempty"\`` in `Env`; set to the full curated ref at env-construction (step 5), custom path only | `internal/registry/env.go` |
| D-54 (import honors) | `imageReference`: `if env.Image != "" { return env.Image }; return "docker:" + env.Version + "-dind"` | `import.go:638` |
| D-55 (flag) | `cmd.Flags().StringVar(&customImage, "custom-image", "", usage)` — no shorthand (Phase 11 specifics); `usage` lists `create.CustomImageNames()` | `cmd/dcontext/create.go` |
| D-56 (dual validation) | cmd RunE: `ValidateCustomImage` pre-lock, pre-mutation; `Run` top-of-function re-validation (same placement as `ValidateName` `[VERIFIED: create.go:136-139]`) | both layers |
| D-57 (precedence) | Both layers: custom-image check BEFORE `ValidateName`; `Guard` stays first in cmd layer | both layers |
| D-58 (help, side-effect-free) | Usage string built at command construction from `create.CustomImageNames()` — pure map read, no daemon/locks/mutation | `cmd/dcontext/create.go` |

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| Post-pull digest capture (custom path) | create.Run (domain pipeline) | dockerops.Host (daemon surface) | The pull happens inside `Run` step 6 under the write-ahead/rollback umbrella; `PullImageState` is the existing production seam `[VERIFIED: dockerops.go:137-142]` |
| Resolution branch (custom vs default) | create.Run step 3 (domain) | — | Single branch point owns resolution knowledge: custom = pure map lookup, default = host-version chain (tag.go) |
| Flag + help + pre-check | cmd/dcontext (CLI) | internal/create (names source) | Cobra lives only in cmd layer (D-17); `CustomImageNames()` is a pure map read — no daemon contact (HLP-06) |
| Validation (dual) | cmd pre-check + create.Run re-check | — | D-31/D-56 pattern mirrors `ValidateName` placement `[VERIFIED: cmd/dcontext/create.go:48]` + `[VERIFIED: create.go:136-139]` |
| env.json `Image` schema | internal/registry (storage schema) | create.Run (writer) | Schema field lives with `Env`; only the custom path writes it (D-53) |
| Import rebuild by recorded ref | lifecycle/import.go (domain) | — | `imageReference` is the single substitution site; changing it fixes preflight, normal, and force import `[VERIFIED: import.go:377,493,555,584]` |
| Export→import roundtrip fidelity | internal/archive (archive) | registry.Env (schema) | `readAuthoritativeEnv` unmarshals the full `Env` struct — `Image` flows automatically `[VERIFIED: archive.go:868-888]`; no archive change needed |

## Standard Stack

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| Go stdlib (`strings`, `fmt`) | go 1.25.9 (toolchain 1.26.1) | `strings.Cut` digest extraction, error/usage construction | Already imported by both packages; `strings.Cut` is the idiomatic split `[VERIFIED: go.mod]` |
| `github.com/spf13/cobra` | v1.10.2 | Flag registration + help rendering | Already direct; flag precedent `cmd.Flags().BoolVar` `[VERIFIED: cmd/dcontext/export.go:50]` |
| `github.com/moby/moby/client` | v0.5.1 | `PullImageState`/`ServerVersion` (already on `dockerops.Host`) | No new dependency — the seam exists `[VERIFIED: dockerops.go:137-142]`; `create` already imports `dockerops` `[VERIFIED: create.go:14]` |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| (none new) | — | — | No runtime dependency changes; `distribution/reference` stays test-only (Phase 11 promotion) |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| Add `PullImageState` to `create.HostOps` | Type-assert `opts.Host.(interface{ PullImageState(...) })` like lifecycle's `ImageHost` `[VERIFIED: lifecycle.go:83-88]` | Type assertion is runtime-checked with a manual fallback error; direct interface addition is compile-enforced. `create.HostOps` is local to the create package with exactly two implementers (`dockerops.Host` + test fake) — direct addition is clean and forces the fake update |
| Add `PullImageState` to `create.HostOps` | Change `PullImage` to return `ImageState` | Breaks D-50: the default path would gain an extra `InspectImage` daemon call (behavior change). Keep `PullImage` as-is; custom path calls the new method |
| Store curated name+tag in `env.Image` | Full ref `ghcr.io/manprint/dind-official-full:1.0.3` | Full ref is self-contained provenance (immutable identity, no map lookup needed at import). Import honors verbatim → must be a complete ref. Recommended: full ref |

**Installation:** none — no new packages. Phase 12 is code-only on the existing graph.

**Version verification:** all dependencies already direct in `go.mod` (cobra v1.10.2, moby client v0.5.1, distribution/reference v0.6.0) — `[VERIFIED: go.mod]`. Nothing to install or promote.

## Package Legitimacy Audit

| Package | Registry | Age | Downloads | Source Repo | Verdict | Disposition |
|---------|----------|-----|-----------|-------------|---------|-------------|
| (none new) | — | — | — | — | — | Phase 12 installs no external packages |

**Packages removed due to [SLOP] verdict:** none
**Packages flagged as suspicious [SUS]:** none
**Packages tagged [ASSUMED]:** none

All libraries used by Phase 12 (cobra, moby client, stdlib) are already direct, hash-anchored dependencies of the shipped project (Phase 11 audit precedent: `distribution/reference` v0.6.0 OK — Go modules have no npm-style telemetry; real provenance is the `go.sum` anchor `[CITED: 11-RESEARCH.md Package Legitimacy Audit]`).

## Architecture Patterns

### System Architecture Diagram

```
create --custom-image <name> <env-name>
   │  cmd/dcontext/create.go
   │  Guard ──► ValidateCustomImage (D-57 first) ──► ValidateName
   │  ──► locks ──► newPinnedHost ──► create.Run(RunOptions{CustomImage})
   ▼
create.Run  (internal/create/create.go)
   │  1. ValidateCustomImage (if set) → ValidateName        (D-56 re-check)
   │  2. pre-checks (dir/container/context)
   │  3. RESOLUTION BRANCH (D-49/D-50)
   │       custom: imageRef = CustomImageRef(name)  [pure, no daemon]
   │       default: ServerVersion → ResolveTag → imageRef = "docker:"+tag+"-dind"
   │  4. port alloc + reserve
   │  5. write-ahead env.json(creating):  Env{Digest: <default: known | custom: omitted>, Image: <custom: full ref | default: "">}
   │  6. PULL BRANCH
   │       custom: PullImageState → RepoDigests → digest (fail-closed on empty)
   │               → rewrite env.json(creating) with digest        [D-41]
   │       default: PullImage (unchanged)                          [D-50]
   │  7. bootstrap certs (unchanged)  8. context create (unchanged)
   │  9. env container (unchanged)   10. wait-ready (unchanged)
   │  11. Verify → env.Version = ACTUAL (custom always; default on mismatch)
   │       warning iff host version readable AND differs (D-51/D-52)
   │       → env.json(running): Version, Status, Digest, Image
   │  12. success line (stderr)
   ▼
env.json  (registry.Env: + Image, omitempty, D-53)
   ▼
export ──► archive Pack: readAuthoritativeEnv reads env.json verbatim
   ▼
import ──► imageReference(env): env.Image verbatim, else "docker:"+Version+"-dind" (D-54)
            preflightImage → verifyImageState (digest-mismatch check, D-38)
```

### Pattern 1: HostOps `PullImageState` Addition (compile-enforced seam)

**What:** Add `PullImageState(ctx, ref, w) (dockerops.ImageState, error)` to the `create.HostOps` interface. Production `dockerops.Host` already implements it `[VERIFIED: dockerops.go:137-142]`; the test fake gains one method. `PullImage` stays for the default path (D-50 — never call the state variant there: the extra `InspectImage` is a behavioral change).

**When to use:** Any interface that needs a pull-then-inspect composite. This mirrors lifecycle's `ImageHost` shape `[VERIFIED: lifecycle.go:83-88]` but as a direct interface method because `create.HostOps` is local (2 implementers) — compile-enforced, no runtime type assertion.

**Verbatim current interface** `[VERIFIED: internal/create/create.go:44-51]`:
```go
type HostOps interface {
	ServerVersion(ctx context.Context) (client.ServerVersionResult, error)
	DistributionInspect(ctx context.Context, ref string) (client.DistributionInspectResult, error)
	PullImage(ctx context.Context, ref string, w io.Writer) error
	RunContainer(ctx context.Context, cfg client.ContainerCreateOptions) (string, error)
	RemoveContainer(ctx context.Context, id string) error
	ContainerExists(ctx context.Context, name string) (bool, error)
}
```

**Recommended addition:**
```go
	PullImage(ctx context.Context, ref string, w io.Writer) error
	PullImageState(ctx context.Context, ref string, w io.Writer) (dockerops.ImageState, error)
```

### Pattern 2: Step-3 Resolution Branch (custom vs default)

**What:** Branch on `opts.CustomImage != ""`. Custom: pure `CustomImageRef` map lookup — NO daemon call at resolution (CIM-04: "skips the host-version tag chain; ServerVersion remains best-effort only for the warning"). Default: the existing fatal `ServerVersion` + `ResolveTag` block, verbatim.

**When to use:** The branch is the single place where resolution knowledge lives; both paths must produce the same `imageRef` contract consumed downstream (pull, bootstrap, env container configs `[VERIFIED: create.go:249,260,282]`).

**Verbatim current step 3** `[VERIFIED: internal/create/create.go:166-175]`:
```go
	// 3. Host version + resolved tag chain (D-35) — never implicit latest.
	sv, err := opts.Host.ServerVersion(ctx)
	if err != nil {
		return fmt.Errorf("read host version: %w", err)
	}
	hostVersion := sv.Version
	tag, digest, err := ResolveTag(ctx, resolverDistributor{opts.Host}, hostVersion)
	if err != nil {
		return err
	}
```
and `imageRef` `[VERIFIED: internal/create/create.go:195]`:
```go
	imageRef := "docker:" + tag + "-dind"
```

**Recommended shape:**
```go
	// 3. Resolution branch (D-49/D-50): custom path uses the curated ref
	// as-is (no host-version chain, no daemon contact at resolution);
	// default path keeps the host-version chain, byte-identical.
	var imageRef string
	digest := ""
	hostVersion := "" // default path only; custom path re-reads best-effort at step 11
	custom := opts.CustomImage != ""
	if custom {
		ref, ok := CustomImageRef(opts.CustomImage)
		if !ok {
			return ValidateCustomImage(opts.CustomImage) // D-56 defense in depth; unreachable after top-of-Run check
		}
		imageRef = ref
	} else {
		sv, err := opts.Host.ServerVersion(ctx)
		if err != nil {
			return fmt.Errorf("read host version: %w", err)
		}
		hostVersion = sv.Version
		var tag string
		tag, digest, err = ResolveTag(ctx, resolverDistributor{opts.Host}, hostVersion)
		if err != nil {
			return err
		}
		imageRef = "docker:" + tag + "-dind"
	}
```

`Run` top-of-function validation (before `ValidateName`, D-57) — verbatim current `[VERIFIED: internal/create/create.go:136-139]`:
```go
	// 1. Validation first — before ANY state mutation (D-31).
	if err := ValidateName(name); err != nil {
		return err
	}
```
becomes:
```go
	// 1. Validation first — before ANY state mutation (D-31). Custom-image
	// name first (D-57: cheap, no daemon), then env name.
	if opts.CustomImage != "" {
		if err := ValidateCustomImage(opts.CustomImage); err != nil {
			return err
		}
	}
	if err := ValidateName(name); err != nil {
		return err
	}
```

### Pattern 3: Post-Pull Digest Capture with Fail-Closed (custom path)

**What:** At step 6 the custom path calls `PullImageState` instead of `PullImage`; extracts the digest from `RepoDigests`; fails closed with rollback if empty; persists the digest into env.json immediately (still `"creating"`) so D-28 write-ahead ordering and the D-41 invariant ("empty digest must not reach env.json") both hold.

**Why the extra write:** D-28 locks env.json(creating) BEFORE the pull — the digest is unknown at the step-5 write. The `Digest` field is `omitempty` `[VERIFIED: env.go:45-46]`, so the transient creating write simply omits the field (empty digest never literally appears in JSON). Immediately after a successful pull, one extra `WriteEnv` persists the digest while still `"creating"` — a crash between pull and step 11 leaves a digest-carrying record. A pull yielding no RepoDigests → `rollback` (env.json stays `"creating"`, digest field absent — the documented D-29 recovery state).

**Verbatim current step 6** `[VERIFIED: internal/create/create.go:245-251]`:
```go
	if err := opts.Host.PullImage(ctx, imageRef, opts.Stderr); err != nil {
		return rollback(fmt.Errorf("pull %s: %w", imageRef, err))
	}
```

**Recommended shape:**
```go
	if custom {
		state, err := opts.Host.PullImageState(ctx, imageRef, opts.Stderr)
		if err != nil {
			return rollback(fmt.Errorf("pull %s: %w", imageRef, err))
		}
		d, ok := repoDigestOf(state.RepoDigests)
		if !ok {
			// D-41: fail closed — empty digest must not reach env.json.
			return rollback(fmt.Errorf("pull %s: no digest captured (RepoDigests empty)", imageRef))
		}
		digest = d
		env.Digest = digest
		if err := registry.WriteEnv(filepath.Join(envDir, "env.json"), env); err != nil {
			return rollback(fmt.Errorf("write env.json: %w", err))
		}
	} else {
		if err := opts.Host.PullImage(ctx, imageRef, opts.Stderr); err != nil {
			return rollback(fmt.Errorf("pull %s: %w", imageRef, err))
		}
	}
```

Digest extraction helper (stdlib only):
```go
// repoDigestOf returns the first RepoDigests entry's digest suffix
// ("ref@sha256:…" → "sha256:…"). ok=false when no entry carries a digest.
func repoDigestOf(rd []string) (string, bool) {
	for _, candidate := range rd {
		if _, d, ok := strings.Cut(candidate, "@"); ok && d != "" {
			return d, true
		}
	}
	return "", false
}
```
The suffix form matches what import's `verifyImageState` already accepts `[VERIFIED: internal/lifecycle/import.go:630-634]`:
```go
	for _, candidate := range state.RepoDigests {
		if candidate == digest || strings.HasSuffix(candidate, "@"+digest) {
			return nil
		}
	}
```

### Pattern 4: Unified Step-11 Version Recording + Warning (D-48/D-51/D-52)

**What:** One warning block for both paths. Default: `recordedVersion = tag`; warning when `envVersion != hostVersion` (hostVersion non-empty — fatal read at step 3). Custom: `recordedVersion = envVersion` always (D-48: actual env daemon version, never a host-paired tag); best-effort host read at step 11; warning only when the read succeeded AND versions differ; read failure → omit warning, proceed (D-52).

**Verbatim current step 11** `[VERIFIED: internal/create/create.go:293-301]`:
```go
	envVersion, driver, err := opts.Verify.Verify(ctx, port, certDir)
	if err != nil {
		return rollback(fmt.Errorf("verify environment: %w", err))
	}
	recordedVersion := tag
	if envVersion != hostVersion {
		fmt.Fprintf(opts.Stderr, "warning: env daemon version %s does not match host %s (recorded actual)\n", envVersion, hostVersion)
		recordedVersion = envVersion
	}
```

**Recommended shape (default path output byte-identical):**
```go
	envVersion, driver, err := opts.Verify.Verify(ctx, port, certDir)
	if err != nil {
		return rollback(fmt.Errorf("verify environment: %w", err))
	}
	recordedVersion := envVersion
	if !custom {
		recordedVersion = tag
	}
	if custom {
		// D-52: best-effort host read — failure omits the warning, never aborts.
		if sv, err := opts.Host.ServerVersion(ctx); err == nil {
			if sv.Version != envVersion {
				fmt.Fprintf(opts.Stderr, "warning: env daemon version %s does not match host %s (recorded actual)\n", envVersion, sv.Version)
			}
		}
	} else if envVersion != hostVersion {
		fmt.Fprintf(opts.Stderr, "warning: env daemon version %s does not match host %s (recorded actual)\n", envVersion, hostVersion)
		recordedVersion = envVersion
	}
```
Warning text unchanged on both paths (D-48 "warning text unchanged"; wording discretion reserved, see Open Questions). The vfs warning block `[VERIFIED: create.go:302-305]` stays untouched for both paths.

### Pattern 5: CLI Flag + Dual Validation (D-55/D-56/D-57/D-58)

**What:** `--custom-image` string flag (no shorthand — Phase 11 specifics) with a usage string listing `create.CustomImageNames()`; RunE order Guard → `ValidateCustomImage` (if set) → `ValidateName` → locks → host → `Run` with `CustomImage` passed through.

**Verbatim current RunE order** `[VERIFIED: cmd/dcontext/create.go:44-50]`:
```go
			if err := lifecycle.Guard(cmd.Context(), true); err != nil {
				return err
			}
			if err := create.ValidateName(args[0]); err != nil {
				return err
			}
```

**Recommended shape:**
```go
func newCreateCommand() *cobra.Command {
	var customImage string
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a dind environment",
		Long:  "Create environment with automatically allocated port and host-version-matched image (or a curated custom image via --custom-image). Name must use lowercase letters, digits, '.', '_' or '-' and be at most 63 characters.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := lifecycle.Guard(cmd.Context(), true); err != nil {
				return err
			}
			// D-57: custom-image validated first (cheap, no daemon), then env name.
			if customImage != "" {
				if err := create.ValidateCustomImage(customImage); err != nil {
					return err
				}
			}
			if err := create.ValidateName(args[0]); err != nil {
				return err
			}
			// … stateRoot/root, acquireCreateMutationLocks, newPinnedHost unchanged …
			return create.Run(cmd.Context(), root, args[0], create.RunOptions{
				Stderr:      cmd.ErrOrStderr(),
				Host:        host,
				Ctx:         cliCreateCtxOps{},
				CustomImage: customImage,
				PortReserve: func() (int, func(), error) {
					return registry.ReservePort(stateRoot)
				},
			})
		},
	}
	// D-58: names from the SAME map — built at construction, side-effect-free (HLP-06).
	usage := fmt.Sprintf("use a curated custom dind image instead of the host-version-paired one (choices: %s)", strings.Join(create.CustomImageNames(), ", "))
	cmd.Flags().StringVar(&customImage, "custom-image", "", usage)
	return cmd
}
```
`RunOptions` gains: `CustomImage string` (empty = default path). Flag precedent `[VERIFIED: cmd/dcontext/export.go:50]` (`cmd.Flags().BoolVar(&stdout, "stdout", false, …)`); imports `fmt` + `strings` added to `cmd/dcontext/create.go`.

### Pattern 6: env.Image Field + Import Honoring (D-53/D-54, CIM-11/12/13)

**What:** `Env` gains an additive omitempty field; the custom path sets it to the full curated ref at env construction; import's `imageReference` honors it verbatim with the locked legacy fallback; archive roundtrip carries it automatically.

**Verbatim `Env` tail** `[VERIFIED: internal/registry/env.go:44-46]`:
```go
	// Digest is the resolved dind image manifest digest (D-35).
	Digest string `json:"digest,omitempty"`
```
Add (and update the D-02+D-34 field-set doc comment):
```go
	// Image is the curated image ref the env was created from (D-53).
	// Written on the custom path only; empty on the default path.
	Image string `json:"image,omitempty"`
```
Set in `Run` step 5 on the custom path only (`env.Image = imageRef` when `custom`). Since the default path never sets it, `omitempty` keeps default env.json byte-identical.

**Verbatim substitution site** `[VERIFIED: internal/lifecycle/import.go:638]`:
```go
func imageReference(env registry.Env) string { return "docker:" + env.Version + "-dind" }
```
becomes:
```go
// imageReference returns the ref to pull for an imported env: the recorded
// curated image ref verbatim (D-54, custom envs), else the host-paired
// docker:<Version>-dind (D-37, legacy archives — backward compatible).
func imageReference(env registry.Env) string {
	if env.Image != "" {
		return env.Image
	}
	return "docker:" + env.Version + "-dind"
}
```
One function fixes all four call sites `[VERIFIED: import.go:377,493,555,584]` (normal import container, force-import old-container recreate, force-import new container, preflight pull). The digest-mismatch check (`verifyImageState` `[VERIFIED: import.go:620-636]`) then validates the recorded ref's digest as today — no new runtime validation needed (D-38: ref grammar is test-time only; the daemon rejects malformed refs at pull).

**Roundtrip (CIM-13):** archive `readAuthoritativeEnv` unmarshals the full `Env` struct `[VERIFIED: internal/archive/archive.go:868-888]` and `validateEnv` `[VERIFIED: archive.go:855-866]` only checks schemaVersion/name — an additive `Image` field passes and round-trips into `Inspection.Env` used by import. No archive change.

### Recommended Project Structure

```
internal/create/
├── create.go        # MODIFIED — RunOptions.CustomImage, HostOps + PullImageState, step-3 branch, step-6 branch, step-11 warning
├── create_test.go   # MODIFIED — fakeHost.PullImageState + custom-path tests + default byte-identical assertions
├── custom.go        # UNCHANGED — CustomImageRef/CustomImageNames/ValidateCustomImage (Phase 11)
├── tag.go           # UNCHANGED — ResolveTag stays default-path-only
internal/registry/
├── env.go           # MODIFIED — Env.Image field (additive, omitempty)
internal/lifecycle/
├── import.go        # MODIFIED — imageReference honors env.Image (one function)
cmd/dcontext/
├── create.go        # MODIFIED — --custom-image flag, validation order, RunOptions.CustomImage passthrough
├── help_test.go     # MODIFIED/EXTENDED — create --help shows flag + both names; side-effect-free
├── mutation_lock_test.go  # EXTENDED — custom-image validation-before-host construction order test
```

### Anti-Patterns to Avoid
- **Calling `PullImageState` on the default path:** adds an `InspectImage` daemon round-trip and a new failure point — breaks D-50 byte-identity. The branch must select the method, not both call sites.
- **Reading host version fatally on the custom path:** D-52 requires proceed-on-failure. Reusing the default step-3 fatal read for the custom path is the bug.
- **Recording `tag`/host-paired version as `env.Version` on the custom path:** poisons import (would derive stock `docker:<version>-dind` on legacy fallback) and lies about what runs (D-48, PITFALLS P3).
- **Writing the custom digest into the creating env.json via a non-omitempty field or empty string:** the field must stay absent until known; an explicit empty `"digest":""` violates D-41's letter. `omitempty` is already there — rely on it.
- **Hard-coding the two names in the usage string:** drift from the map is the classic help bug (CIM-02 single source of truth); always `strings.Join(create.CustomImageNames(), ", ")`.
- **A second validator or a pflag.Value type:** cobra has no native choices support `[CITED: cobra#1081, pflag#236]`; hand-rolling a `pflag.Value` duplicates `ValidateCustomImage`. Dual validation in RunE + Run is the established D-31 pattern.
- **`env.Image` storing the curated NAME:** import would need the map to resolve it and the name is not a pullable ref; the full ref is the self-contained identity (D-54 "verbatim").

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Pull-then-inspect digest capture | A new dockerops pull+inspect routine | Existing `dockerops.Host.PullImageState` `[VERIFIED: dockerops.go:137-142]` | Already shipped, used by import preflight `[VERIFIED: import.go:595]`; adding it to the interface is a one-liner |
| RepoDigests digest extraction | Regex/split logic over `"name@sha256:…"` | `strings.Cut(candidate, "@")` (stdlib) | Single delimiter, no regex; suffix form matches `verifyImageState`'s `HasSuffix(candidate, "@"+digest)` contract `[VERIFIED: import.go:630-634]` |
| Flag choices validation | Custom `pflag.Value` type | `ValidateCustomImage` in RunE + Run re-check (D-31 dual pattern) | Cobra has no native choices `[CITED: cobra#1081, pflag#236]`; the pure validator already ships (Phase 11) with test-pinned errors |
| Image identity in env.json | Deriving image from `Version` at import | `env.Image` field + verbatim honoring | The D-36/D-37/D-54 substitution policy exists precisely because Version-derivation breaks custom envs (PITFALLS P1) |

**Key insight:** Every "hard" part of this phase is already solved in-repo: the pull-then-inspect seam, the pure validator, the omitempty schema precedent, and the single import substitution site. The phase is wiring, not invention — the risk is drift from locked behavior (default byte-identity), not missing capability.

## Common Pitfalls

### Pitfall 1: Default path silently gains daemon traffic (D-50 regression)
**What goes wrong:** Refactoring step 6 to always use `PullImageState` adds an `InspectImage` call to every default create; a flaky inspect then fails default creates that used to pass.
**Why it happens:** `PullImageState` is strictly more capable; "just use it everywhere" is the path of least resistance.
**How to avoid:** Branch the METHOD at step 6 (`custom → PullImageState`, `default → PullImage`), and add a regression test asserting the default fake records zero `PullImageState` calls and `env.Image == ""`.
**Warning signs:** Existing default-path tests needing fake `ImageState` setup; `h.pulled` events showing an inspect after pull.

### Pitfall 2: Empty digest reaching env.json (D-41)
**What goes wrong:** A pull that yields no RepoDigests (registry quirk, pull from cache with no registry metadata) writes `"digest":""` or omits it in a "running" env.
**Why it happens:** The digest is extracted and persisted without a presence check; `omitempty` silently drops the field so nothing visibly breaks.
**How to avoid:** Fail closed immediately after the pull, BEFORE any container mutation: `repoDigestOf` returning `ok=false` → `rollback`. The rollback leaves the documented `"creating"` state `[VERIFIED: create.go:127]`.
**Warning signs:** A running env.json without a `digest` key.

### Pitfall 3: Custom path records a host-paired version (D-48 violation)
**What goes wrong:** Reusing `recordedVersion := tag` logic naively records a bogus tag on the custom path; import then rebuilds with `docker:<tag>-dind` on legacy fallback — the exact P1 substitution bug this milestone fixes.
**Why it happens:** Step 11's `recordedVersion := tag` is deeply embedded in the pairing logic; the custom path has no tag.
**How to avoid:** `recordedVersion := envVersion` first; only the default path overrides with `tag` (Pattern 4). Test asserts custom env.json `Version` equals the fake verifier's actual env version.
**Warning signs:** Custom-path tests asserting a version equal to a host-derived tag.

### Pitfall 4: Host-version read failure aborts the custom create (D-52)
**What goes wrong:** Copying the default step-3 fatal `ServerVersion` read into the custom branch makes an unreadable host kill an otherwise valid custom create.
**Why it happens:** The default path's read is fatal by design; reusing the block wholesale is natural.
**How to avoid:** Custom path does not read the host at resolution; the step-11 read is best-effort (`err == nil` guard) and the warning is skipped on failure. Add a test: `svErr` set → create succeeds, no warning in stderr.
**Warning signs:** A custom-path test needing `svErr` to be nil for success.

### Pitfall 5: Help drift from the map (CIM-09)
**What goes wrong:** The usage string hard-codes `dind-official-full, dind-official-full-minimal`; a future map edit leaves help stale while validation accepts the new name.
**Why it happens:** Copy-pasting names into strings is easier than calling a function.
**How to avoid:** `strings.Join(create.CustomImageNames(), ", ")` at command construction; test asserts every `CustomImageNames()` entry appears in `create --help` output.
**Warning signs:** A name in help that `ValidateCustomImage` rejects.

### Pitfall 6: Validation placed after mutation or skipped in `Run` (D-56)
**What goes wrong:** Only the cmd layer validates; a programmatic `create.Run` caller with a bad `CustomImage` proceeds to pull. Or the cmd pre-check happens after locks (mutation-adjacent).
**Why it happens:** The flag is new and the dual-placement pattern is easy to half-apply.
**How to avoid:** `ValidateCustomImage` at `Run` top (before `ValidateName`, D-57) AND in RunE before `mutationRoots`/locks. Test: `Run` with bad `CustomImage` errors with zero daemon events.
**Warning signs:** Validation tests needing a fake Host.

### Pitfall 7: Creating-state env.json on custom path holds a stale/empty `Version`
**What goes wrong:** The step-5 creating write on the custom path has `Version == ""` (unknown until verify) and `Digest` absent — an observer (list/scan) mid-create sees a sparse record.
**Why it happens:** Post-pull digest and post-boot version are inherently unknowable at write-ahead time on the custom path.
**How to avoid:** Accept it — `"creating"` is the documented transitional/failure state `[VERIFIED: create.go:125-127]`; the final write carries everything. Do NOT fabricate placeholder versions/digests (that would violate D-41/D-48 worse).
**Warning signs:** A test asserting the creating write already contains the final digest/version on the custom path.

### Pitfall 8: Import fallback silently substituting a custom env (PITFALLS P1)
**What goes wrong:** If `imageReference` ignores `env.Image` (or the field name drifts), a custom env imports as stock `docker:<Version>-dind` with zero signal.
**Why it happens:** The legacy fallback is one line away from becoming the only path.
**How to avoid:** `env.Image != ""` first (Pattern 6); unit test the roundtrip: build an `Env{Image: ref, Digest: d}`, assert `imageReference` returns the ref, and a legacy `Env{}` returns `docker:<Version>-dind`.
**Warning signs:** Import tests that never construct an `Env` with `Image` set.

## Code Examples

### Test 1: fakeHost gains PullImageState (create_test.go)
```go
// Extend the existing fakeHost (create_test.go:29-98) — fields:
//	pullState   dockerops.ImageState
//	pullStateSeen bool

func (f *fakeHost) PullImageState(_ context.Context, ref string, _ io.Writer) (dockerops.ImageState, error) {
	f.events = append(f.events, "pullstate:"+ref)
	f.pulled = append(f.pulled, ref)
	f.pullStateSeen = true
	if f.pullErr != nil {
		return dockerops.ImageState{}, f.pullErr
	}
	f.pullSeen = true // coldImage bootstrap guard (TestRunMissingImagePullsBeforeBootstrap parity)
	return f.pullState, nil
}
```
Default `testOpts` gains `pullState: dockerops.ImageState{Exists: true, RepoDigests: []string{"ghcr.io/manprint/dind-official-full@sha256:bb80d0b69e435d12b88a4fcd0e76ce1375ab11a4e0c4a3f1d5c9c8d7e6b5a4c3"}}` so custom-path tests default to a digest-carrying pull.

### Test 2: custom path success (digest + Image + version + warning)
```go
func TestRunCustomImageSuccess(t *testing.T) {
	root := t.TempDir()
	opts, h, _, stderr := testOpts(t)
	opts.CustomImage = "dind-official-full"
	opts.Verify = fakeVerifier{version: "29.7.2", driver: "overlayfs"}

	if err := Run(context.Background(), root, "testenv", opts); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	env := readEnv(t, filepath.Join(root, "testenv", "env.json"))
	if env.Status != "running" {
		t.Fatalf("status must be running, got %q", env.Status)
	}
	if env.Version != "29.7.2" {
		t.Fatalf("custom path must record ACTUAL env version (D-48), got %q", env.Version)
	}
	if want := "ghcr.io/manprint/dind-official-full:1.0.3"; env.Image != want {
		t.Fatalf("Image must record the full curated ref (D-53), got %q want %q", env.Image, want)
	}
	if env.Digest == "" || !strings.HasPrefix(env.Digest, "sha256:") {
		t.Fatalf("digest must be captured post-pull from RepoDigests (CIM-05), got %q", env.Digest)
	}
	// The custom pull goes through PullImageState with the FULL ref, never docker:*-dind.
	if got := strings.Join(h.pulled, ","); got != "ghcr.io/manprint/dind-official-full:1.0.3" {
		t.Fatalf("custom path must pull the curated ref as-is (CIM-04), got %v", h.pulled)
	}
	if h.pullStateSeen != true {
		t.Fatal("custom path must use PullImageState (post-pull digest)")
	}
	if !strings.Contains(stderr.String(), "environment 'testenv' ready on 127.0.0.1:23999") {
		t.Fatalf("missing success line, got: %s", stderr.String())
	}
}
```

### Test 3: default path byte-identical regression (D-50, CIM-14)
```go
func TestRunDefaultPathNeverUsesPullImageState(t *testing.T) {
	root := t.TempDir()
	opts, h, _, _ := testOpts(t) // no CustomImage set

	if err := Run(context.Background(), root, "testenv", opts); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	env := readEnv(t, filepath.Join(root, "testenv", "env.json"))
	if env.Image != "" {
		t.Fatalf("default path must leave Image empty (D-53), got %q", env.Image)
	}
	if h.pullStateSeen {
		t.Fatal("default path must never call PullImageState (D-50 byte-identical)")
	}
	if env.Digest != testDigest2 {
		t.Fatalf("default digest must still come from DistributionInspect (D-50), got %q", env.Digest)
	}
	if got := strings.Join(h.pulled, ","); got != "docker:29.7.2-dind" {
		t.Fatalf("default pull must be the resolved tag (D-50), got %v", h.pulled)
	}
}
```

### Test 4: fail-closed on empty RepoDigests (D-41, CIM-05)
```go
func TestRunCustomImageEmptyRepoDigestsFailsClosed(t *testing.T) {
	root := t.TempDir()
	opts, h, c, _ := testOpts(t)
	opts.CustomImage = "dind-official-full"
	h.pullState = dockerops.ImageState{Exists: true} // no RepoDigests

	err := Run(context.Background(), root, "testenv", opts)
	assertRollbackState(t, err, root, "testenv", true)
	if len(h.created) != 0 || len(c.created) != 0 {
		t.Fatalf("fail-closed must precede any container/context mutation, got %v %v", h.created, c.created)
	}
	if got := readEnv(t, filepath.Join(root, "testenv", "env.json")); got.Status != "creating" {
		t.Fatalf("env.json must stay creating (D-29), got %q", got.Status)
	}
}
```

### Test 5: warning omitted when host version unreadable (D-52, CIM-07)
```go
func TestRunCustomImageHostVersionUnreadableOmitsWarning(t *testing.T) {
	root := t.TempDir()
	opts, h, _, stderr := testOpts(t)
	opts.CustomImage = "dind-official-full"
	h.svErr = errors.New("daemon gone") // best-effort read fails

	if err := Run(context.Background(), root, "testenv", opts); err != nil {
		t.Fatalf("host-version read failure must NOT abort custom create (D-52): %v", err)
	}
	if strings.Contains(stderr.String(), "warning: env daemon version") {
		t.Fatalf("warning must be omitted when host version is unreadable, got: %s", stderr.String())
	}
	if env := readEnv(t, filepath.Join(root, "testenv", "env.json")); env.Version != "29.7.2" {
		t.Fatalf("actual env version must still be recorded (D-48), got %q", env.Version)
	}
}
```

### Test 6: warning present on custom mismatch (D-51)
```go
func TestRunCustomImageWarningOnMismatch(t *testing.T) {
	root := t.TempDir()
	opts, _, _, stderr := testOpts(t)
	opts.CustomImage = "dind-official-full"
	opts.Verify = fakeVerifier{version: "29.7.2", driver: "overlayfs"} // host fake is 29.7.2 too → set sv to differ
	opts.Host.(*fakeHost).sv = client.ServerVersionResult{Version: "20.10.0"}

	if err := Run(context.Background(), root, "testenv", opts); err != nil {
		t.Fatalf("mismatch must be a warning, not an error (D-51): %v", err)
	}
	if !strings.Contains(stderr.String(), "warning: env daemon version 29.7.2 does not match host 20.10.0 (recorded actual)") {
		t.Fatalf("missing mismatch warning, got: %s", stderr.String())
	}
	if env := readEnv(t, filepath.Join(root, "testenv", "env.json")); env.Version != "29.7.2" {
		t.Fatalf("custom env must record ACTUAL version (D-48), got %q", env.Version)
	}
}
```

### Test 7: Run re-validates for programmatic callers (D-56)
```go
func TestRunRevalidatesCustomImageAtTop(t *testing.T) {
	root := t.TempDir()
	opts, h, c, _ := testOpts(t)
	opts.CustomImage = "bogus-image"

	err := Run(context.Background(), root, "testenv", opts)
	if err == nil || !strings.Contains(err.Error(), "invalid custom image") {
		t.Fatalf("Run must re-validate CustomImage (D-56), got %v", err)
	}
	if len(h.events) != 0 || len(c.created) != 0 {
		t.Fatalf("no daemon/mutation before validation, got %v %v", h.events, c.created)
	}
}
```

### Test 8: cmd-layer help + validation order (CIM-09/CIM-10)
```go
func TestCreateHelpListsCustomImageFlagAndNames(t *testing.T) {
	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"create", "--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "--custom-image") {
		t.Fatalf("help must show the flag (CIM-09): %s", out.String())
	}
	for _, name := range create.CustomImageNames() { // same map — no drift (D-58)
		if !strings.Contains(out.String(), name) {
			t.Errorf("help must list curated name %q (CIM-09): %s", name, out.String())
		}
	}
}

func TestCreateValidatesCustomImageBeforeHostConstruction(t *testing.T) {
	// Mirror TestMutatingCommandsGuardBeforePathsOrHost (mutation_lock_test.go:90-129):
	// clear DOCKER_HOST/DOCKER_CONTEXT/DOCKER_TLS_VERIFY/DOCKER_CERT_PATH, set HOME to temp, then:
	//   called := false
	//   newPinnedHost = func() (*dockerops.Host, error) { called = true; return nil, errors.New("must not construct") }
	//   cmd.SetArgs([]string{"--custom-image", "bogus", "demo"})
	//   err must contain "invalid custom image" and called == false (validation precedes host, D-56)
}
```

### Test 9: import honors env.Image verbatim + legacy fallback (D-54, CIM-12/13)
```go
// internal/lifecycle/import_test.go
func TestImageReferenceHonorsRecordedImage(t *testing.T) {
	custom := registry.Env{Version: "29.7.2", Image: "ghcr.io/manprint/dind-official-full:1.0.3"}
	if got := imageReference(custom); got != "ghcr.io/manprint/dind-official-full:1.0.3" {
		t.Fatalf("Image must be honored verbatim (D-54), got %q", got)
	}
	legacy := registry.Env{Version: "29.7.2"} // no Image — pre-v1.3 archive
	if got := imageReference(legacy); got != "docker:29.7.2-dind" {
		t.Fatalf("legacy fallback required (D-37), got %q", got)
	}
}
// Roundtrip fidelity: archive Inspect on an env.json containing "image": "ghcr.io/…"
// must surface Inspection.Env.Image (CIM-13) — verify in internal/archive/archive_test.go.
```

### Test 10: env.go schema additive (CIM-11)
```go
// internal/registry — extend existing env scan test: a Phase-12 env.json with
// "image":"ghcr.io/…" unmarshals with Image set; a v1.0 env.json without the
// field unmarshals with Image == "" (omitempty backward compatibility, D-34 precedent).
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| Single resolution path (host-version chain only) | Dual resolution: default chain OR curated map lookup (branch at step 3) | v1.3 (this phase) | Custom images usable without host pairing; default byte-identical |
| Digest captured pre-pull via `DistributionInspect` (index digest) on every create | Pre-pull index digest on default path; POST-pull RepoDigests (platform manifest of what actually ran) on custom path | v1.3 (this phase) | Closes the TOCTOU gap on the custom path (D-39, PITFALLS P2); env.json digest on custom envs truthfully records the pulled artifact `[CITED: moby#22011 RepoDigests semantics]` |
| Import derives image from `Version` alone (`"docker:" + Version + "-dind"`) | Import honors `env.Image` verbatim; Version-derivation only as legacy fallback | v1.3 (this phase) | Export→import of custom envs preserves image identity and digest (CIM-12/13; PITFALLS P1 closed) |

**Deprecated/outdated:**
- **Version-uniquely-identifies-image assumption** (v1.0–v1.2): breaks the moment a custom image shares the version chain namespace; the additive `Image` field replaces it as the identity record (D-53).
- **Pre-pull digest as universal truth**: stays on the default path (D-50) but is explicitly superseded by post-pull capture on the custom path (D-49).

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|-------|---------|---------------|
| A1 | `RepoDigests`-style suffix extraction via `strings.Cut` matches the digest format import already accepts (`HasSuffix("@", …)`) | Pattern 3 | LOW — the format contract is in-repo (`import.go:630-634`, read this session); iteration over all entries plus non-empty guard covers quirks |
| A2 | An immediate digest-persisting `WriteEnv` after the custom pull (still `"creating"`) is the right D-41/D-28 resolution | Pattern 3 | LOW — alternative (single final write) only widens a short crash window; the extra atomic write is cheap and the creating state is documented as transitional |
| A3 | Best-effort host `ServerVersion` read on the custom path belongs at step 11 (post-boot), not step 3 | Pattern 4 | LOW — the value is used only by the warning; reading it at step 11 keeps custom resolution daemon-free (CIM-04) and the comparison is temporally closest to the env version read |
| A4 | Warning text stays identical on both paths ("does not match host … (recorded actual)") | Pattern 4 | LOW — D-48 locks "warning text unchanged"; PITFALLS P3 suggests custom-specific wording, but that is discretion, not a requirement; identical text keeps one test-pinned string |
| A5 | `cmd/dcontext` needs `fmt`/`strings` imports added (currently imports context/cobra/contextops/create/lifecycle/registry only) | Pattern 5 | NEGLIGIBLE — stdlib; verified import block `[VERIFIED: cmd/dcontext/create.go:3-12]` |
| A6 | The list display fallback `row.Image = "docker:" + env.Version + "-dind"` (`list.go:76`) stays untouched for custom envs | Out of scope | LOW — display-only artifact (container-missing hint); `Image` display provenance is explicitly deferred in CONTEXT; noted here so the planner does not scope-creep |

## Open Questions (RESOLVED)

1. **HostOps seam shape: extend `PullImage` vs new `PullImageState` method?**
   - What we know: `dockerops.Host.PullImageState` exists `[VERIFIED: dockerops.go:137-142]`; lifecycle uses the `ImageHost` type-assertion pattern `[VERIFIED: lifecycle.go:83-88]`; `create.HostOps` has exactly two implementers.
   - What's unclear: which shape the executor finds least invasive.
   - Recommendation: **direct interface addition** (Pattern 1) — compile-enforced, minimal, and the fake update is required anyway for custom-path tests. RESOLVED (discretion exercised; see Key Decisions table).

2. **What value does `env.Image` store?**
   - What we know: D-54 requires import to use it verbatim as a pullable ref; the map keeps full refs internal.
   - Recommendation: the **full ref** (`ghcr.io/manprint/dind-official-full:1.0.3`) — self-contained provenance, directly pullable, no name→ref lookup at import. RESOLVED (discretion exercised).

3. **Custom-path warning wording — identical or custom-image-specific?**
   - What we know: D-48 says "warning text unchanged"; PITFALLS P3 suggests naming the custom image for user clarity.
   - Recommendation: **identical text** on both paths (one pinned string, D-48 literal reading); if the discuss phase wants the P3 variant, it is a two-line change in Pattern 4 only. RESOLVED (discretion exercised toward identical text).

4. **Digest timing vs D-28 write-ahead ordering on the custom path**
   - What we know: D-28 locks env.json(creating) BEFORE any external mutation; the custom digest is only knowable after the pull; `Digest` is omitempty.
   - What's unclear: whether the transient creating write may omit the digest field.
   - Recommendation: yes — omitempty drops the field (never an explicit empty string), and a post-pull rewrite persists the digest immediately. D-41's "empty digest must not reach env.json" is honored in both letter (field absent) and spirit (running state always carries a digest or the create rolled back). RESOLVED (Pattern 3).

5. **Custom-path creating-state `env.Version` is empty until step 11**
   - What we know: on the default path the creating write carries the resolved tag; on the custom path the version is only known after boot verify.
   - What's unclear: whether any consumer treats a `"creating"` env with empty `Version` as an error.
   - Recommendation: accept — `"creating"` is the documented transitional/failure state (`create.go:125-127`), list/scan tolerate it, and the final write populates the version. No fabrication (would violate D-48). RESOLVED: plans implement exactly this (12-01 Task 1 step 5 sets only `Image` on the custom arm; Version/Digest absent in the creating write — no placeholder logic).

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|------------|------------|-----------|---------|----------|
| Go toolchain | build + unit tests | ✓ | go1.26.1 (go.mod requires 1.25.9 — satisfied) | — |
| cobra / moby client / stdlib | all Phase 12 code | ✓ (direct deps, already in go.sum) | cobra v1.10.2, moby client v0.5.1 | — |
| Docker daemon | e2e only (`make test-e2e`) | not required for Phase 12 | — | Phase 12 gate = `go test ./...` + `go vet`; e2e re-run in Phase 13 (CIM-18/19) |

**Missing dependencies with no fallback:** none — Phase 12 is code-only (interface addition, branch, schema field, import function, flag wiring). No daemon contact, no registry access, no network needed for implementation or verification.

**Baseline check performed this session:** `go test ./...` → `ok` for all 9 packages; tree green before any Phase 12 change.

## Validation Architecture

> SKIPPED — `.planning/config.json` sets `workflow.nyquist_validation: false` `[VERIFIED: .planning/config.json:24]`. Per workflow, the Validation Architecture section is omitted.

Note: the project testing contract still applies (`workflow.test_automation: true` `[VERIFIED: .planning/config.json:50]`, PROJECT.md "no manual-only acceptance"). Phase 12 evidence = the Go unit tests enumerated in Code Examples (Test 1–10) plus existing suite green; each deliverable maps to a unit test in the Phase Requirements table. The dedicated UAT scenario is Phase 13 (CIM-18).

## Security Domain

> `security_enforcement: true` in `.planning/config.json` `[VERIFIED: .planning/config.json:47]` (ASVS level 1) — included.

### Applicable ASVS Categories

| ASVS Category | Applies | Standard Control |
|---------------|---------|-----------------|
| V2 Authentication | no | — (no sessions/credentials in this phase) |
| V3 Session Management | no | — |
| V4 Access Control | no | — (no new resource gating; locks unchanged) |
| V5 Input Validation | yes | `--custom-image` value → `ValidateCustomImage` (exact case-sensitive map lookup, choices-listing error, pre-mutation dual placement D-31/D-56/D-57); import `env.Image` ref → honored verbatim, validated by the existing digest-mismatch check (D-38) |
| V6 Cryptography | no | — (digest is opaque recorded data, not a crypto operation; no keys handled) |

### Known Threat Patterns for {stack}

| Pattern | STRIDE | Standard Mitigation |
|---------|--------|---------------------|
| Unknown/case-mismatched `--custom-image` value | Spoofing | `ValidateCustomImage` exact map lookup (no ToLower/HasPrefix — CIM-03) at cmd pre-check AND `Run` top; hard error listing all choices; non-zero exit via RunE |
| Crafted `env.Image` in a tampered archive | Spoofing | Import pulls by the recorded ref, but `verifyImageState` enforces the digest-mismatch check `[VERIFIED: import.go:620-636]`; malformed refs are rejected by the daemon at pull; archive integrity is already guarded by hash/identity checks `[VERIFIED: import.go:308-326]`. Pulling an attacker-chosen ref is equivalent to the user running `docker pull` themselves — no privilege gain |
| Empty RepoDigests post-pull | Tampering (data integrity) | Fail-closed rollback before any container mutation (D-41, Pattern 3) — an env without a digest never reaches `"running"` |
| Default-path behavioral drift | — | Byte-identical regression tests (Test 3) assert `PullImageState` never called, `Image` empty, digest from `DistributionInspect` — guards against silent divergence in the safety pipeline (CIM-14/15) |
| Custom path host-version read failure used as an abort vector | DoS (self-inflicted) | Best-effort read, omit warning, proceed (D-52) — daemon flakiness cannot block custom creates |

## Sources

### Primary (HIGH confidence — all read this session)
- `internal/create/create.go` — `RunOptions`/`HostOps` (22-51), `Run` top validation (136-139), step 3 (166-175), `imageRef` (195), env construction + creating write (203-214), step 6 pull (245-251), step 11 verify + warning (293-310), stateHint (125-127)
- `internal/create/custom.go` — `curatedImages` map + `CustomImageRef`/`CustomImageNames`/`ValidateCustomImage` (17-52, shipped Phase 11)
- `internal/create/create_test.go` — fakeHost/fakeCtx/fakeVerifier patterns (29-131), `testOpts` (137-157), success assertions (199-237), rollback helper (175-195)
- `internal/create/name.go:34-47` — `ValidateName` D-31/D-33 pattern
- `internal/create/tag.go:46-60` — `ResolveTag` (default-path-only after branch)
- `internal/dockerops/dockerops.go` — `ImageState` (24-32), `PullImageState` (137-142), `Host.PullImage` (82-84)
- `internal/registry/env.go:30-46` — `Env` struct, `Digest string \`json:"digest,omitempty"\`` (45-46), omitempty precedent (D-34)
- `internal/lifecycle/import.go` — `imageReference` (638), `verifyImageState` (620-636), call sites (377, 493, 555, 584), `preflightImage` PullImageState use (595), reinspection guards (308-326)
- `internal/lifecycle/lifecycle.go:83-96` — `ImageHost` type-assertion pattern (alternative considered)
- `internal/archive/archive.go` — `Inspection.Env` (127-134), `Pack` readAuthoritativeEnv (138-146), `validateEnv` (855-866), `readAuthoritativeEnv` (868-888)
- `cmd/dcontext/create.go:38-77` — command layer, RunE order (44-50), `create.Run` call (67-74)
- `cmd/dcontext/export.go:50` — cobra flag precedent (`cmd.Flags().BoolVar`)
- `cmd/dcontext/help_test.go:9-47` — help-matrix + side-effect-free test patterns (HLP-06)
- `cmd/dcontext/mutation_lock_test.go:90-129` — Guard-before-host-construction order test pattern (reused for validation-order test)
- `.planning/config.json:24,47,50` — `nyquist_validation: false`, `security_enforcement: true`, `test_automation: true`
- `go.mod` — direct deps (cobra v1.10.2, moby client v0.5.1, distribution/reference v0.6.0)

### Secondary (MEDIUM confidence)
- `.planning/research/FEATURES.md` (2026-08-17) — flag usage-text suggestion (`--custom-image string  Use a tested custom dind image instead of the host-version-paired image (available: …)`), digest-post-pull rationale, no-shorthand convention
- `.planning/research/PITFALLS.md` (2026-08-17) — P1 (import substitution), P2 (digest TOCTOU, RepoDigests), P3 (warning fires on every custom create; custom images run dockerd 29.7.2)
- `.planning/phases/11-…/11-RESEARCH.md` + `11-PATTERNS.md` — Phase 11 contract, patterns, policy records (digest-pin, import-substitution), package-legitimacy precedent
- Research-store cache digests (2026-08-17, websearch/curated, MEDIUM): cobra no-native-choices `[CITED: cobra#1081, pflag#236]`; post-pull RepoDigests authoritative for registry-pulled images `[CITED: moby#22011]`; docker CLI plugin help conventions `[CITED: docker/cli#1682]`

### Tertiary (LOW confidence)
- None affecting Phase 12 recommendations — every code claim is in-repo read this session; the only external facts (RepoDigests semantics, cobra choices) are cache-verified MEDIUM with the in-repo `verifyImageState` format contract as the operative constraint.

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH — no new packages; all dependencies verified direct in go.mod; every seam read this session
- Architecture: HIGH — branch shape, digest timing, warning flow, and import honoring all grounded in verbatim current code (create.go, env.go, import.go, archive.go, cmd layer); the D-28/D-41 tension is resolved with an explicit pattern
- Pitfalls: HIGH — each pitfall maps to a locked decision (D-41/48/50/52/56/57) or an in-repo verified line range; the two external conventions (cobra choices, RepoDigests) are MEDIUM-cached and test-guarded

**Research date:** 2026-08-17
**Valid until:** 2026-09-16 (30 days — stable; the only fast-moving fact, GHCR tag `1.0.3`, was live-verified in Phase 11 and is pinned in the map regardless)