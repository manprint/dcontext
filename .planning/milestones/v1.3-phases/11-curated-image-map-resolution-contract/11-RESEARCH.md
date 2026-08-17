# Phase 11: Curated Image Map and Resolution Contract - Research

**Researched:** 2026-08-17
**Domain:** Go — curated name→ref map constant, exact-match validation contract, digest-pin + import-substitution policy
**Confidence:** HIGH

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions

#### Import-Substitution Policy
- Custom env export→import preserves image identity: env.json gains an additive, omitempty `Image` field; import pulls by the recorded ref verbatim (import.go:638 no longer derives image from `Version` alone).
- Import path: when `Image` field is absent (legacy archives), fall back to `docker:<Version>-dind` (backward compatible).
- Recorded ref validated at import using the same digest-mismatch check; ref parsed with `distribution/reference` grammar (test-time validation only).

#### Digest-Pin Policy
- Digest captured POST-pull from the local image (`RepoDigests`) — records what actually ran; never pre-pull inspect (avoids TOCTOU).
- Curated refs prefer versioned tags (e.g. 1.0.3) or digest-pinned refs over bare `:latest`.
- A pull producing no RepoDigests fails closed with rollback (digest is a D-35 invariant; empty digest must not reach env.json).

#### Curated Map Contract
- Curated name→ref map is a code constant in a new pure package `internal/create/custom.go` — single source of truth for help, validation, and resolution.
- Two entries: `dind-official-full` → `ghcr.io/manprint/dind-official-full:<versioned-tag>`, `dind-official-full-minimal` → `ghcr.io/manprint/dind-official-full-minimal:<versioned-tag>`; names sorted; non-empty-list unit test.
- Help lists names from the same map constant via flag usage string; side-effect-free (HLP-06) — never resolved at help time.
- Unknown name → hard error listing valid choices, exact case-sensitive match, before ANY mutation (D-31), non-zero exit, stderr. No fuzzy/partial/implicit-latest fallback.

