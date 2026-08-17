# Requirements: v1.3 custom-image

**Milestone:** v1.3
**Goal:** Let users select a curated, tested custom dind image via `create --custom-image <name>`, preserving existing behavior, data streams, and safety guarantees.
**Phase range:** 11-13

## Curated Image Map and Selection

- [x] **CIM-01** `create` accepts `--custom-image <name>`; a valid name selects the curated custom image (full ref used as-is); an absent flag keeps the existing host-version-paired dind behavior unchanged.
- [x] **CIM-02** The curated name→ref map is a code constant in a pure package (`internal/create/custom.go`); it is the single source of truth for help, validation, and resolution; names are sorted and the list is non-empty (test-guarded).
- [x] **CIM-03** Unknown `--custom-image` names fail hard before any mutation with a non-zero exit and a stderr message listing the valid choices; matching is exact and case-sensitive (no fuzzy/partial/implicit-latest fallback).
- [x] **CIM-04** The custom path uses the full internal ref as-is and skips the host-version tag chain; `ServerVersion` remains a best-effort read only for the mismatch warning.

## Digest, Version, and Provenance

- [x] **CIM-05** The image digest is captured after the pull from the local image (`RepoDigests`) and persisted in env.json `digest`; a pull producing no digest fails closed with rollback.
- [x] **CIM-06** env.json records the actual env daemon version on both paths; on the custom path this is the custom image's real version, not a host-paired tag.
- [x] **CIM-07** The stderr version-mismatch warning is preserved and non-blocking; it fails safe (omit warning and proceed) when the host version cannot be read on the custom path.
- [x] **CIM-08** The digest-pin policy prefers versioned tags or digest-pinned refs over bare `:latest` in the curated map, and the chosen policy is documented.
- [x] **CIM-11** env.json gains an additive, omitempty `Image` field recording the curated image identity for provenance; no schema migration is required.
- [x] **CIM-12** Import of a custom environment rebuilds by its recorded image ref (no stock `docker:<Version>-dind` substitution), preserving image identity.
- [x] **CIM-13** Export→import roundtrip of a custom environment preserves image identity and digest.

## Help and Validation

- [x] **CIM-09** `create --help` shows the `--custom-image` flag and lists the tested names sourced from the same curated map; help remains side-effect-free (no daemon contact, no registry query, no locks, no mutation — HLP-06).
- [x] **CIM-10** Validation precedence is fixed and tested: `--custom-image` name is validated first (cheap, no daemon), then the existing env-name validation (D-31 order preserved).

## Safety and Backward Compatibility

- [x] **CIM-14** Default behavior is unchanged when the flag is absent; existing create pipeline and tests keep passing.
- [x] **CIM-15** The full create safety pipeline is preserved for custom images: TLS bootstrap, port allocation, locking, write-ahead rollback, and stderr-only diagnostics.
- [x] **CIM-16** The import-substitution policy is decided and documented (additive `Image` field + import by recorded ref recommended); the custom path stays decoupled from the host-version chain.

## Verification and Documentation

- [x] **CIM-17** Unit tests cover the curated map, exact-match validation, the resolution branch, post-pull digest capture, env Image field, and unchanged default path.
- [x] **CIM-18** Automated UAT adds a dedicated custom-image scenario: create with both curated names, env running, env.json digest (`sha256:` prefix) and version, unknown-name error, and stop→start lifecycle. The version-mismatch warning is asserted as NON-BLOCKING only (presence depends on host-vs-custom version match; presence/absence deterministically unit-tested — D-59).
- [x] **CIM-19** The suite stays clean-host compliant: PRE-FLIGHT ghcr reachability check (never silently skipped), one pull per variant, and a documented owned-marker residue policy in POST-CLEANUP.
- [x] **CIM-20** User-facing and testing documentation match the implemented flag, map, digest, warning, and import behavior.

## Deferred Future Requirements

- **FUT-CIM-01** Shell completion for `--custom-image` values (`RegisterFlagCompletionFunc` over the map).
- **FUT-CIM-02** `Did you mean` suggestions for near-miss names.
- **FUT-CIM-03** Additional curated images and per-image curation metadata (tested-with version, caveats).
- **FUT-CIM-04** User-extensible image lists via configuration file.

## Explicitly Out Of Scope

- Arbitrary `--image <full-ref>` input; full refs exposed in help or list.
- Fuzzy, partial, or case-insensitive name matching; implicit `latest` fallback.
- Registry search or auto-discovery of images; re-resolving tags on every create.
- Interactive prompt when the flag is omitted.
- Persistent logging configuration files or additional logging sinks (see v1.2 FUT-01/FUT-06).
- macOS/Windows, rootless dind, multi-host orchestration, or a web UI.
- Manual-only verification; all user-facing requirements require automated unit, integration, or UAT evidence.

## Traceability

| Requirement | Phase | Verification | Status |
|---|---|---|---|
| CIM-01 | Phase 12 | TBD | Complete |
| CIM-02 | Phase 11 | TBD | Complete |
| CIM-03 | Phase 11 | TBD | Complete |
| CIM-04 | Phase 12 | TBD | Complete |
| CIM-05 | Phase 12 | TBD | Complete |
| CIM-06 | Phase 12 | TBD | Complete |
| CIM-07 | Phase 12 | TBD | Complete |
| CIM-08 | Phase 11 | TBD | Complete |
| CIM-09 | Phase 12 | TBD | Complete |
| CIM-10 | Phase 12 | TBD | Complete |
| CIM-11 | Phase 12 | TBD | Complete |
| CIM-12 | Phase 12 | TBD | Complete |
| CIM-13 | Phase 12 | TBD | Complete |
| CIM-14 | Phase 12 | TBD | Complete |
| CIM-15 | Phase 12 | TBD | Complete |
| CIM-16 | Phase 11 | TBD | Complete |
| CIM-17 | Phase 11 | TBD | Complete |
| CIM-18 | Phase 13 | TBD | Complete |
| CIM-19 | Phase 13 | TBD | Complete |
| CIM-20 | Phase 13 | TBD | Complete |
