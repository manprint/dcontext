# Roadmap: dcontext

## Overview

v1.3 adds `create --custom-image <name>`, selecting from a built-in curated tested list of custom dind images with internal full refs, digest-pinned provenance, and automated proof that default behavior, data streams, and safety guarantees are unchanged.

## Milestones

- ✅ **v1.0 Core dind Environments** - Phases 1-4 (shipped 2026-08-14)
- ✅ **v1.1 Import/Export Streaming** - Phases 5-7 (shipped 2026-08-15)
- ✅ **v1.2 logging-helper** - Phases 8-10 (completed 2026-08-15)
- 🚧 **v1.3 custom-image** - Phases 11-13 (in progress)

## Phases

- [x] **Phase 11: Curated Image Map and Resolution Contract** - Curated name→ref map as code constant, exact-match validation, pin policy, and import-substitution decision. (completed 2026-08-17)
- [x] **Phase 12: Create Pipeline Branch and CLI Surface** - `--custom-image` flag, step-3 resolution branch, post-pull digest capture, env Image field, and import honoring recorded ref. (completed 2026-08-17)
- [x] **Phase 13: Custom-Image UAT and Quality Gates** - Dedicated custom-image e2e scenario, help-matrix extension, clean-host residue policy, and documentation. (completed 2026-08-18)

## Phase Details

### Phase 11: Curated Image Map and Resolution Contract

**Goal**: Users get a deterministic, code-locked curated image map with exact-match selection, validated pre-mutation, and a decided import/digest policy that makes custom environments reproducible.
**Depends on**: Phase 7
**Requirements**: CIM-02, CIM-03, CIM-08, CIM-16, CIM-17
**Success Criteria** (what must be TRUE):

  1. The curated map is a code constant in a pure package (`internal/create/custom.go`) that is the single source of truth for help, validation, and resolution, with sorted names and non-empty-list test.
  2. Unknown `--custom-image` names fail hard before any mutation with a non-zero exit and a stderr message listing the valid choices; matching is exact and case-sensitive.
  3. The digest-pin policy is decided and documented (prefer versioned tags or digest-pinned refs over bare `:latest`; digest captured post-pull).
  4. The import-substitution policy is decided (additive `Image` field + import by recorded ref is recommended) and unit tests cover the map and validation contract.

**Plans**: 1/1 plans executed

Plans:

- [x] 11-01-PLAN.md — curated map constant + accessor/validation contract + policy records (CIM-02, CIM-03, CIM-08, CIM-16, CIM-17)

### Phase 12: Create Pipeline Branch and CLI Surface

**Goal**: Users can create custom-image environments where the curated ref is used as-is, digest and actual daemon version are recorded in env.json, warnings stay non-blocking, and import preserves image identity — with all existing pipeline guarantees intact.
**Depends on**: Phase 11
**Requirements**: CIM-01, CIM-04, CIM-05, CIM-06, CIM-07, CIM-09, CIM-10, CIM-11, CIM-12, CIM-13, CIM-14, CIM-15, CIM-17
**Success Criteria** (what must be TRUE):

  1. `create --custom-image <name>` accepts a curated name; custom path uses the full ref as-is (host-version chain skipped) while default behavior is byte-identical when the flag is absent.
  2. Digest is captured post-pull from the local image and persisted in env.json; a pull yielding no digest fails closed with rollback.
  3. env.json records the actual env daemon version on both paths; the version-mismatch warning stays stderr and non-blocking, and fails safe (omit + proceed) when the host version read fails.
  4. `create --help` lists the flag and tested names from the same map, side-effect-free; validation order (custom-image name, then env name) is fixed and tested.
  5. Import of a custom environment rebuilds by its recorded image ref (no stock-dind substitution), preserving image identity through export/import roundtrips.

**Plans**: 2/2 plans executed

Plans:

- [x] 12-01-PLAN.md — custom-image pipeline branch: Env.Image field, HostOps PullImageState seam, step-3/6/11 branches, digest capture + fail-closed, default byte-identity (CIM-04, CIM-05, CIM-06, CIM-07, CIM-10, CIM-11, CIM-14, CIM-15, CIM-17)
- [x] 12-02-PLAN.md — CLI surface + import honoring: --custom-image flag, validation order, map-sourced help, imageReference by recorded ref, roundtrip (CIM-01, CIM-09, CIM-10, CIM-12, CIM-13, CIM-17)

### Phase 13: Custom-Image UAT and Quality Gates

**Goal**: Users can rely on automated certification that custom-image create, help, streams, and import roundtrips work end-to-end with a self-cleaning, reachability-aware test suite and matching documentation.
**Depends on**: Phase 12
**Requirements**: CIM-18, CIM-19, CIM-20
**Success Criteria** (what must be TRUE):

  1. A dedicated custom-image UAT scenario creates with both curated names, asserting env running, env.json digest/version, non-blocking version-mismatch warning (D-59), and stop→start lifecycle.
  2. The help-matrix extension asserts unknown-name errors and `--help` listing both names under no-daemon, isolated HOME/DOCKER_CONFIG (HLP-06).
  3. Export→import roundtrip for a custom environment asserts image identity and digest preservation.
  4. The suite is clean-host compliant: PRE-FLIGHT ghcr reachability check (never silently skipped), one pull per variant, and a documented owned-marker residue policy in POST-CLEANUP.
  5. User-facing and testing documentation match the implemented flag, map, digest, and warning behavior.

**Plans**: 2/2 plans executed

Plans:

- [x] 13-01-PLAN.md — run.sh PRE-FLIGHT ghcr probe + skip recording (D-60), t-31 custom-image create, t-33 roundtrip (CIM-18, CIM-19)
- [x] 13-02-PLAN.md — t-32 no-daemon help matrix + docs sweep (CIM-18, CIM-20)

## Progress

| Phase | Plans Complete | Status | Verification Status | Completed |
|-------|----------------|--------|---------------------|-----------|
| 11. Curated Image Map and Resolution Contract | 1/1 | Complete    | — | 2026-08-17 |
| 12. Create Pipeline Branch and CLI Surface | 2/2 | Complete    | — | 2026-08-17 |
| 13. Custom-Image UAT and Quality Gates | 2/2 | Complete    | — | 2026-08-18 |
