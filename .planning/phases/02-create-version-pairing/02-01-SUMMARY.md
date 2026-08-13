---
phase: 02-create-version-pairing
plan: 01
subsystem: create
tags: [env-schema, validation, port-allocation, version-pairing, docker, dind, manifest-digest]

# Dependency graph
requires:
  - phase: 01-scaffold-registry-list
    provides: env.json schema (D-02), atomic WriteEnv, Scan, pinned host client (SEC-03)
provides:
  - internal/create package: ValidateName (LIFE-08), AllocatePort (D-20/D-21), HostVersion + ResolveTag (VER-01, D-35)
  - internal/dockerops DistributionInspect wrapper + ErrTagNotFound sentinel (Pitfall 4 mapper)
  - env.json additive schema extension: Port + Digest (D-34, A3)
  - Host facade delegations: DistributionInspect + ServerVersion
affects: [02-02-create-orchestration, 03-*, verifier]

# Actuals (#2632) — chars/4 over the realized diff (25,998 chars)
actuals:
  tokens: 6500
  tasks: 3
  commits: 5

# Tech tracking
tech-stack:
  added: [] # no new dependencies — moby client v0.5.1 API used as-is
  patterns:
    - Consumer-side interface seam over the moby client (Distributor) for daemon-free unit tests
    - Pure-function error mapper (mapDistributionError) for both-error-class unit testing (Pitfall 4)
    - Additive schema extension with omitempty + legacy-compat roundtrip test (A3)
    - Table-driven validator tests pinning exact per-class error substrings (D-33)

key-files:
  created:
    - internal/create/name.go
    - internal/create/name_test.go
    - internal/create/port.go
    - internal/create/port_test.go
    - internal/create/tag.go
    - internal/create/tag_test.go
    - internal/dockerops/distribution.go
    - internal/dockerops/distribution_test.go
  modified:
    - internal/registry/env.go
    - internal/registry/registry_test.go
    - internal/dockerops/dockerops.go

key-decisions:
  - "Error mapper extracted as pure mapDistributionError so both error classes (manifest unknown vs network) are unit-tested without a daemon"
  - "ResolveTag returns the bare version (no docker: prefix / -dind suffix); 02-02 reconstructs the pull ref docker:<tag>-dind (RESEARCH L268)"
  - "Distributor seam matches the raw *client.Client signature (plan-pinned); production 02-02 must route through the mapped dockerops wrapper/Host facade so chain-walk sees ErrTagNotFound"
  - "moby v0.5.1 API reality: DistributionInspect uses client.DistributionInspectOptions/Result, ServerVersion requires ServerVersionOptions{} and returns client.ServerVersionResult — plan's api/types signatures adapted"

patterns-established:
  - "Validation-before-mutation contract (D-31): internal/create package doc states every create input is validated before any state mutation"
  - "Bind-test port scan: tcp4 127.0.0.1 literal only, EADDRINUSE via errors.Is(syscall.EADDRINUSE), immediate close (D-20)"

requirements-completed: [LIFE-08, VER-01, SEC-02]

