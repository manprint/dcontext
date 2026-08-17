# Phase 12: Create Pipeline Branch and CLI Surface - Context

**Gathered:** 2026-08-17
**Status:** Ready for planning

<domain>
## Phase Boundary

Phase 12 wires the curated map (Phase 11) into the create pipeline and CLI: `create --custom-image <name>` selects a curated ref used as-is (host-version chain skipped), post-pull digest capture persists into env.json, the env Image field records curated identity (import honors it verbatim), and the stderr version-mismatch warning stays non-blocking. Default behavior (flag absent) stays byte-identical. All existing pipeline guarantees (TLS bootstrap, port allocation, locking, write-ahead rollback, stderr-only diagnostics) are preserved. Phase 12 delivers the pipeline branch + CLI surface — NOT the UAT scenario (Phase 13).
</domain>

<decisions>
## Implementation Decisions

### Digest Capture (post-pull)
- **D-49:** Custom path captures digest POST-pull from the local image (`RepoDigests`, via `PullImageState`) and persists it in env.json `digest` (CIM-05); a pull yielding no RepoDigests fails closed with rollback (D-41 invariant — empty digest must not reach env.json).
- **D-50:** Default path (flag absent) keeps the existing pre-pull `DistributionInspect` digest source — byte-identical default behavior (CIM-14); default pipeline and tests keep passing unchanged.

### Version-Mismatch Warning (custom path)
- **D-51:** Custom path preserves the non-blocking stderr warning comparing env daemon version vs host version (informative — custom image is not host-paired; CIM-07).
- **D-52:** Fails safe on the custom path: host-version read failure → omit warning, proceed (no abort — the warning can't be computed; D-47).

### env.json Image Field (provenance)
- **D-53:** env.json gains additive, omitempty `Image` field recording the curated image identity; written on the custom path only (D-46, no schema bump, D-34 precedent). Default path leaves `Image` empty.
- **D-54:** Import of a custom environment rebuilds by the recorded `Image` ref verbatim (no `docker:<Version>-dind` substitution; CIM-12). Legacy archives without `Image` fall back to `docker:<Version>-dind` (D-37, backward compatible).

### CLI Surface (flag + validation)
- **D-55:** Flag is `--custom-image <name>` on `create` (CIM-01); an absent flag keeps host-version-paired dind behavior unchanged (CIM-14).
- **D-56:** Dual validation placement (D-31, mirroring `ValidateName`): cmd-layer pre-check (cheap, pre-lock, pre-mutation) + `create.Run` top-of-function re-validation (defense in depth for programmatic callers).
- **D-57:** Validation precedence fixed: `--custom-image` name validated first (cheap, no daemon), then env-name validation (CIM-10).
- **D-58:** `create --help` lists the `--custom-image` flag and tested names sourced from `CustomImageNames()` (same map — no drift); help remains side-effect-free (no daemon contact, no registry query, no locks, no mutation — HLP-06, D-44).

### Claude's Discretion
- Whether the custom-path digest capture is implemented by extending `HostOps.PullImage` to return `ImageState` or adding a new `PullImageState`-style seam; the exact `HostOps`/`create.go` branch shape.
- Exact wording of the custom-path stderr warning and help text (within the locked shapes above).
- Whether `env.Image` stores the full ref or the curated name+tag form (full ref recommended — provenance).

</decisions>

<code_context>
## Existing Code Insights

### Reusable Assets
- `internal/create/custom.go` — curated map + `CustomImageRef`/`CustomImageNames`/`ValidateCustomImage` (Phase 11, the selection + validation source).
- `internal/create/tag.go` — `ResolveTag`/`chainCandidates`/`Distributor` (the host-version chain the custom path skips; seam at `create.go:166-175` step 3).
- `internal/create/create.go` — `RunOptions` (HostOps/CtxOps/Waiter/Verifier/PortReserve), `Run` step-3 branch point (lines 166-175), `imageRef := "docker:" + tag + "-dind"` (line 195).
- `internal/dockerops/dockerops.go` — `PullImageState` (line 137) returns `ImageState` with `RepoDigests`; `Host` implements the seam.
- `internal/registry/env.go` — `Env` schema with `Digest` (D-35) and omitempty precedent (D-34); `Image` field to add (D-53).
- `internal/lifecycle/import.go` — `imageReference` (line 638, `"docker:" + env.Version + "-dind"`), `verifyImageState` (lines 620-636, digest-mismatch check).
- `cmd/dcontext/create.go` — command layer, `newCreateCommand`, `lifecycle.Guard` → `create.ValidateName` order (CIM-10 target: `ValidateCustomImage` first).

### Established Patterns
- Consumer-side interfaces (Distributor, HostOps) with fake-based unit tests (`create_test.go` fakes implement HostOps).
- Validation first, before any mutation (D-31); errors to stderr, stdout data-pure.
- `go vet` + `go test` gates; no new dependencies (promote `distribution/reference` v0.6.0 already direct since Phase 11).

### Integration Points
- `create.go` step 3: branch — custom path resolves via `CustomImageRef` + `PullImageState`; default path keeps `ResolveTag`.
- `cmd/dcontext/create.go` `RunE`: add `--custom-image` flag, `ValidateCustomImage` pre-check, pass through `RunOptions`.
- `import.go:638` `imageReference`: honor `env.Image` verbatim, fallback to `docker:<Version>-dind`.
- `env.go`: add `Image string \`json:"image,omitempty"\``.

</code_context>

<specifics>
## Specific Ideas

No specific requirements beyond the locked decisions — standard dcontext conventions apply.

</specifics>

<deferred>
## Deferred Ideas

- Shell completion for `--custom-image` values (`RegisterFlagCompletionFunc` over the map) — FUT-CIM-01.
- "Did you mean" suggestions on unknown names — not in scope.
- More curated images / user-extensible list via config file — FUT-CIM-04.
- `Image` provenance surfaced in `list`/`inspect` display — not in scope.

</deferred>
