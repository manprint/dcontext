# Architecture Research: Curated Custom-Image Selection (`create --custom-image`)

**Domain:** Go Docker CLI plugin; image-resolution variant in the create pipeline
**Researched:** 2026-08-17
**Confidence:** HIGH (derived from direct code reading of the canonical pipeline, seams, and env.json schema)

## Current System Overview

The create pipeline is a linear, seam-injected write-ahead sequence. Image resolution
happes ONCE, early (step 3), and everything downstream is ref-agnostic:

```text
cmd/dcontext/create.go (Cobra; only SDK boundary)
  │  flags → create.RunOptions
  │  wires: newPinnedHost → dockerops.Host (SEC-03), cliCreateCtxOps → contextops, locks
  ▼
internal/create.Run(ctx, root, name, RunOptions)          [framework-free]
  │ 1 validate name            (D-31, before any mutation)
  │ 2 pre-checks: envDir / container / context exist      (no mutation)
  │ 3 ServerVersion → hostVersion
  │   └ ResolveTag (DistributionInspect chain walk) → tag + index digest   ◄── resolution point
  │ 4 port alloc + reserve
  │ 5 env.json(creating): Version=tag, Digest=digest, Status="creating"    (D-28 write-ahead)
  │ 6 PullImage("docker:"+tag+"-dind")                    (never implicit latest, D-35)
  │ 7 BootstrapContainerConfig(imageRef) → WaitForCertFiles → remove        (D-22)
  │ 8 Ctx.Create(name, port, certDir)                                        (D-23)
  │ 9 EnvContainerConfig(imageRef, port)                                     (SEC-02)
  │ 10 WaitReady                                                              (D-25)
  │ 11 Verify → envVersion, driver; warn if ≠ hostVersion; record actual     (D-26)
  │    env.json: Version=recorded, Status="running"
  │ 12 success line (stderr only; stdout pure)
  ▼
internal/dockerops   DistributionInspect / PullImage / BootstrapContainerConfig /
                     EnvContainerConfig / WaitForCertFiles — ALL ref-string-agnostic
internal/registry    WriteEnv atomic (D-05); Env fields locked by D-02+D-34
```

Key structural fact that makes this feature cheap: **no component between step 4 and
step 12 cares what the ref string is.** `BootstrapContainerConfig(name, image, certDir)`,
`EnvContainerConfig(name, image, ...)`, and `PullImage(ctx, c, ref, w)` all take the
image as a plain string. `ResolveTag` is the ONLY place where the dind-version chain
knowledge lives, and it is already isolated behind the `Distributor` seam
(`resolverDistributor` adapter, create.go L101-107). The custom-image feature touches
exactly two seams: step-3 resolution (branch) and RunOptions (new field) — plus the
command layer (flag/help) and, optionally, env.json (additive field).

## Recommended Architecture

### 1. Curated-list mapping lives in `internal/create` — new file `custom.go`

The mapping is **image-domain knowledge**, the same domain as `tag.go` (dind refs,
`docker:` prefix, `-dind` suffix, chain candidates). It must NOT live in
`cmd/dcontext`: the requirement says full refs stay internal to the mapping, and the
command layer is the framework boundary, not the image-knowledge boundary. Following
the existing split (`tag.go` = version-chain resolution), `custom.go` owns the curated
list:

```go
// internal/create/custom.go
// curatedCustomImages maps the user-facing curated name to its full tested ref.
// Refs are internal: only these names are user-visible (help, --custom-image).
var curatedCustomImages = map[string]string{
    "dind-official-full":          "ghcr.io/manprint/dind-official-full:latest",
    "dind-official-full-minimal":  "ghcr.io/manprint/dind-official-full-minimal:latest",
}

// CustomImageRef returns the full ref for a curated name, and whether it exists.
func CustomImageRef(name string) (ref string, ok bool) { ... }

// CustomImageNames returns the curated names (sorted) for help and errors.
func CustomImageNames() []string { ... }
```

Exported surface is minimal and pure — unit-testable without a daemon, like
`chainCandidates` in tag.go. Names sorted for deterministic help/error output.

### 2. Threading through RunOptions — one new field, `CustomImage string`

Add a single field to `RunOptions` (create.go L22-40):