# Coverage metadata (#1602)
coverage:
  - id: D1
    description: "env.json schema gains Port (int) + Digest (string) additively (D-34); Phase 1 files without the fields still scan clean (A3)"
    requirement: SEC-02
    verification:
      - kind: unit
        ref: "internal/registry/registry_test.go#TestWriteEnvRoundtrip"
        status: pass
      - kind: unit
        ref: "internal/registry/registry_test.go#TestLegacyEnvJSONCompat"
        status: pass
    human_judgment: false
  - id: D2
    description: "ValidateName rejects every invalid class (charset, >63, dcontext- prefix, empty) with actionable per-class errors before any mutation (LIFE-08, D-31/D-32/D-33); 63-char boundary pinned"
    requirement: LIFE-08
    verification:
      - kind: unit
        ref: "internal/create/name_test.go#TestValidateNameValid"
        status: pass
      - kind: unit
        ref: "internal/create/name_test.go#TestValidateNameInvalid"
        status: pass
    human_judgment: false
  - id: D3
    description: "AllocatePort returns the first bindable loopback port scanning ascending from 2375, never below the floor, loopback-only (D-20/D-21, SEC-02)"
    verification:
      - kind: unit
        ref: "internal/create/port_test.go#TestAllocatePortAscending"
        status: pass
      - kind: unit
        ref: "internal/create/port_test.go#TestAllocatePortNeverBelow2375"
        status: pass
      - kind: unit
        ref: "internal/create/port_test.go#TestAllocatePortLoopback"
        status: pass
    human_judgment: false
  - id: D4
    description: "Version pairing: ResolveTag walks docker:X.Y.Z-dind -> X.Y -> X with manifest verification and index-digest capture; ErrTagNotFound continues the chain, other errors propagate; no implicit latest (VER-01, D-35, Pitfall 4)"
    requirement: VER-01
    verification:
      - kind: unit
        ref: "internal/create/tag_test.go#TestResolveTagFullVersion"
        status: pass
      - kind: unit
        ref: "internal/create/tag_test.go#TestResolveTagChainWalk"
        status: pass
      - kind: unit
        ref: "internal/create/tag_test.go#TestResolveTagNoneExists"
        status: pass
      - kind: unit
        ref: "internal/create/tag_test.go#TestResolveTagPropagatesNetworkError"
        status: pass
      - kind: unit
        ref: "internal/create/tag_test.go#TestResolveTagShortVersion"
        status: pass
      - kind: unit
        ref: "internal/dockerops/distribution_test.go#TestMapDistributionErrorManifestUnknown"
        status: pass
      - kind: unit
        ref: "internal/dockerops/distribution_test.go#TestMapDistributionErrorPropagates"
        status: pass
    human_judgment: false
  - id: D5
    description: "Host facade gains DistributionInspect + ServerVersion delegations; HostVersion reads the pinned client (SEC-03)"
    verification:
      - kind: other
        ref: "go build ./... (compile-time Distributor assertion: var _ Distributor = (*client.Client)(nil))"
        status: pass
    human_judgment: false
  - id: D6
    description: "Full module + e2e stay green after the additive schema change: Phase 1 list behavior and real env.json files unaffected (A3)"
    verification:
      - kind: e2e
        ref: "scripts/uat/run.sh (t-01..t-08 via make test-all)"
        status: pass
    human_judgment: false

# Metrics
duration: 5min
completed: 2026-08-13
status: complete
---

# Phase 2 Plan 1: Create Foundation — Schema, Validators, Version Pairing Summary

**env.json additive Port+Digest schema (D-34/A3), ValidateName (LIFE-08) + loopback AllocatePort (D-20), and manifest-verified dind tag-chain resolution with digest capture (VER-01/D-35) — all unit-proven with a mapper tested against both error classes**

## Performance

- **Duration:** 5 min
- **Started:** 2026-08-13T11:07:25Z
- **Completed:** 2026-08-13T11:12:18Z
- **Tasks:** 3 (1 tracer + 2 TDD)
- **Files modified:** 11 (8 created, 3 modified)

## Accomplishments

- **env.json schema extension (tracer slice, D-34):** `Env` gains `Port int` + `Digest string` (omitempty) with `EnvSchemaVersion` unchanged — additive A3, no migration. Roundtrip test preserves both fields; `TestLegacyEnvJSONCompat` proves Phase 1 files (six D-02 fields) still scan clean with zero values.
- **ValidateName (LIFE-08, D-31/D-32/D-33):** regex `^[a-z0-9._-]+$` + ≤63 chars + `dcontext-` prefix ban, each rejection class returning an actionable error naming the violated rule; table-driven tests pin the 63-char boundary and every error substring. Package doc establishes the validation-before-mutation contract.
- **AllocatePort (D-20/D-21):** ascending bind-test scan from 2375 on the `tcp4 127.0.0.1` literal (loopback-only, SEC-02), immediate close on success, `errors.Is(err, syscall.EADDRINUSE)` advances, other errors propagate, no `--port` flag anywhere. Tests: occupied-2375 skip, never-below-floor, loopback-only.
- **Version pairing (VER-01, D-35):** `HostVersion` reads the pinned client's `ServerVersion`; `ResolveTag` walks `docker:X.Y.Z-dind → X.Y → X` via `DistributionInspect` with index-digest capture, continuing on `ErrTagNotFound` and propagating everything else (Pitfall 4); whole-chain miss yields a clear chain-naming error with no implicit `latest` fallback. `dockerops.DistributionInspect` wrapper + `ErrTagNotFound` sentinel with the substring-only mapper extracted as a pure function and unit-tested with both error classes. Host facade gains both delegations.

## Task Commits

Each task was committed atomically:

1. **Task 1: env.json schema extension (tracer)** — `5aafc93` (feat)
2. **Task 2: ValidateName + AllocatePort (TDD)** — `8fc5040` (test, RED) → `e480fc9` (feat, GREEN)
3. **Task 3: Version pairing detection (TDD)** — `419d25b` (test, RED) → `fb04272` (feat, GREEN)

