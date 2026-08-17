# Phase 11: Curated Image Map and Resolution Contract - Context

**Gathered:** 2026-08-17
**Status:** Ready for planning

<domain>
## Phase Boundary

Phase 11 locks the custom-image contract BEFORE implementation: the curated name→ref map as a code constant (single source of truth for help, validation, and resolution), exact-case-sensitive-match validation that fails hard pre-mutation, the digest-pin policy (post-pull capture, versioned-tag preference), and the import-substitution decision (additive `Image` field + import by recorded ref). No data-plane, safety, or default create behavior changes. Phase 11 delivers the map, validation contract, policy decisions, and unit tests — NOT the create pipeline branch (Phase 12) or UAT (Phase 13).

</domain>

<decisions>
## Implementation Decisions

### Import-Substitution Policy
- **D-36:** Custom env export→import preserves image identity: env.json gains an additive, omitempty `Image` field; import pulls by the recorded ref verbatim (import.go:638 no longer derives image from `Version` alone).
- **D-37:** Import path: when `Image` field is absent (legacy archives), fall back to `docker:<Version>-dind` (backward compatible).
- **D-38:** Recorded ref validated at import using the same digest-mismatch check; ref parsed with `distribution/reference` grammar (test-time validation only).

### Digest-Pin Policy
- **D-39:** Digest captured POST-pull from the local image (`RepoDigests`) — records what actually ran; never pre-pull inspect (avoids TOCTOU).
- **D-40:** Curated refs prefer versioned tags (e.g. 1.0.3) or digest-pinned refs over bare `:latest`.
- **D-41:** A pull producing no RepoDigests fails closed with rollback (digest is a D-35 invariant; empty digest must not reach env.json).

### Curated Map Contract
- **D-42:** Curated name→ref map is a code constant in a new pure package `internal/create/custom.go` — single source of truth for help, validation, and resolution.
- **D-43:** Two entries: `dind-official-full` → `ghcr.io/manprint/dind-official-full:<versioned-tag>`, `dind-official-full-minimal` → `ghcr.io/manprint/dind-official-full-minimal:<versioned-tag>`; names sorted; non-empty-list unit test.
- **D-44:** Help lists names from the same map constant via flag usage string; side-effect-free (HLP-06) — never resolved at help time.
- **D-45:** Unknown name → hard error listing valid choices, exact case-sensitive match, before ANY mutation (D-31), non-zero exit, stderr. No fuzzy/partial/implicit-latest fallback.

### env.json & Edge Behaviors
- **D-46:** Additive `Image` field, omitempty, no schema bump (D-34 precedent) — provenance for list/inspect/import.
- **D-47:** Host-version read failure on custom path → best-effort: omit warning, proceed (custom create does not abort because the warning can't be computed).
- **D-48:** `env.Version` = actual env daemon version (e.g. 29.7.2), not a host-paired tag; warning text unchanged, non-blocking.

### Claude's Discretion
- Exact error message wording for unknown-name (follow docker CLI error style).
- Versioned-tag exact value if 1.0.3 differs from live GHCR tags at plan time (verify live).
- Whether `DistributionInspect` is reused for custom-ref inspect or only for pull; digest seam shape on HostOps.

</decisions>

<code_context>
## Existing Code Insights

### Reusable Assets
- `internal/create/tag.go` — `ResolveTag`/`chainCandidates` (step-3 seam; the ONLY place version-chain knowledge lives). Distributor interface + `HostVersion` reusable as-is.
- `internal/dockerops/distribution.go` — `DistributionInspect`, `ErrTagNotFound` (manifest inspection on pinned host client, SEC-03).
- `internal/dockerops/pull.go` — `PullImage`, `PullImageState` (HostOps seam; digest capture extension point).
- `internal/registry/env.go` — `Env` schema with existing `Digest` field (D-35) and omitempty precedent (D-34).
- `internal/lifecycle/import.go:638` — `imageReference(env) = "docker:" + Version + "-dind"` (the substitution site to fix).
- `cmd/dcontext/create.go` — command layer, validation order (Guard → ValidateName), no flags today.

### Established Patterns
- Consumer-side interfaces (Distributor, HostOps) with fake-based unit tests (`create_test.go` fakes implement HostOps).
- Validation first, before any mutation (D-31); errors to stderr, stdout data-pure.
- No new dependencies: promote `distribution/reference` v0.6.0 from indirect to direct (already in go.sum).
- Pinned host socket client only (SEC-03) — no standalone registry client (go-containerregistry etc. REJECTED).

### Integration Points
- New file `internal/create/custom.go` (map + `CustomImageRef`/`CustomImageNames` lookups).
- `create.Run` step 3 (create.go:166-175) — branch point in Phase 12; Phase 11 only defines the map/contract.
- `RunOptions` — `CustomImage string` field added in Phase 12; Phase 11 defines validation contract.
- env.json `Image` field — Phase 11 defines schema decision; Phase 12 implements scan/write.
- import.go `imageReference` — Phase 12 honors recorded ref; Phase 11 locks policy.

</code_context>

<specifics>
## Specific Ideas

- Full image refs stay internal to the map — never exposed in help or list (stated requirement).
- `create --custom-image` has no shorthand (consistent with plugin).
- Env schema: recommended `Image` field closes import traceability + list debuggability (research recommendation, accepted).

</specifics>

<deferred>
## Deferred Ideas

- Shell completion for `--custom-image` values (v1.3.x).
- `Did you mean` suggestions for near-miss names (v1.3.x, only if UAT shows typo friction).
- More curated images / curation metadata (v2+; each image needs a test gate).
- User-extensible image list via config file (explicitly OUT of scope — no config file precedent).
- env.json `Image` field provenance for `list` display (decision is schema-only in Phase 11; list display not required).

</deferred>