```go
// CustomImage, when non-empty, selects a curated custom dind image by its
// curated name (see CustomImageRef). The ref is used as-is: no host-version
// chain resolution (D-35 path skipped), digest still captured via
// DistributionInspect, mismatch warning still emitted. Empty = default
// host-version chain behavior. Unknown names are rejected before any mutation.
CustomImage string
```

Rationale for passing the **curated name** (not a pre-resolved ref):

- Keeps "full refs internal to the mapping" — the command layer never sees or
  forwards a ref string, only a validated name.
- Keeps resolution + digest capture in ONE place (Run step 3), the same place the
  default path does it. The command layer has no host client for inspect, and should
  not acquire one just to resolve names.
- Backward compatible: existing call sites and tests that construct `RunOptions`
  without the field compile and behave identically (empty string = default path).
  Zero churn in the existing test suite.

A dedicated `ImageResolver` seam interface is **not** warranted: two curated entries
vs the chain walker is a branch, not a strategy hierarchy. Premature abstraction.

### 3. Pipeline data-flow change — branch at step 3, nothing else moves

`Run` restructure (create.go step 3, L166-175 and L195):

```go
// 3. Resolution: default = host-version chain (D-35); custom = curated ref as-is.
sv, err := opts.Host.ServerVersion(ctx)          // kept for BOTH paths: the
if err != nil { return ... }                     // mismatch warning needs hostVersion
hostVersion := sv.Version

var tag, imageRef string
var digest string
if opts.CustomImage != "" {
    ref, ok := CustomImageRef(opts.CustomImage)
    if !ok {
        return fmt.Errorf("unknown custom image %q (choose from: %s)",
            opts.CustomImage, strings.Join(CustomImageNames(), ", "))
    }
    // D-31: unknown-name validation happens HERE, inside Run, before any
    // mutation — the command layer also validates early, defense in depth.
    dist, err := opts.Host.DistributionInspect(ctx, ref)   // capture digest at pull-time
    if err != nil { return fmt.Errorf("inspect %s: %w", ref, err) }
    digest = string(dist.Descriptor.Digest)
    imageRef = ref
    tag = "" // no dind chain tag; env.json Version filled from Verify below
} else {
    tag, digest, err = ResolveTag(ctx, resolverDistributor{opts.Host}, hostVersion)
    if err != nil { return err }
    imageRef = "docker:" + tag + "-dind"
}
```

Notes on semantics:

- **`ServerVersion` is still called on the custom path.** The stderr
  version-mismatch warning (requirement: preserved, non-blocking) compares
  `envVersion` vs `hostVersion`. Skipping the call would silently drop the warning.
- **Digest capture order is inspect-before-pull**, identical to the default path
  (ResolveTag inspects, then step 6 pulls). `PullImage` returns no digest, so the
  index digest must come from `DistributionInspect` on the full ref. A missing ref
  (`ErrTagNotFound` from a deleted/renamed curated image) is a **hard error** here —
  unlike the chain walk, there is no continuation candidate. Do not reuse
  `ResolveTag` for this; its sentinel semantics are chain-specific.
- **`tag` is empty on the custom path** — `imageRef` is the full ref. Everything
  downstream (steps 4-12) already takes `imageRef`, not `tag`, except the two
  env.json writes.

### 4. env.json version/digest recording

Current writes: step 5 `env.Version = tag` (creating state), step 11
`env.Version = recordedVersion` (running state), `env.Digest = digest` both times.

Custom path:

- **Step 5 (creating):** `env.Version` stays empty for custom images (omitempty →
  absent). Writing the ref's tag (`latest`) would be misleading — it is not a dind
  version. Status `creating` already signals "not yet provisioned"; the version is
  unknown until boot. `env.Digest = digest` is written as today (the captured index
  digest — strong identity even before boot).
- **Step 11 (running):** restructure the recorded-version logic so the actual env
  version is authoritative on BOTH paths:

```go
recordedVersion := envVersion                       // actual daemon version, both paths
if envVersion != hostVersion {
    fmt.Fprintf(opts.Stderr,
        "warning: env daemon version %s does not match host %s (recorded actual)\n",
        envVersion, hostVersion)
}
env.Version = recordedVersion
```

  This is behavior-identical to today on the default path (when they match,
  `envVersion == tag`, so recording the actual changes nothing) and gives the custom
  path the only honest value it has — the real dind version of the curated image.
  The success line (step 12) prints `recordedVersion` + `digest` unchanged.