**Plan metadata:** pending (docs commit follows this SUMMARY)

## Files Created/Modified

- `internal/registry/env.go` (MOD) - Env gains Port/Digest fields (D-34), doc comment updated to D-02+D-34 field set
- `internal/registry/registry_test.go` (MOD) - roundtrip extended with port/digest; TestLegacyEnvJSONCompat (A3)
- `internal/create/name.go` - ValidateName: regex, ≤63, dcontext- prefix ban, per-class errors
- `internal/create/name_test.go` - table-driven valid/invalid with pinned substrings
- `internal/create/port.go` - AllocatePort: ascending 2375+ bind-test, loopback literal
- `internal/create/port_test.go` - ascending skip, floor, loopback assertions
- `internal/create/tag.go` - Distributor seam, HostVersion, ResolveTag chain walk + digest
- `internal/create/tag_test.go` - 5 chain/error tests + compile-time Distributor assertion
- `internal/dockerops/distribution.go` - ErrTagNotFound + DistributionInspect wrapper + mapDistributionError
- `internal/dockerops/distribution_test.go` - mapper tested with both error classes
- `internal/dockerops/dockerops.go` (MOD) - Host facade: DistributionInspect + ServerVersion delegations

## Decisions Made

- Error mapper extracted as pure `mapDistributionError` so Pitfall 4's both-error-class contract is unit-testable without a daemon (plan's fake-only tests bypassed the mapper).
- `ResolveTag` returns the bare version string (e.g. `29.7`); 02-02 reconstructs `docker:<tag>-dind` for the pull (RESEARCH L268: pull the RESOLVED tag).
- Distributor seam intentionally matches the raw `*client.Client` signature (plan-pinned, compile-time asserted). Production wiring note for 02-02: route through the mapped `dockerops.DistributionInspect`/Host facade so the chain walk sees `ErrTagNotFound`.
- moby v0.5.1 API reality adopted: `DistributionInspect(ctx, ref, client.DistributionInspectOptions)` → `client.DistributionInspectResult`; `ServerVersion(ctx, client.ServerVersionOptions{})` → `client.ServerVersionResult` (plan's `api/types` signatures did not match the pinned client).

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 - Blocking] moby v0.5.1 API signatures differ from plan**
- **Found during:** Task 3 (tag.go / distribution.go / facade)
- **Issue:** Plan specified `types.DistributionInspectOptions` + `registry.DistributionInspect` returns and `c.ServerVersion(ctx)` → `types/version.Version`. The pinned client v0.5.1 (source-verified in module cache) uses `client.DistributionInspectOptions` / `client.DistributionInspectResult` and `ServerVersion(ctx, client.ServerVersionOptions{})` → `client.ServerVersionResult` (Version field is string).
- **Fix:** Adopted actual signatures; `string(dist.Descriptor.Digest)` conversion (digest type is `digest.Digest`).
- **Files modified:** internal/create/tag.go, internal/dockerops/distribution.go, internal/dockerops/dockerops.go
- **Verification:** `go build ./...`, full suite green
- **Committed in:** fb04272 (Task 3 GREEN)

**2. [Rule 2 - Missing Critical] Mapper never unit-tested with both error classes**
- **Found during:** Task 3 (test design)
- **Issue:** Plan's fake-distributor tests bypass `dockerops.DistributionInspect`'s mapper — the exact Pitfall 4 logic (substring vs propagate) had zero coverage, violating must-have truth "unit-tested with both error classes".
- **Fix:** Extracted `mapDistributionError` as a pure function; added `internal/dockerops/distribution_test.go` (manifest-unknown → ErrTagNotFound; network error propagates unchanged; nil passthrough; sentinel message).
- **Files modified:** internal/dockerops/distribution.go, internal/dockerops/distribution_test.go
- **Verification:** dockerops suite green
- **Committed in:** 419d25b (RED) + fb04272 (GREEN)

**3. [Rule 1 - Bug] EADDRINUSE sentinel never matched real socket errors**
- **Found during:** Task 2 (GREEN verification)
- **Issue:** Initial port.go compared against a custom `errAddrInUse` sentinel via `errors.As` — real `net.OpError`/`syscall.Errno` chains would never match it, so an occupied port would abort the scan instead of advancing.
- **Fix:** `errors.Is(err, syscall.EADDRINUSE)` (documented Go idiom for wrapped socket errnos).
- **Files modified:** internal/create/port.go
- **Verification:** TestAllocatePortAscending (occupied 2375 skipped) passes
- **Committed in:** e480fc9 (Task 2 GREEN)

