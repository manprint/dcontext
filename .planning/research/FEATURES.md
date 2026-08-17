# Feature Research: `create --custom-image` (v1.3)

**Domain:** Curated custom-image selection for a Docker CLI plugin (`docker dcontext create`)
**Researched:** 2026-08-17
**Overall confidence:** MEDIUM (codebase-grounded behavior HIGH; ecosystem conventions MEDIUM, websearch-verified)

## Scope

Subsequent milestone on an existing product. Everything below is scoped ONLY to the new
feature: `create --custom-image <name>` selecting from a built-in curated tested list of
custom dind images. Default behavior, data streams, safety guarantees, and the other
commands must remain unchanged. Existing create pipeline (write-ahead rollback, TLS
bootstrap, port allocation, locking, stderr-only diagnostics) is reused as-is.

## Expected Behavior (user-visible contract)

### CLI surface

- `docker dcontext create --custom-image <name> <env-name>`
- Flag: `--custom-image` (string, no shorthand — consistent with the rest of the plugin).
- Help (`create --help`) MUST show the flag AND list the tested image names. Names are
  short kebab-case identifiers (`dind-official-full`, `dind-official-full-minimal`);
  full refs (`ghcr.io/...`) stay internal to the mapping (stated requirement).
- Help must remain side-effect-free: no daemon contact, no registry query, no locks, no
  mutation (existing HLP-06 contract). The tested list is a compile-time constant — never
  resolved at help time.