- **Optional additive field — `Image string`:** the D-02/D-34 field set is
  `schemaVersion, name, version, createdAt, status, previousContext, port, digest`.
  Digest alone is opaque ("sha256:…"); for custom environments the full ref
  (`ghcr.io/manprint/dind-official-full:latest`) makes `list --format json` and
  diagnostics self-describing. Adding it is **additive and omitempty** — exactly the
  D-34 precedent (A3: Phase 1 files without port/digest scan clean). No
  `EnvSchemaVersion` bump; the doc comment in env.go requires the addition be
  documented in ARCHITECTURE.md (this file) before the version would ever be bumped.
  **Recommendation: add it.** Cost is one field + one unit test; it closes the
  traceability loop (which image produced this environment) with zero migration.
  If the milestone wants strict zero-schema-change, digest + actual version are
  sufficient for behavior — `Image` is optional, not required.

## Component Boundaries — New vs Modified vs Untouched

| Component | Status | Change |
|-----------|--------|--------|
| `internal/create/custom.go` | **NEW** | Curated name→ref map + `CustomImageRef` + `CustomImageNames`; pure, unit-testable |
| `internal/create/create.go` | **MODIFIED** | `RunOptions.CustomImage` field; step-3 resolution branch; `imageRef` construction branch; recordedVersion restructure (L297-301) |
| `cmd/dcontext/create.go` | **MODIFIED** | `--custom-image` flag (`StringVar`), early validation against `CustomImageNames()`, dynamic help listing curated names |
| `internal/registry/env.go` | **MODIFIED (optional)** | Additive `Image string` field, omitempty, no schema bump |
| `internal/dockerops/*` | **UNTOUCHED** | All functions already ref-string-agnostic; DistributionInspect/PullImage/BootstrapContainerConfig/EnvContainerConfig take `image` as string |
| `internal/registry/write.go`, lock.go | **UNTOUCHED** | WriteEnv/locking unchanged |
| `internal/contextops` | **UNTOUCHED** | Context create is image-independent |
| `internal/create/tag.go` | **UNTOUCHED** | Chain walker untouched; custom path never enters it |

This is the whole point of the existing seams: the custom feature is a **branch at
one resolution point + one option field + one flag**, not a pipeline fork.

## Data Flow

### Custom-image path (full)

```text
user: docker dcontext create myenv --custom-image dind-official-full
  ▼
cmd/dcontext/create.go
  ├─ flag parse → opts.CustomImage = "dind-official-full"
  ├─ early validation: CustomImageRef("dind-official-full") ok?  (fast fail pre-lock)
  ├─ help lists: "custom images: dind-official-full, dind-official-full-minimal"
  └─ create.Run(..., RunOptions{CustomImage: "dind-official-full", ...})
        ▼
internal/create.Run
  ├─ ValidateName + pre-checks (unchanged)
  ├─ ServerVersion → hostVersion (kept: mismatch warning)
  ├─ CustomImageRef → ghcr.io/manprint/dind-official-full:latest
  ├─ DistributionInspect(full ref) → index digest          (hard error if missing)
  ├─ imageRef = full ref (as-is; NO chain walk, NO implicit-latest logic)
  ├─ env.json(creating): Digest=…, Version="" (custom), Status="creating"
  ├─ PullImage(full ref) → BootstrapContainerConfig(full ref) → WaitForCertFiles
  ├─ Ctx.Create → EnvContainerConfig(full ref, port) → WaitReady
  ├─ Verify → envVersion; warn to stderr if ≠ hostVersion; Version=envVersion
  ├─ env.json(running): Version=envVersion, Digest=index digest, Image=full ref (if adopted)
  └─ success line: "environment 'myenv' ready on 127.0.0.1:P (version V, digest D…)"
        ▼
internal/dockerops (all ref-string-agnostic — zero changes)
```

### Key data-flow facts

1. **Ref flows through Run as a curated name, resolved ONCE inside Run.** The full
   ref never crosses the command-layer boundary (requirement: refs internal to the
   mapping).