#### env.json & Edge Behaviors
- Additive `Image` field, omitempty, no schema bump (D-34 precedent) — provenance for list/inspect/import.
- Host-version read failure on custom path → best-effort: omit warning, proceed (custom create does not abort because the warning can't be computed).
- `env.Version` = actual env daemon version (e.g. 29.7.2), not a host-paired tag; warning text unchanged, non-blocking.

### Claude's Discretion
- Exact error message wording for unknown-name (follow docker CLI error style).
- Versioned-tag exact value if 1.0.3 differs from live GHCR tags at plan time (verify live).
- Whether `DistributionInspect` is reused for custom-ref inspect or only for pull; digest seam shape on HostOps.

### Deferred Ideas (OUT OF SCOPE)
- Shell completion for `--custom-image` values (v1.3.x).
- `Did you mean` suggestions for near-miss names (v1.3.x, only if UAT shows typo friction).
- More curated images / curation metadata (v2+; each image needs a test gate).
- User-extensible image list via config file (explicitly OUT of scope — no config file precedent).
- env.json `Image` field provenance for `list` display (decision is schema-only in Phase 11; list display not required).
</user_constraints>

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| CIM-02 | Curated name→ref map as code constant in pure package (`internal/create/custom.go`); single source of truth for help/validation/resolution; sorted names; non-empty test | Map API designed (see Architecture Patterns); accessor-only surface keeps the list unexported → single source of truth is enforceable; sorted + non-empty + unique tests enumerated |
| CIM-03 | Unknown name fails hard pre-mutation, non-zero exit, stderr listing valid choices; exact case-sensitive match | `ValidateCustomImage` contract defined; placement = cmd pre-check (Phase 12) + `Run` re-validation, mirroring `ValidateName`/D-31; error shape follows `name.go` D-33 convention |
| CIM-08 | Digest-pin policy prefers versioned tags/digest-pinned refs over `:latest`; policy documented | **Live-verified:** both GHCR images carry `1.0.3` and `v1.0.3` tags (registry API, this session) → pin `1.0.3` is executable, not deferred; test asserts every ref parses tagged and no ref uses `latest`; post-pull RepoDigests policy documented |
| CIM-16 | Import-substitution policy decided and documented (additive `Image` field + import by recorded ref); custom path decoupled from host-version chain | Policy locked in CONTEXT.md; substitution site verified at `internal/lifecycle/import.go:638` (`imageReference`); `Env` schema verified additive-compatible (`env.go:30-46`) |
| CIM-17 | Unit tests cover curated map, exact-match validation (resolution branch, digest capture, env Image field, default path unchanged are Phase 12) | 9 Phase 11 test functions enumerated (map invariants, validation contract, ref grammar); fake-based patterns from `name_test.go`/`tag_test.go` reused |

*Note: CIM-17 is shared with Phase 12 — Phase 11 delivers the map + validation + ref-grammar tests; the branch/digest/Image-field/default-path tests land in Phase 12 per CONTEXT.md boundary.*
</phase_requirements>

## Summary

Phase 11 is a small, pure, code-delivering phase: one new file `internal/create/custom.go` (curated name→ref map + accessor functions + exact-match validator), one test file `internal/create/custom_test.go`, and a one-line `go.mod` promotion of `github.com/distribution/reference` v0.6.0 from indirect to direct (already in `go.sum` — zero new modules, `[VERIFIED: go.mod:27, go.sum:29-30]`). No `create.go`, `env.go`, `import.go`, or `cmd/dcontext` changes in this phase — those are Phase 12. The phase's real output beyond code is the locked policy record (digest-pin: versioned tag `1.0.3` pinned in the map, digest captured post-pull; import-substitution: additive omitempty `Image` field, import by recorded ref, legacy fallback).

The map API is designed to serve all three Phase 12 consumers without import cycles: `CustomImageRef(name)` for resolution, `CustomImageNames()` (sorted) for the flag usage string, and `ValidateCustomImage(name)` for the pre-lock command-layer check. All three read the single unexported map — help, validation, and resolution can never drift. `cmd/dcontext` already imports `internal/create` (`[VERIFIED: cmd/dcontext/create.go:9]`), and `internal/create` imports only `dockerops`/`registry`/stdlib — no cycle is possible.

**Primary recommendation:** Lock the curated map with versioned-tag pin `1.0.3` (live-verified on both images this session), expose it through accessor functions only (no exported mutable data), implement `ValidateCustomImage` with the D-33 error shape, and pin the contract with 9 unit tests including `distribution/reference` grammar validation.

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| Curated name→ref map (single source of truth) | internal/create (domain) | — | Same home as `tag.go` — image-domain knowledge; pure package, framework-free (CONTEXT: "new pure package `internal/create/custom.go`") |
| Exact-match validation contract | internal/create (domain) | cmd/dcontext (pre-check, Phase 12) | `ValidateCustomImage` lives beside the map (same package, single source of truth); command layer calls it pre-lock (D-31), `Run` re-validates (defense in depth) |
| Help listing of names | cmd/dcontext (CLI) | internal/create | Flag usage string built from `CustomImageNames()` at command construction; static data, side-effect-free (HLP-06) |
| Ref grammar validation | test-time only | — | `distribution/reference` in `custom_test.go` asserts curated refs parse with the Docker CLI's exact grammar; never used at runtime on user input (flag value is a curated name, not a ref) |
| Resolution (ref → pull) | create.Run step 3 | — | Phase 12; map lookup via `CustomImageRef` feeds the existing `DistributionInspect`/`PullImage` seams |

## Standard Stack

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| `github.com/distribution/reference` | v0.6.0 (promote indirect→direct) | Parse/validate curated refs in unit tests (`ParseNormalizedNamed`, `Domain`, `NamedTagged.Tag`) | Same ref grammar as the Docker CLI; already in go.sum via the docker/cli graph (`[VERIFIED: go.mod:27]`) — promotion downloads nothing new; `[VERIFIED: module cache, normalize.go:56 / reference.go:156,417]` |
| Go stdlib (`sort`, `fmt`, `strings`) | go 1.25.9 (toolchain 1.26.1 installed) | Sorted names, error construction | Sorting 2 names needs no library; `sort.Strings` is the idiomatic minimum |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| (none new) | — | — | Phase 11 adds no runtime dependency; moby client, cobra, go-digest all unchanged |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| `distribution/reference` (promoted) | No ref validation at all | Zero cost now, but refs are the contract that makes help honest and `DistributionInspect` calls meaningful; parse-asserting costs nothing |
| `distribution/reference` (promoted) | `google/go-containerregistry` etc. | REJECTED (SEC-03): standalone registry clients add their own auth path and bypass the pinned-socket invariant; no new SDKs per CONTEXT |
| Accessor-only map API | Exported `var CustomImages map[string]string` | Exported maps are mutable from any package — the "code constant" claim breaks on the first accidental assignment; accessors keep the invariant enforceable |

**Installation:**
```bash
go get github.com/distribution/reference@v0.6.0   # moves indirect block → direct require; no new modules
```

**Version verification:** `distribution/reference` v0.6.0 is the version already resolved in the module graph — `[VERIFIED: go.mod:27]` `github.com/distribution/reference v0.6.0 // indirect`, `[VERIFIED: go.sum:29-30]` with `h1:0IXCQ5g4/QMHHkarYzh5l+u8T3t73zM5QvfrDyIgxBk=`. Module source present in local cache (read this session). No publish-date concern: it is a pinned, hash-verified dependency of the existing docker/cli graph.

## Package Legitimacy Audit

| Package | Registry | Age | Downloads | Source Repo | Verdict | Disposition |
|---------|----------|-----|-----------|-------------|---------|-------------|
| `github.com/distribution/reference` v0.6.0 | Go modules | 8+ yrs (project history) | n/a (Go has no download telemetry) | github.com/distribution/reference (official distribution project) | OK* | Approved — promote indirect→direct |

*The seam's `package-legitimacy check --ecosystem npm` returned `SUS` for this package, but that verdict is an **ecosystem mismatch false positive**: the seam queried the npm registry, where `distribution/reference` does not exist (`exists: null`, all signals null — the reasons list only "unknown-*", no actual negative signal). Go modules have no npm-style download/postinstall telemetry. Real provenance for Go is the `go.sum` hash anchor — `[VERIFIED: go.sum:29-30]` — plus the module's presence in the already-vetted docker/cli dependency graph and its official GitHub source (LICENSE/GOVERNANCE present in module cache). No `postinstall` concept exists in Go. This is a promotion of an already-downloaded, already-trusted module — not an install of a new package.*

**Packages removed due to [SLOP] verdict:** none
**Packages flagged as suspicious [SUS]:** none (see ecosystem-mismatch note above — no planner checkpoint required)

## Architecture Patterns

### System Architecture Diagram

```
                        ┌─────────────────────────────────────────────┐
                        │        internal/create/custom.go            │
                        │  (pure package — single source of truth)    │
                        │                                             │
                        │  var curatedImages map[string]string  ◄─────┼── unexported;
                        │       "dind-official-full":         │       │   accessors only
                        │         "ghcr.io/…/…:1.0.3"         │       │
                        │       "dind-official-full-minimal": │       │
                        │         "ghcr.io/…/…-minimal:1.0.3" │       │
                        │                                             │
                        │  CustomImageNames()  ── sorted []string ────┼──► help (Phase 12)
                        │  CustomImageRef(name) ── (ref, ok) ─────────┼──► resolution (Phase 12)
                        │  ValidateCustomImage(name) ── error ────────┼──► cmd pre-check + Run re-check
                        └─────────────────────────────────────────────┘
                                        │ (all three consumers read the SAME map)
              ┌─────────────────────────┼──────────────────────────┐
              ▼                         ▼                          ▼
   cmd/dcontext/create.go        create.Run step 3            custom_test.go
   --help usage string           (Phase 12 branch:            distribution/reference
   (static, HLP-06)              CustomImageRef →             grammar assertions
                                 DistributionInspect/         + map invariants
                                 PullImage seams)
```

The invariant: **three consumers, one map.** No consumer may hold its own copy of the list — help drift is the classic failure and is structurally prevented by the accessor-only surface.

### Recommended Project Structure
```
internal/create/
├── custom.go        # NEW — curatedImages map + CustomImageRef/CustomImageNames/ValidateCustomImage
├── custom_test.go   # NEW — map invariants, validation contract, ref grammar (distribution/reference)
├── tag.go           # UNCHANGED — Distributor, ResolveTag, chainCandidates (only version-chain knowledge)
├── create.go        # UNCHANGED in Phase 11 (RunOptions.CustomImage lands Phase 12)
├── name.go          # UNCHANGED — ValidateName (D-31/D-32/D-33 patterns to mirror)
├── name_test.go     # UNCHANGED — substring-pinning test pattern to mirror
└── tag_test.go      # UNCHANGED — fakeDistributor pattern to mirror
```

### Pattern 1: Accessor-Only Map (Single Source of Truth)
**What:** The curated list lives in one unexported package-level `map[string]string`; all consumers reach it through three exported pure functions. No exported data — mutation is impossible outside the package, so "code constant" holds by construction.
**When to use:** Any curated, compile-time list that multiple subsystems (help/validation/resolution) read.
**Example:**
```go
// internal/create/custom.go — Phase 11 deliverable
package create

import (
	"fmt"
	"sort"
	"strings"
)

// curatedImages is the single source of truth for help, validation, and
// resolution (CIM-02). Full refs stay internal to this package — never
// exposed in help or list output. Tag pin: versioned 1.0.3, not latest
// (CIM-08 digest-pin policy; both tags live-verified on GHCR 2026-08-17).
var curatedImages = map[string]string{
	"dind-official-full":         "ghcr.io/manprint/dind-official-full:1.0.3",
	"dind-official-full-minimal": "ghcr.io/manprint/dind-official-full-minimal:1.0.3",
}

// CustomImageRef resolves a curated name to its full internal ref
// (exact, case-sensitive map lookup — CIM-03). ok=false on unknown names.
func CustomImageRef(name string) (ref string, ok bool) {
	ref, ok = curatedImages[name]
	return ref, ok
}

// CustomImageNames returns the curated names in sorted order (CIM-02).
// Sorted ⇒ deterministic help listing (HLP-06 byte-stability) and
// deterministic error messages.
func CustomImageNames() []string {
	names := make([]string, 0, len(curatedImages))
	for name := range curatedImages {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ValidateCustomImage implements the exact-case-sensitive-match contract
// (CIM-03, D-31): unknown names fail hard with an actionable error listing
// the valid choices. Pure — no daemon, no I/O, no mutation.
func ValidateCustomImage(name string) error {
	if _, ok := curatedImages[name]; ok {
		return nil
	}
	return fmt.Errorf("invalid custom image %q: must be one of [%s]", name, strings.Join(CustomImageNames(), " "))
}
```
*(This is the recommended shape; tag `1.0.3` verified live this session, refs are name+tag composition of verified registry facts. Error wording is Claude's discretion — the shape above mirrors `ValidateName`'s `invalid … %q: …` D-33 style `[VERIFIED: internal/create/name.go:36-46]`.)*

### Pattern 2: Validation-First, Mirroring ValidateName (D-31/D-33)
**What:** Every create input is validated before ANY state mutation; rejection errors are actionable and name the rule violated; test files pin error substrings.
**When to use:** All create-pipeline input validation — the custom-image name check joins the existing `ValidateName` check.
**Example (test pinning — mirror `name_test.go:33-58`):**
```go
// custom_test.go — unknown names must error and list EVERY valid choice
func TestValidateCustomImageUnknownListsChoices(t *testing.T) {
	err := ValidateCustomImage("bogus")
	if err == nil {
		t.Fatal("ValidateCustomImage(bogus) = nil, want error")
	}
	for _, name := range CustomImageNames() { // single source of truth in the error too
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q must list valid choice %q", err, name)
		}
	}
}
```

### Anti-Patterns to Avoid
- **Exported mutable map:** `var CustomImages = map[string]string{...}` — any package can reassign entries; the "code constant" and "tested list" claims break silently. Accessor-only surface instead.
- **Three copies of the list:** names hard-coded in `cmd/dcontext` help strings, again in error text, again in the resolver — drift is inevitable. All three read `CustomImageNames()`/the map.
- **Runtime `distribution/reference` parsing of user input:** the flag value is a curated *name*, never a ref — parsing it at runtime is dead code. Grammar validation is test-time only (locked decision).
- **Case-insensitive / prefix matching in the validator:** `strings.ToLower` or `HasPrefix` quietly reintroduces fuzzy matching (CIM-03 forbids). The map lookup is case-sensitive by construction — do not "help" it.
- **Sorting on every error path with a hand-rolled comparator:** use `sort.Strings`; a hand comparator adds nothing for 2 names and invites bugs.

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Ref grammar validation (domain, path, tag) | A regex over image refs | `distribution/reference` (`ParseNormalizedNamed`/`Domain`/`NamedTagged`) | Refs have subtle grammar (domain/port, path, tag charset, digest); the Docker CLI itself uses this library — "valid ref" means the same thing to us and the daemon. Regexes here are a documented bug factory |
| Sorted deterministic names | Hand-rolled sort | `sort.Strings` (stdlib) | Trivial, tested, stable |

**Key insight:** The only "hard" problem in this phase — ref grammar — is already solved by a library the project already depends on. Everything else is a 2-entry map and its tests. Hand-rolling ref parsing would be strictly worse than free.

## Common Pitfalls

### Pitfall 1: Help/validation/resolution drift (three copies of the list)
**What goes wrong:** One subsystem updates the map, another still lists the old name in help or the old ref in resolution.
**Why it happens:** Exported data invites direct reads; copy-pasting names into strings is easier than calling a function.
**How to avoid:** Unexported map + accessor functions only. `CustomImageNames()` used in the error message (as the validator example above does) so even the error can't drift.
**Warning signs:** A name in help that `ValidateCustomImage` rejects; a ref in the map that `distribution/reference` cannot parse.

### Pitfall 2: `:latest` creeps back into the map
**What goes wrong:** A ref like `ghcr.io/manprint/dind-official-full:latest` undermines the "curated TESTED" claim — the tested artifact is a moving target (TOCTOU between vetting and pull).
**Why it happens:** `latest` is the natural tag people type; the milestone research found both curated refs originally used `:latest`.
**How to avoid:** Pin `1.0.3` (live-verified on both images this session); add a test asserting no curated ref is tagged `latest` (grammar test below). Digest capture post-pull (Phase 12) records truth even if a tag ever moves.
**Warning signs:** `latest` appearing in the map or in any test expectation.

### Pitfall 3: Validation placed after mutation or skipped in `Run`
**What goes wrong:** Name checked only inside the resolve step — after locks/port/pull — or only in the command layer while `Run` (which is also called programmatically) skips it.
**Why it happens:** The flag is new and `ValidateName` predates it; lazy validation inside resolution is the path of least resistance.
**How to avoid:** `ValidateCustomImage` is a pure function callable from both layers; Phase 12 wires it into `cmd/dcontext` pre-lock AND re-validates at the top of `create.Run` (defense in depth, D-31 pattern — the same dual placement `ValidateName` already has: `[VERIFIED: cmd/dcontext/create.go:45-50]` + `[VERIFIED: internal/create/create.go:136-139]`).
**Warning signs:** Validation tests needing a fake Host; validation depending on `RunOptions`.

### Pitfall 4: The `Image` policy decided but never documented where Phase 12 can find it
**What goes wrong:** Phase 12 implements the wrong import/digest behavior because the policy record is only in a chat log.
**Why it happens:** Policy decisions are invisible unless written into the phase artifacts.
**How to avoid:** Phase 11 PLAN.md + code comments in `custom.go` carry the pin rationale and the import/digest policy references; RESEARCH.md records both policies explicitly (below).
**Warning signs:** Phase 12 plan re-litigating the `Image` field or the digest capture point.

### Pitfall 5: Ref grammar test too weak (name-only, no domain/tag assertions)
**What goes wrong:** `reference.ParseNormalizedNamed("ghcr.io/x:1.0.3")` succeeding proves less than the contract needs; a ref could parse yet be unqualified or untagged (e.g. implicit `latest`).
**Why it happens:** A single parse call feels sufficient.
**How to avoid:** Assert `Domain == "ghcr.io"`, assert `NamedTagged` interface with `Tag() != "latest"` (grammar test in Code Examples).
**Warning signs:** Tests passing for a ref with no domain or no explicit tag.

## Code Examples

### Ref Grammar Validation (CIM-02 + CIM-08) — `custom_test.go`
```go
// Source: API verified from module cache this session —
// ParseNormalizedNamed (normalize.go:56), Domain (reference.go:156),
// Path (reference.go:165), TagNameOnly (normalize.go:230),
// taggedReference.Tag (reference.go:417).
package create

import (
	"testing"

	"github.com/distribution/reference"
)

// TestCuratedRefsGrammar: every curated ref must parse with the Docker CLI's
// exact grammar, be fully qualified on ghcr.io, carry an explicit tag, and
// never be bare "latest" (CIM-02, CIM-08 digest-pin policy).
func TestCuratedRefsGrammar(t *testing.T) {
	names := CustomImageNames()
	if len(names) == 0 {
		t.Fatal("curated image list must be non-empty (CIM-02)")
	}
	for _, name := range names {
		ref, ok := CustomImageRef(name)
		if !ok {
			t.Fatalf("CustomImageRef(%q) must resolve every name from CustomImageNames()", name)
		}
		parsed, err := reference.ParseNormalizedNamed(ref)
		if err != nil {
			t.Fatalf("ref %q must parse with distribution/reference grammar: %v", ref, err)
		}
		if reference.Domain(parsed) != "ghcr.io" {
			t.Fatalf("ref %q must be fully qualified on ghcr.io, got domain %q", ref, reference.Domain(parsed))
		}
		tagged, ok := parsed.(reference.NamedTagged)
		if !ok {
			t.Fatalf("ref %q must carry an explicit tag (no implicit latest)", ref)
		}
		if tagged.Tag() == "latest" {
			t.Fatalf("ref %q uses bare latest — digest-pin policy requires a versioned tag (CIM-08)", ref)
		}
	}
}
```

### Map Invariants (CIM-02) — `custom_test.go`
```go
// TestCustomImageNamesSorted: names are sorted — deterministic help + errors.
func TestCustomImageNamesSorted(t *testing.T) {
	names := CustomImageNames()
	for i := 1; i < len(names); i++ {
		if names[i-1] >= names[i] {
			t.Fatalf("names must be strictly sorted, got %v", names)
		}
	}
}

// TestValidateCustomImageCaseSensitive: exact case-sensitive match (CIM-03).
func TestValidateCustomImageCaseSensitive(t *testing.T) {
	for _, wrong := range []string{"Dind-Official-Full", "DIND-OFFICIAL-FULL", "Dind-Official-Full-Minimal", ""} {
		if err := ValidateCustomImage(wrong); err == nil {
			t.Errorf("ValidateCustomImage(%q) = nil, want error (case-sensitive, CIM-03)", wrong)
		}
	}
}
```

### Policy Records (CIM-08, CIM-16) — documentation that Phase 12 consumes
```markdown
## Digest-Pin Policy (locked Phase 11, implemented Phase 12)
- Curated map pins versioned tag `1.0.3` on both refs (live-verified on GHCR 2026-08-17:
  full → [1.0.0, 1.0, v1.0.0, latest, 1.0.1, v1.0.1, 1.0.2, v1.0.2, 1.0.3, v1.0.3];
  minimal → [1.0.3, 1.0, v1.0.3, latest]).
- Digest captured POST-pull from the local image (PullImageState → RepoDigests,
  `[VERIFIED: internal/dockerops/dockerops.go:137-142]`) — never pre-pull DistributionInspect (TOCTOU).
- Pull producing no RepoDigests → fail closed with rollback; empty digest must not reach env.json.

## Import-Substitution Policy (locked Phase 11, implemented Phase 12)
- env.json gains additive omitempty `Image` field (D-34 precedent; schema stays "1").
- import.go imageReference (currently `[VERIFIED: internal/lifecycle/import.go:638]`
  `return "docker:" + env.Version + "-dind"`) first honors env.Image verbatim;
  falls back to docker:<Version>-dind when absent (legacy archives).
- Recorded ref validated at import with the existing digest-mismatch check
  (`verifyImageState`, `[VERIFIED: internal/lifecycle/import.go:620-636]`).
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| Curated refs as `:latest` (milestone research found both images' original tags) | Versioned-tag pin `1.0.3` in the map + post-pull digest capture | v1.3 (this phase) | "Tested" claim becomes verifiable; env.json digest records what actually ran (moby#22011 RepoDigests semantics) |
| Import derives image from `Version` alone | Additive `Image` field + import by recorded ref | v1.3 (Phase 12 impl, policy locked here) | Export→import preserves custom image identity — closes the data-fidelity gap (PITFALLS P1) |

**Deprecated/outdated:**
- **`latest`-tagged curated refs:** rejected by the digest-pin policy (CIM-08). If a tag ever moves, the post-pull digest is still the recorded truth.
- **Pre-pull `DistributionInspect` digest as the env.json digest** (current create path `[VERIFIED: internal/create/create.go:166-175,195]`): stays on the default path (index-digest semantics unchanged, behavior byte-identical), but the custom path captures post-pull — the TOCTOU gap is closed only there per CONTEXT.

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|-------|---------|---------------|
| A1 | `map[string]string` is the right container for the curated list (vs. ordered slice of structs) | Architecture Patterns | LOW — both work; map + `sort.Strings` on access is simplest; invariants are test-guarded either way |
| A2 | Docker CLI error-style convention (`invalid … %q: must be one of […]`, `See 'docker … --help'.` on command errors) | Code Examples | LOW — exact wording is Claude's discretion; tests pin substrings, so wording change = test edit, not contract break |
| A3 | `go get github.com/distribution/reference@v0.6.0` performs only the indirect→direct block move with zero module-graph change | Standard Stack | VERY LOW — same version already resolved in go.mod/go.sum; worst case the tool re-adds `// indirect` if no code imports it yet (aesthetic, not functional); implementation order: write custom_test.go importing it first, then `go mod tidy` promotes it |
| A4 | Multi-arch digest semantics (index vs platform manifest) for the custom path | Policy Records | LOW for Phase 11 — consumers treat digest as opaque (list/export metadata); consistency matters more than level; Phase 12 captures RepoDigests (platform-level for the pulled platform); no re-decision needed in Phase 11 |

## Open Questions (RESOLVED)

1. **Exact error wording for unknown-name**
   - What we know: D-33 requires actionable errors naming the violated rule; `ValidateName` uses `invalid environment name %q: …` (`[VERIFIED: internal/create/name.go:36-46]`); FEATURES.md suggests `invalid value "foo" for --custom-image: must be one of […]`.
   - What's unclear: Whether the message lives entirely in `ValidateCustomImage` (pure) or gets a command-layer prefix (cobra error style).
   - Recommendation: Keep the full message in `ValidateCustomImage` — one wording, one place, test-pinned; command layer returns it as-is. Planner may finalize wording (discretion), but the shape above is the recommended default.
   - RESOLVED: PLAN Task 1 pins `invalid custom image %q: must be one of [%s]` with choices from `CustomImageNames()` (D-33 style, test-asserted substring).

2. **`1.0.3` vs `v1.0.3` tag spelling**
   - What we know: BOTH exist on both images (live-verified this session).
   - What's unclear: Which spelling is canonical for `manprint` (the full image has `1.0.x` and `v1.0.x` series; minimal has both `1.0.3` and `v1.0.3`).
   - Recommendation: Use `1.0.3` per CONTEXT's example and the milestone research's convention. Non-risky either way — the pin only needs to exist and not be `latest`.
   - RESOLVED: map values pin `1.0.3` (no `v` prefix) on both curated refs.

3. **Where the digest-pin/import policy records physically land**
   - What we know: Both policies are locked in CONTEXT.md decisions; Phase 12 needs them at plan time.
   - What's unclear: Whether a standalone policy doc is warranted or code comments + PLAN.md suffice.
   - Recommendation: Code comments in `custom.go` + this RESEARCH.md's Policy Records block + Phase 11 PLAN.md notes. No new doc file (project has no policy-doc precedent; docs are Phase 13's CIM-20).
   - RESOLVED: PLAN.md `## Policy Records` block + custom.go doc comment (no new doc file).

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|------------|------------|-----------|---------|----------|
| Go toolchain | build + unit tests | ✓ | go1.26.1 (go.mod requires 1.25.9 — satisfied) | — |
| `distribution/reference` module | custom_test.go imports | ✓ (in local module cache + go.sum) | v0.6.0 | — |
| Docker daemon | e2e only (`make test-e2e`) | not required for Phase 11 | — | Phase 11 gate = `go test ./...` (unit); e2e re-run in Phase 13 |