- Help text: flag usage string lists choices inline, e.g.
  `--custom-image string  Use a tested custom dind image instead of the host-version-paired image (available: dind-official-full, dind-official-full-minimal)`
  (cobra/pflag has no native "choices" display — the list must be rendered by the usage
  string or the Long description; cobra#1081, pflag#236).

### Validation

- Unknown name → hard error before ANY mutation, non-zero exit, stderr. Message must list
  valid choices (convention: `invalid value "foo" for --custom-image: must be one of
  [dind-official-full dind-official-full-minimal]`, optionally with `Did you mean` for
  prefix typos — MEDIUM confidence, verified against cobra/pflag guidance and docker CLI
  error style `flag needs an argument ... See 'docker ... --help'.`).
- No fuzzy/partial matching. Exact case-sensitive match only (create-vite / devcontainer
  template convention).
- Validation must occur before any state mutation and before any daemon work (D-31
  "validation first" already governs the pipeline; the custom-name check joins it).

### Behavior when flag is set

- Custom image used as-is: full ref from the internal map, NO host-version tag chain
  (ResolveTag walk skipped).
- Digest captured after pull and recorded in `env.json` `digest` (existing D-35 field —
  reuse, no schema change needed).
- stderr version-mismatch warning preserved (same text as today:
  `warning: env daemon version X does not match host Y (recorded actual)`), non-blocking.
- Success line unchanged format on stderr; `version` = recorded env daemon version,
  `digest` = custom image digest (12-char prefix, as today).
- All existing pipeline guarantees hold: TLS bootstrap, port allocation, locks,
  write-ahead rollback, stdout purity.

## Feature Landscape

### Table Stakes (Users Expect These)

Missing any of these = feature feels broken/incomplete.

| Feature | Why Expected | Complexity | Notes |
|---------|--------------|------------|-------|
| `--custom-image` flag visible in `create --help` with tested list | Curated-selection UX convention: help is self-documenting; users must see choices without reading docs (create-vite lists presets in help; docker lists options in help) | LOW | Compile-time map; usage string lists names; HLP-06 side-effect-free |
| Unknown name → actionable error listing valid choices, no mutation | Standard choice-validation convention (cobra/pflag guidance, docker CLI error style); prevents silent typos | LOW | Validate pre-mutation (D-31); deterministic message + exit code |
| Valid name → curated ref used as-is, no host-version chain | Core stated requirement; custom images are not version-paired | LOW | Branch at pipeline step 3: skip ResolveTag; imageRef = full ref |
| Digest captured at pull and persisted in env.json | Existing D-35 reproducibility guarantee must extend to custom images; user can audit what actually ran | MEDIUM | Post-pull `RepoDigests[0]` (strip `name@` prefix) is authoritative for registry-pulled images (moby#22011); needs a new HostOps seam + fake updates |
| Version-mismatch warning preserved (stderr, non-blocking) | Existing behavior must not regress; custom images may legitimately differ from host | LOW | Same warning path as today; env.Version = recorded actual |
| Default behavior unchanged when flag absent | Backward compatibility; existing create pipeline and tests keep passing | LOW | Flag empty → existing path, zero behavior change |
| Automated unit + UAT coverage incl. dedicated custom-image scenario | Project hard contract (no manual verification; every new behavior tested) | MEDIUM | Unit: validation + mapping + branch; UAT: t-XX scenario following t-09/t-10 harness patterns; help-matrix assertion (HLP-03/05 style) |
| Full create safety pipeline preserved for custom images (TLS, port, locks, rollback) | Core value: reliable environments, no data loss, no broken state | LOW-MEDIUM | No new mechanisms; custom image must satisfy the entrypoint contract (see Differentiators/Pitfalls) |

### Differentiators (Competitive Advantage)

| Feature | Value Proposition | Complexity | Notes |
|---------|-------------------|------------|-------|
| Curated TESTED list, full refs internal to code | Users cannot inject arbitrary images → no supply-chain surprise; "tested" is a real guarantee, not a suggestion; distinguishes from `docker run`-style arbitrary refs | LOW | Map is a code constant; adding an image = review + test gate |
| Digest pinned in env.json at create time for custom images | Reproducible environments + audit trail (what was actually pulled, even under a mutable `:latest` tag) | MEDIUM | Digest reflects actual pulled manifest; `:latest` moves don't falsify history |
| Custom path decoupled from host-version chain | Environments can be created with curated images even when chain resolution would fail (unsupported/unknown host version); warning stays non-blocking instead of hard-fail | LOW | Only the ResolveTag walk is skipped; best-effort host-version read for the warning (see Edge Cases) |
| Stderr-discipline and data-plane purity preserved for the new flag | Matches plugin's established contract; scriptable create stays scriptable | LOW | No new stdout bytes; errors/warnings/progress all stderr |

### Anti-Features (Commonly Requested, Often Problematic)

| Feature | Why Requested | Why Problematic | Alternative |
|---------|---------------|-----------------|-------------|
| `--image <full-ref>` accepting arbitrary image refs | "Power users" want any image | Bypasses curated/tested guarantee; contradicts "full refs stay internal"; supply-chain and breakage risk (untested entrypoint breaks TLS bootstrap) | Curated map only; add images via code review |
| User-extensible image list via config file | Convenience | dcontext explicitly has NO config file (v1.2 out-of-scope, FUT-01/FUT-04 precedent); "tested" claim becomes unverifiable; scope creep | Compile-time map; feature request → new curated entry |
| Fuzzy / prefix / case-insensitive name matching | Tolerate typos | Hides typos, surprising resolution, non-deterministic; convention is exact match | Exact match + error listing choices (optionally `Did you mean`) |
| Interactive prompt when flag omitted | Discoverability | create must stay scriptable/non-interactive (A5, no-TTY discipline); prompts on stderr would break automation | Help lists the flag; no prompt |
| Implicit `latest`/fallback resolution for custom images | Convenience | Violates D-35 "never implicit latest"; digest pinning becomes meaningless | Explicit curated name; digest captured from actual pull |
| Registry search / auto-discovery of images | More choice | Scope creep, non-determinism, network dependency at help/validation time | Static curated list |
| Exposing full refs in `--help` or `list` | Transparency | Contradicts stated requirement "full refs stay internal"; refs may change without breaking CLI contract | Names in help; digest in env.json |
| Re-validating tag existence on every create / blocking on tag drift | Safety paranoia | Registry dependency during create adds failure modes; digest capture at pull already records truth | Pull + capture digest; proceed |

## Edge Cases (explicit decisions needed)

| Case | Expected behavior | Notes |
|------|-------------------|-------|
| Unknown `--custom-image` name | Hard error before any mutation; message lists valid names; non-zero exit; no daemon contact, no locks taken | Error precedence vs invalid env name must be fixed + tested |
| Empty curated list (defensive; cannot happen with a compile-time map) | Error `no custom images available` when flag set; unit test asserts the map is non-empty | Build-time invariant; test guards future refactors |
| Flag combined with default behavior | Mutually exclusive by design: flag set → custom path; flag absent → host-version chain. No "both" state, no conflict error needed | This IS the resolution of "flag combined with default" |
| Invalid env name + unknown custom name together | Deterministic precedence, tested. Recommend: validate custom-image name FIRST (cheap, no daemon), then existing ValidateName (keeps D-31 order visible) | Or pflag.Value for parse-time failure; pick one, document, test |
| Host version read fails with custom image | Best-effort: custom create should NOT abort because the warning can't be computed — omit warning and proceed (or fail? open decision — recommend proceed; chain path keeps failing as today) | Flag for planning phase |
| `:latest` tag moved between curation and create | Irrelevant to correctness: digest captured from actual pull records what ran | Digest is truth; no re-resolution |
| Pull succeeds but no RepoDigests (rare registry edge) | Fail closed with rollback (digest is a D-35 invariant; empty digest must not reach env.json) | `digest` is omitempty — an empty value would silently vanish |
| Custom image with broken entrypoint (no cert generation) | Curated images are TESTED precisely so this cannot happen; bootstrap step still fails safely → rollback with state hint (existing D-29 path) | Rationale for curation over arbitrary refs |

## Feature Dependencies

```
--custom-image flag (cmd layer)
    └──requires──> curated image map (code constant, name→full ref)
                       └──requires──> digest capture after pull (HostOps seam)
                           └──requires──> env.json digest field (EXISTS, D-35)

custom-image pipeline branch
    └──requires──> existing create pipeline steps 1-2, 4-12 (UNCHANGED)
    └──skips─────> ResolveTag host-version chain (step 3)
    └──uses─────> ServerVersion read (step 3, best-effort) for warning comparison

help listing of tested images
    └──requires──> curated map (single source of truth for help + validation)

UAT scenario + unit tests
    └──requires──> all of the above + existing test harness (lib.sh, runner, clean-host)
```

### Dependency Notes

- **[curated map] is the single source of truth**: help listing, validation, and image
  resolution must all read the same map — never three copies (help drift is the classic
  failure; HLP-02/HLP-05 gate).
- **[digest capture] touches the HostOps interface** (`PullImage` today): either extend
  `PullImage` to return the digest or add an `ImageInspect`-style method. `create_test.go`
  fakes implement HostOps — any interface change ripples there (unit tests must be updated
  in the same plan).
- **[env.json]**: `digest` field already exists (D-34/D-35, additive). Recording the
  custom image NAME would need a new optional field (additive, omitempty — D-34 precedent,
  no migration) — recommend it for `list`/inspect debuggability, but it is NOT required by
  the milestone text; flag as a planning decision.
- **[version semantics]**: with a custom image, `env.Version` = recorded env daemon
  version (same as default path). It will NOT equal a host-paired tag — acceptable; the
  digest carries image identity. `list` continues to work unchanged (Version is a string).
- **[existing steps 1-2, 4-12] untouched**: pre-checks, port allocation, write-ahead
  env.json(creating), pull, cert bootstrap, context create, env container, wait-ready,
  verify, success line — all reused verbatim; the branch is inserted only at step 3.

## MVP Definition

### Launch With (v1.3)

- [x] `--custom-image` flag with validation against the curated map (unknown → error listing choices, pre-mutation)
- [x] Curated map (2 entries) as code constant; help lists names from the same map; side-effect-free
- [x] Custom pipeline branch: skip ResolveTag, use full ref as-is
- [x] Digest capture post-pull + persisted in env.json
- [x] Version-mismatch warning preserved (stderr, non-blocking)
- [x] Unit tests (validation, mapping, branch, digest seam, env.json) + dedicated UAT scenario + help-matrix assertion; clean-host preserved

### Add After Validation (v1.3.x)

- [ ] Shell completion for `--custom-image` values (`RegisterFlagCompletionFunc` over the map) — triggers: cobra completion wired; trivial once map exists
- [ ] env.json optional `imageRef` field (custom image name in state) — triggers: users need `list`/inspect to show image identity
- [ ] `Did you mean` suggestions for near-miss names — triggers: UAT shows typo friction

### Future Consideration (v2+)

- [ ] More curated images (each requires a test gate — image is "tested" by definition of the list)
- [ ] Curation metadata (per-image tested-with version, known caveats) surfaced in help — why defer: complexity without user demand; names+digest cover v1.3

## Feature Prioritization Matrix

| Feature | User Value | Implementation Cost | Priority |
|---------|------------|---------------------|----------|
| Flag + curated map + unknown-name validation | HIGH | LOW | P1 |
| Help lists tested images (same map source) | HIGH | LOW | P1 |
| Custom branch (skip chain, ref as-is) | HIGH | LOW | P1 |
| Digest capture post-pull + env.json | HIGH | MEDIUM | P1 |
| Version warning preserved | MEDIUM | LOW | P1 |
| Unit + UAT automated coverage | HIGH (project contract) | MEDIUM | P1 |
| Completion for flag values | MEDIUM | LOW | P2 |
| `imageRef` field in env.json | MEDIUM | LOW | P2 |
| `Did you mean` suggestions | LOW | LOW | P3 |

**Priority key:**
- P1: Must have for launch (all required by milestone statement)
- P2: Should have, add when possible
- P3: Nice to have, future consideration

## Competitor Feature Analysis

| Feature | docker CLI (`docker run`) | devcontainer CLI | dcontext (our approach) |
|---------|--------------|------------------|-------------------------|
| Image selection | Arbitrary refs, user types everything | Curated template registry (containers.dev) + user refs | Curated tested list only; refs internal |
| Validation of choices | None (any ref accepted) | Registry lookup / local template scan | Exact match vs compile-time map, error lists choices |
| Help discoverability | `--help` lists flags, not images | `template list` command + docs | Flag usage string lists names; side-effect-free |
| Reproducibility | RepoDigests available but unpinned | Not digest-pinned | Digest captured and persisted in env.json (D-35) |
| Safety model | User responsibility | Community curation + explicit refs | Tested-before-listed curation; no injection path |

## Sources

- Cobra/pflag: no built-in flag-choice validation or choices-in-help — cobra#1081, pflag#236; cobra user guide (validation, ValidArgs positional-only, completions annotations, plugin help naming). Confidence: MEDIUM (verified, websearch)
- CLI error/help conventions: docker CLI reference (`See '... --help'.` on errors; options with defaults in help); CLI UX guidance (stderr for errors, stdout for help; actionable error messages). Confidence: MEDIUM (verified, websearch)
- Curated-preset CLIs: create-vite `--template` preset list in help; devcontainer CLI `template add`/`template list`; exact-match naming. Confidence: MEDIUM (verified, websearch)
- Digest capture: docker docs "Image digests" + `RepoDigests` semantics; moby#22011 (RepoDigests populated only for registry-pulled/pushed images; Image ID ≠ manifest digest); stackoverflow/GKE docs (`docker inspect .RepoDigests[0]` pattern). Confidence: MEDIUM (verified, websearch)
- Codebase ground truth (HIGH, read directly): `internal/create/create.go` (pipeline steps 1-12, RunOptions seams), `internal/create/tag.go` (ResolveTag chain, digest capture), `internal/dockerops/distribution.go` (DistributionInspect, ErrTagNotFound), `internal/dockerops/pull.go` (PullImage — no digest capture today), `internal/dockerops/dind.go` (bootstrap/env container configs take imageRef), `internal/registry/env.go` (Env.Digest exists, D-35), `cmd/dcontext/create.go` (command layer, no flags today), PROJECT.md (v1.3 scope), STATE.md/ROADMAP.md (phase numbering continues at 11).

---
*Feature research for: dcontext v1.3 custom-image*
*Researched: 2026-08-17*