2. **Digest is captured by inspect, recorded in both env.json writes, printed in the
   success line** — identical lifecycle to the default path, only the resolution
   source differs.
3. **Version is always the actual env daemon version at completion** — for custom
   images it is the only truthful value, and the mismatch warning keeps comparing
   against the host (requirement: warning preserved).
4. **stdout purity and stderr discipline unchanged**: flag errors and the mismatch
   warning go to stderr; success line stays on stderr; list/JSON data plane untouched.

## Architectural Patterns

### Pattern 1: Resolution branch at the existing seam (step 3)

**What:** Extend the single resolution point with a mode branch instead of adding a
parallel pipeline or a resolver interface.
**When:** The downstream pipeline is ref-agnostic (steps 4-12 never inspect the ref).
**Trade-offs:** Simple, zero dockerops churn; but the resolution point accumulates
modes — acceptable at two, revisit at three (then promote to a `ResolveImage(ctx,
distributor, hostVersion, custom) (imageRef, digest, error)` function).
**Example:** the step-3 branch in section 3 above.

### Pattern 2: Validation at both boundaries (D-31 defense in depth)

**What:** The command layer validates the flag for fast, pre-lock errors; `Run`
re-validates before any mutation. Same pattern as `ValidateName` (cmd/dcontext/create.go
L48 + create.go L137).
**When:** Any user-supplied value that gates state mutation.
**Trade-offs:** Slight duplication; buys safety if a future caller bypasses the
command layer (tests, other commands).
**Example:** unknown custom-image name → error listing valid names, emitted both
before locks (cmd) and inside Run step 3.

### Pattern 3: Additive omitempty schema evolution (A3/D-34 precedent)

**What:** New env.json fields are additive + omitempty; old files scan clean; no
schema-version bump; addition documented in ARCHITECTURE.md.
**When:** Extending per-environment state without migration.
**Trade-offs:** Zero migration cost; the field is absent on old envs (readers must
tolerate it — Scan already does via omitempty).
**Example:** `Image string` field for custom-image ref traceability.

## Anti-Patterns to Avoid

### Anti-Pattern 1: Resolving custom refs through the chain walker
**What people do:** Call `ResolveTag` on `ghcr.io/…:latest`.
**Why wrong:** `ErrTagNotFound` sentinel semantics mean "continue the chain" — for a
curated ref there IS no chain; a missing image becomes a confusing "no matching tag"
error instead of "curated image not found".
**Instead:** Direct `DistributionInspect` on the full ref; any error (including
`ErrTagNotFound`) is a hard, explicit failure.

### Anti-Pattern 2: Recording the ref's tag as env.json Version
**What people do:** `env.Version = "latest"` or the tag portion of the custom ref.
**Why wrong:** Version is documented as "the dind version string" and is compared
against host versions elsewhere; "latest" is not a version and breaks list/diagnostic
consumers.
**Instead:** Empty at creating (omitempty), actual `envVersion` from Verify at
running. The ref goes in the optional `Image` field, not `Version`.

### Anti-Pattern 3: Dropping ServerVersion on the custom path
**What people do:** Skip the host-version read because "no chain resolution needed".
**Why wrong:** The mismatch warning (explicit requirement, preserved) needs
`hostVersion`. The pipeline already requires the host daemon for pull/containers, so
the call costs nothing.
**Instead:** Keep `ServerVersion` unconditionally; only `ResolveTag` is skipped.

### Anti-Pattern 4: Letting the command layer own the ref mapping
**What people do:** Put the name→ref map in `cmd/dcontext` because "the flag lives
there".
**Why wrong:** Violates the requirement (refs internal to the mapping) and splits
image-domain knowledge across the framework boundary; a second command (e.g. a
future `create --image <ref>`) would force duplication.
**Instead:** `internal/create/custom.go` owns the map; command layer consumes
`CustomImageRef`/`CustomImageNames` only.

## Integration Points

### Internal Boundaries