**Missing dependencies with no fallback:** none — Phase 11 is code-only (new pure file + tests + go.mod promotion). No daemon contact, no registry access, no network needed for implementation or verification.

**Baseline check performed this session:** `go test ./internal/create/...` → `ok` (cached). Current tree is green before any Phase 11 change.

## Security Domain

> `security_enforcement: true` in `.planning/config.json` (ASVS level 1) — included.

### Applicable ASVS Categories

| ASVS Category | Applies | Standard Control |
|---------------|---------|-----------------|
| V2 Authentication | no | — (pure map/validation code; no sessions) |
| V3 Session Management | no | — |
| V4 Access Control | no | — (no resources gated in this phase) |
| V5 Input Validation | yes | Exact case-sensitive map lookup (`ValidateCustomImage`); no regex, no parsing of user input; validated pre-mutation (D-31) — the Phase 12 flag value is the first user-controlled input to touch this contract |
| V6 Cryptography | no | — (no crypto in this phase; digest handling is Phase 12 via existing go-digest) |

### Known Threat Patterns for {stack}

| Pattern | STRIDE | Standard Mitigation |
|---------|--------|---------------------|
| Supply-chain tampering of the promoted module | Tampering | `go.sum` hash anchor `[VERIFIED: go.sum:29-30]`; module already vetted via the docker/cli graph — promotion adds no new trust surface |
| Curated ref drift to unvetted content (`:latest` moves) | Tampering | Versioned-tag pin `1.0.3` in the map (CIM-08) + post-pull digest capture (Phase 12) — "vetted" refers to a fixed artifact |
| Input confusion (case/typo variants silently accepted) | Spoofing | Exact case-sensitive map lookup; unknown → hard error listing choices; no fuzzy/partial/implicit-latest (CIM-03) |
| Validation bypass via programmatic `create.Run` callers | — | `Run` re-validates `CustomImage` at the top (defense in depth, same placement as `ValidateName` `[VERIFIED: internal/create/create.go:136-139]`) |