**4. [Rule 1 - Bug] Test constant name63 miscounted (73 chars, not 63)**
- **Found during:** Task 2 (GREEN verification)
- **Issue:** Hand-written literal was 73 chars → boundary test failed against the correct 63-char validator.
- **Fix:** `var name63 = strings.Repeat("a", 63)` — length self-evident from the expression.
- **Files modified:** internal/create/name_test.go
- **Verification:** TestValidateNameValid passes
- **Committed in:** e480fc9

**5. [Rule 1 - Bug] Plan's test list contradicts its own validator spec for a regex-valid name**
- **Found during:** Task 2 (test authoring)
- **Issue:** Plan listed `-leading-ok-but-trailing-checked-by-docker` (42 chars, all in `[a-z0-9._-]`, no `dcontext-` prefix) as an INVALID case, but the locked spec (D-32/D-33, must-have truth 1) defines only three rejection classes — none matches this name. Keeping it invalid would reject a spec-legal name.
- **Fix:** Moved it to the valid table (`-leading-hyphen-ok` variant) as a prefix-rule boundary case.
- **Files modified:** internal/create/name_test.go
- **Verification:** TestValidateNameValid passes
- **Committed in:** 8fc5040 (RED)

**6. [Rule 1 - Bug] TestResolveTagNoneExists asserted error must NOT contain "latest"**
- **Found during:** Task 3 (GREEN verification)
- **Issue:** The plan's own pinned error message is `— no implicit latest fallback`, which contains "latest"; the test's substring ban contradicted the plan's required message and failed.
- **Fix:** Asserted the meaningful property instead: error non-nil, returned tag/digest both empty (no fallback resolution), and the error names every tried candidate.
- **Files modified:** internal/create/tag_test.go
- **Verification:** TestResolveTagNoneExists passes
- **Committed in:** fb04272 (with GREEN; RED gate preserved — test commit 419d25b precedes feat)

**7. [Rule 3 - Blocking] ErrTagNotFound referenced unqualified in package create**
- **Found during:** Task 3 (GREEN verification, go vet)
- **Issue:** tag_test.go (package create) used bare `ErrTagNotFound` — the sentinel lives in `internal/dockerops`.
- **Fix:** Qualified as `dockerops.ErrTagNotFound` (import added).
- **Files modified:** internal/create/tag_test.go
- **Verification:** vet + suite green
- **Committed in:** fb04272

---

**Total deviations:** 7 auto-fixed (1 missing critical, 2 blocking, 4 bugs)
**Impact on plan:** All fixes were correctness/API-reality adaptations — no scope creep, no new dependencies. The two TDD plans kept their RED→GREEN commit gates intact.

## TDD Gate Compliance

| Plan task | RED commit | GREEN commit | REFACTOR | Status |
|-----------|-----------|--------------|----------|--------|
| Task 2 (ValidateName/AllocatePort) | `8fc5040` test(02-01) | `e480fc9` feat(02-01) | skipped (no cleanup needed — minimal impl, tests green) | Pass |
| Task 3 (Version pairing) | `419d25b` test(02-01) | `fb04272` feat(02-01) | skipped (minimal impl; test adjustments folded into GREEN, gate order preserved) | Pass |

## Issues Encountered

- None blocking. The two RED-phase build failures (undefined symbols) were the intended TDD red state. The v0.5.1 API differences were resolved by source-reading the pinned module cache (documented above as deviation 1).

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

- Ready for **02-02 (create orchestration)**: all four contract primitives are landed and unit-proven; 02-02 wires them into the write-ahead pipeline using the Host facade (DistributionInspect/ServerVersion now delegated).
- Wiring note for 02-02: pass the *mapped* DistributionInspect (Host facade or dockerops wrapper) as the `Distributor` seam — the raw client returns un-mapped "manifest unknown" text which ResolveTag would treat as a registry failure (Pitfall 4).
- Pre-existing, out-of-scope: `internal/list/golden_test.go` is gofmt-unformatted (deferred to `.planning/phases/02-create-version-pairing/deferred-items.md`).

---
*Phase: 02-create-version-pairing*
*Completed: 2026-08-13*

## Self-Check: PASSED

All 12 key files verified on disk; all 6 commits (2 TDD RED, 2 TDD GREEN, 1 tracer feat, 1 docs) verified in git log; `make test-all` (unit + e2e t-01..t-08 + vet) passed end-to-end after the schema change.