| Boundary | Communication | Change | Notes |
|----------|---------------|--------|-------|
| `cmd/dcontext/create.go` → `internal/create` | `RunOptions` value | **Modified**: new `CustomImage` field | Command layer passes curated name only; refs never cross |
| `internal/create` → `internal/dockerops` | `HostOps` interface (DistributionInspect/PullImage/RunContainer) | **None** | Ref-agnostic already; custom refs flow through untouched signatures |
| `internal/create` → `internal/registry` | `registry.Env` + `WriteEnv` | **Modified (optional)**: `Image` field | Additive omitempty; no schema bump; WriteEnv/locking untouched |
| `internal/create/tag.go` ↔ `create.go` | `Distributor` seam | **None** | `resolverDistributor` unchanged; custom path bypasses it |
| `cmd/dcontext` → help | `CustomImageNames()` | **New** | `create --help` Long text built with `fmt.Sprintf` listing curated names |

### External Services

| Service | Integration Pattern | Change | Notes |
|---------|---------------------|--------|-------|
| GHCR (ghcr.io/manprint/*) | DistributionInspect (digest) + ImagePull via pinned host client (SEC-03) | **New refs, no code change** | `:latest` is EXPLICIT in the curated refs — the curated list is the controlled "latest" surface; nothing else may resolve latest (D-35 preserved) |

## Build Order (respects create → dockerops → registry dependency structure)

Phase 11 (next phase number). dockerops is never touched, so the order is driven by
internal/create → command layer → registry → e2e:

1. **`internal/create/custom.go`** — map + `CustomImageRef` + `CustomImageNames` +
   unit tests (unknown name, sorted names, ref exactness). Zero dependencies; pure.
2. **`internal/create/create.go`** — `RunOptions.CustomImage` field + step-3 branch
   + `imageRef` construction + recordedVersion restructure + unit tests with the
   existing fake `HostOps` (fake DistributionInspect digest, unknown-name error,
   mismatch-warning stderr capture). Existing tests untouched (empty field =
   default path). This is the core seam-respecting change.
3. **`internal/registry/env.go`** — additive `Image` field + scan/write unit test
   (old JSON without `image` still scans clean — A3). Independent of step 2;
   can be done before or after.
4. **`cmd/dcontext/create.go`** — `--custom-image` flag, pre-lock validation,
   dynamic help listing names. Consumes step 1's exports; depends on steps 1-2.
5. **UAT e2e** — new self-cleaning scenario `scripts/uat/t-XX-custom-image.sh`:
   create with each curated name, assert env running + env.json digest/version,
   assert mismatch warning on stderr for a version-differing image, assert
   unknown-name error + exit non-zero, assert `--help` lists both names, host
   clean pre/post. Gates on the repo's test contract (no manual acceptance).

Rationale: steps 1-3 are leaf changes with no ordering constraints between them;
step 4 depends on 1-2; step 5 depends on all. No step reopens a seam or touches
dockerops, so rollback risk per step is minimal.

## Scalability Considerations

| Concern | Now (2 curated entries) | 10+ entries |
|---------|-------------------------|-------------|
| Resolution | `map[string]string` lookup | Same map; ordering must stay explicit (sorted names in help/errors) |
| Resolution point | Branch in Run step 3 | Promote to `ResolveImage(ctx, distributor, hostVersion, custom) (ref, digest, error)` — single function, both modes |
| env.json identity | Digest (+ optional Image) | Same; Image field becomes load-bearing for provenance |
| Registry state | Never implicit latest outside curated list | Keep: every non-curated ref must be explicit; D-35 invariant intact |

## Sources

- Canonical code: `internal/create/create.go` (Run pipeline L133-315, RunOptions L22-40, resolverDistributor L101-107), `internal/create/tag.go` (ResolveTag/chainCandidates), `internal/dockerops/dind.go` (ref-string-agnostic container configs), `internal/dockerops/distribution.go` (ErrTagNotFound semantics), `internal/dockerops/pull.go` (PullImage), `internal/registry/env.go` (Env schema, D-02/D-34 field lock, A3 additive precedent), `cmd/dcontext/create.go` (command wiring), `cmd/dcontext/list.go` / `export.go` (flag patterns).
- Decisions referenced: D-02/D-05/D-06/D-13/D-20/D-22/D-23/D-25/D-26/D-28/D-29/D-31/D-34/D-35, A3, SEC-02/SEC-03, PATTERNS L86 (consumer-side seams).

---
*Architecture research for: dcontext v1.3 custom-image*
*Researched: 2026-08-17*