## Sources

### Primary (HIGH confidence — all verified by reading this session)
- `internal/create/name.go:34-47` — ValidateName error shapes (D-31/D-32/D-33 pattern to mirror); quoted verbatim in Patterns
- `internal/create/name_test.go:33-58` — substring-pinning test pattern (cases `UPPER`, `with space`, `a/b`, `a:b`, `ünïcode`, `dcontext-x`, `""`)
- `internal/create/tag.go:21-77` — Distributor interface, HostVersion, ResolveTag, chainCandidates (step-3 seam; only version-chain knowledge)
- `internal/create/create.go:22-51,133-175,195,249` — RunOptions, HostOps interface, Run step 3 (`// 3. Host version + resolved tag chain (D-35) — never implicit latest.`, `create.go:166-175`), `imageRef := "docker:" + tag + "-dind"` (`create.go:195`), pre-mutation validation (`create.go:136-139`)
- `internal/create/create_test.go:29-99` — fakeHost/fakeCtx error-injection map patterns (Phase 12 reuses for branch tests)
- `internal/registry/env.go:30-46` — Env struct: `SchemaVersion, Name, Version, CreatedAt, Status, PreviousContext, Port, Digest` (Digest = D-35 field; omitempty precedent D-34; Image field additive in Phase 12)
- `internal/dockerops/dockerops.go:24-32,137-142` — ImageState (RepoDigests), `PullImageState` (post-pull capture seam for Phase 12)
- `internal/dockerops/distribution.go:13,24-30` — ErrTagNotFound sentinel, DistributionInspect (manifest-unknown mapping)
- `internal/lifecycle/import.go:620-638` — `verifyImageState` (digest-mismatch check, reused for recorded ref), `imageReference(env) = "docker:" + env.Version + "-dind"` (import.go:638, substitution site)
- `cmd/dcontext/create.go:38-77` — command layer: Guard → ValidateName → mutationRoots → locks → pinned host → create.Run (no flags today; flag + pre-check land Phase 12)
- `cmd/dcontext/export.go:50` — `cmd.Flags().BoolVar(&stdout, "stdout", false, …)` cobra flag convention precedent
- `go.mod:27` — `github.com/distribution/reference v0.6.0 // indirect`; `go.sum:29-30` — v0.6.0 h1: hash
- Go module cache `distribution/reference@v0.6.0` — `ParseNormalizedNamed` (normalize.go:56), `Domain` (reference.go:156), `Path` (reference.go:165), `TagNameOnly` (normalize.go:230), `taggedReference.Tag` (reference.go:417)
- Live GHCR registry API (2026-08-17, this session): full tags `[1.0.0, 1.0, v1.0.0, latest, 1.0.1, v1.0.1, 1.0.2, v1.0.2, 1.0.3, v1.0.3]`; minimal tags `[1.0.3, 1.0, v1.0.3, latest]`
- `.planning/config.json` — `nyquist_validation: false` (Validation Architecture section omitted per workflow), `security_enforcement: true`

### Secondary (MEDIUM confidence)
- `.planning/research/SUMMARY.md`, `FEATURES.md`, `PITFALLS.md`, `STACK.md` (2026-08-17, v1.3 milestone research) — ecosystem conventions (docker CLI error style, cobra#1081/pflag#236 no-native-choices, RepoDigests semantics moby#22011), import-substitution analysis (P1), digest TOCTOU (P2), unknown-name validation (P4), help no-daemon (P5)
- `.planning/milestones/v1.2-REQUIREMENTS.md` — HLP-06 help contract (help must not contact daemon)
- `.planning/phases/11-curated-image-map-resolution-contract/11-CONTEXT.md` — locked decisions (quoted verbatim in User Constraints)

### Tertiary (LOW confidence)
- None affecting Phase 11 recommendations — every claim here is either in-repo source (read), module-cache source (read), or live registry data (queried). The only `[ASSUMED]` items are the four in the Assumptions Log (map container type, error wording, go-get mechanics, multi-arch digest level), all LOW-risk.

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH — promotion target verified in go.mod/go.sum/module cache; API signatures read from source; no new modules
- Architecture: HIGH — map API, validation placement, and seam boundaries confirmed against actual code (import paths, HostOps, create.Run step 3, import.go:638)
- Pitfalls: HIGH — every pitfall grounded in in-repo patterns (D-31/D-33/HLP-06) or live registry facts; no ecosystem-convention-only claims

**Research date:** 2026-08-17
**Valid until:** 2026-09-16 (30 days — stable; the only fast-moving fact, GHCR tag `1.0.3` existence, was live-verified today and is pinned in the map regardless)