---
phase: 04-export-import-locking
plan: 02
subsystem: archive
tags: [go, pax, zstd, xattr, acl, docker-helper, security]
requires:
  - phase: 04-export-import-locking
    provides: sorted nonblocking per-environment locks and approved zstd dependency provenance
provides:
  - streaming PAX/zstd archive pack, inspect, and root-bounded extract engine
  - deterministic Linux xattr/ACL preservation and checked target-filesystem space policy
  - concrete Docker helper pack/extract transport with framed stream demultiplexing and cleanup
  - restricted --archive-helper private entrypoint
affects: [04-03 validated import, 04-04 automated UAT]
actuals:
  tokens: 35000
  tasks: 2
  commits: 7
tech-stack:
  added: [github.com/klauspost/compress v1.19.2]
  patterns: [streaming archive/tar PAX over zstd, no-follow Linux xattr syscalls, immutable helper spool descriptor, observed-ID cleanup]
key-files:
  created:
    - internal/archive/archive.go
    - internal/archive/pax_linux.go
    - internal/archive/archive_test.go
    - internal/dockerops/archive_helper.go
    - internal/dockerops/archive_helper_test.go
  modified:
    - go.mod
    - go.sum
    - internal/dockerops/dockerops.go
    - cmd/dcontext/main.go
key-decisions:
  - "Use a complete inspect pass before extraction and a seekable/spooled second pass; never buffer full environments in memory."
  - "Preserve every no-follow xattr returned by Linux, including raw POSIX ACL xattrs, and reject textual ACL records explicitly."
  - "Route helper stdout archive bytes through stdcopy separately from bounded stderr diagnostics, and remove the observed container ID on every path."
patterns-established:
  - "Pack revalidates source directory identity and env.json immediately before first output and after traversal."
  - "Metadata restore order is ownership, lexical xattrs/ACLs, mode, timestamps; directories finalize after children."
requirements-completed: [LIFE-06, LIFE-07, SEC-04]
coverage:
  - id: ARCHIVE-PACK
    description: "Streaming PAX/zstd pack emits one validated named root and complete environment content."
    requirement: LIFE-06
    verification:
      - kind: unit
        ref: "internal/archive/archive_test.go#TestRoundTripPreservesEnvironmentContentAndMetadata; go test ./internal/archive -count=1"
        status: pass
    human_judgment: false
  - id: ARCHIVE-INSPECT
    description: "Inspection consumes complete compressed streams and validates schema, identity, paths, links, types, and archive identity."
    requirement: SEC-04
    verification:
      - kind: unit
        ref: "internal/archive/archive_test.go#TestInspectRejectsUnsafeAndMalformedArchives; go test ./internal/archive -count=1"
        status: pass
    human_judgment: false
  - id: ARCHIVE-EXTRACT
    description: "Extraction performs validation and target-filesystem space checks before root-bounded staged mutation."
    requirement: LIFE-07
    verification:
      - kind: unit
        ref: "internal/archive/archive_test.go#TestRoundTripPreservesEnvironmentContentAndMetadata; go test ./internal/archive -count=1"
        status: pass
    human_judgment: false
  - id: METADATA-POLICY
    description: "Linux xattrs and ACL records use deterministic PAX encoding/restoration and textual ACL input fails clearly."
    requirement: SEC-04
    verification:
      - kind: unit
        ref: "internal/archive/archive_test.go#TestMetadataUnsupportedErrorsAreStable; TestRoundTripPreservesEnvironmentContentAndMetadata"
        status: pass
    human_judgment: false
  - id: SPACE-CHECKER
    description: "Checked payload/PAX/xattr/ACL/metadata arithmetic and deterministic low-space errors are injectable."
    requirement: SEC-04
    verification:
      - kind: unit
        ref: "internal/archive/archive_test.go#TestSpaceCheckerUsesCheckedArithmeticAndTargetFilesystem"
        status: pass
    human_judgment: false
  - id: HELPER-PACK
    description: "Helper pack API binds source and static executable read-only and passes expected identity."
    requirement: LIFE-06
    verification:
      - kind: unit
        ref: "internal/dockerops/archive_helper_test.go#TestHelperContainerConfigUsesReadOnlyScopedBinds"
        status: pass
    human_judgment: false
  - id: HELPER-EXTRACT
    description: "Helper extract API binds opened spool read-only, stage read-write, and executable read-only."
    requirement: LIFE-07
    verification:
      - kind: unit
        ref: "internal/dockerops/archive_helper_test.go#TestExtractEnvironmentUsesOpenedSpoolDescriptor"
        status: pass
    human_judgment: false
  - id: HELPER-PROTOCOL
    description: "Docker multiplexed stdout/stderr are separated and terminal success, wait, attach, and diagnostic failures are enforced."
    requirement: SEC-04
    verification:
      - kind: unit
        ref: "internal/dockerops/archive_helper_test.go#TestHelperDemuxesArchiveAndDiagnosticsAndCleansObservedID; TestHelperErrorsStillRemoveObservedID"
        status: pass
    human_judgment: false
  - id: HELPER-CLEANUP
    description: "Observed helper container IDs are removed after success and injected helper failures."
    requirement: SEC-04
    verification:
      - kind: unit
        ref: "internal/dockerops/archive_helper_test.go#TestHelperErrorsStillRemoveObservedID"
        status: pass
    human_judgment: false
  - id: PRIVATE-ENTRYPOINT
    description: "Binary dispatches restricted pack/extract helper operations with stdout reserved for archive bytes and stderr markers."
    requirement: SEC-04
    verification:
      - kind: unit
        ref: "go test ./cmd/dcontext ./internal/dockerops -count=1; go vet ./..."
        status: pass
    human_judgment: false
duration: 0 min
completed: 2026-08-14
status: complete
---

# Phase 4 Plan 2: Streaming Archive and Root Helper Summary

**Pure-Go PAX/zstd streaming now preserves Linux metadata, validates hostile archives before staging, and exposes cleaned Docker helper transport with separated archive/diagnostic channels.**

## Performance

- **Duration:** execution session; exact start timestamp was not persisted.
- **Completed:** 2026-08-14
- **Tasks:** 2 of 2
- **Files modified:** 9 planned production/module/test files.

## Accomplishments

- Added `github.com/klauspost/compress` v1.19.2 and implemented streamed PAX tar packing over zstd, complete inspection, source identity checks, hostile path/link/type rejection, and staged extraction.
- Added Linux no-follow xattr enumeration and raw ACL handling, deterministic metadata ordering, stable unsupported-metadata errors, checked space arithmetic, and statfs target checks.
- Added concrete helper APIs, exact read-only binds, immutable spool descriptor transport, Docker stdcopy demultiplexing, bounded diagnostics, terminal protocol validation, and observed-ID cleanup.

## Task Commits

1. **Task 1: Trace streaming archive fidelity and safety round trip** - `7938953` test, `f8eb1d3` feat, `6615460` fix
2. **Task 2: Implement root-helper pack/extract transport and restricted entrypoint** - `224168f` feat, `bd0255c` fix, `3c0dfa2` fix

## Files Created/Modified

- `internal/archive/archive.go` - streaming archive contracts, inspection, extraction, identity, policy, and space checks.
- `internal/archive/pax_linux.go` - no-follow xattr/ACL read and restore.
- `internal/archive/archive_test.go` - round-trip, hostile-input, metadata, space, and source-race coverage.
- `internal/dockerops/archive_helper.go` - pack/extract helper APIs, bind policy, stdcopy protocol, cleanup.
- `internal/dockerops/archive_helper_test.go` - bind, demux, protocol, spool, and cleanup coverage.
- `internal/dockerops/dockerops.go` - injectable narrow helper API seam.
- `cmd/dcontext/main.go` - private helper dispatch and marker protocol.
- `go.mod`, `go.sum` - approved zstd dependency and direct x/sys import.

## Decisions Made

- Kept archive handling pure Go and streaming; no shell tar/zstd and no archive-sized memory buffers.
- Treated required metadata failures as fatal rather than silently degrading fidelity.
- Used an opened `/proc/<pid>/fd/<n>` spool bind for helper extraction to prevent mutable pathname replacement.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 - Blocking] Resolved archive-package dependency cycle**
- **Found during:** Task 2 helper integration.
- **Issue:** Importing the existing `create` package from `internal/archive` created a cycle through Docker operations.
- **Fix:** Reused the locked name policy locally inside archive validation instead of introducing a dependency back to command/lifecycle packages.
- **Files modified:** `internal/archive/archive.go`.
- **Verification:** full `go test ./... -count=1` and `go vet ./...` passed.
- **Committed in:** `f8eb1d3`.

**2. [Rule 1 - Bug] Corrected complete decoder consumption, PAX accounting, and root directory metadata restoration**
- **Found during:** Task 1 verification.
- **Issue:** Initial implementation undercounted PAX length framing, did not explicitly drain zstd tails, and attempted root metadata on `<stage>/<root>` instead of `<stage>`.
- **Fix:** Corrected accounting, drained decoder tails, hashed raw stream bytes, and finalized the root stage metadata at its actual path.
- **Files modified:** `internal/archive/archive.go`.
- **Verification:** targeted archive tests, full tests, and vet passed.
- **Committed in:** `6615460`.

**3. [Rule 2 - Missing Critical] Added xattr round-trip assertion and extraction tail drain**
- **Found during:** metadata policy verification.
- **Issue:** Required xattr fidelity and trailing zstd decoder errors lacked direct regression coverage.
- **Fix:** Added Linux user-xattr round-trip test and explicit extraction decoder drain.
- **Files modified:** `internal/archive/archive.go`, `internal/archive/archive_test.go`.
- **Verification:** archive targeted tests, full tests, and vet passed.
- **Committed in:** `3c0dfa2`.

**Total deviations:** 3 auto-fixed. **Impact:** Necessary correctness/security fixes; no Plan 04-03 work started.

## Issues Encountered

- Initial `go get` changed direct/indirect module classification during `go mod tidy`; resulting module graph is clean and tests pass.
- Local non-root tests cannot exercise protected `trusted.*`, `security.*`, or POSIX ACL namespaces; code rejects and reports syscall failures rather than dropping records. User xattr round-trip is automated.

Additional correction commit `adfa6e6` validates raw ACL PAX records before mutation, targets statfs at the eventual stage filesystem, and fixes stage-parent creation semantics.

## Known Stubs

None in files created or modified by this plan.

## User Setup Required

None.

## Next Phase Readiness

- Plan 04-03 can consume `archive.Inspect`, `archive.Extract`, `SourceIdentity`, and helper APIs for validated import orchestration.
- Export command/lifecycle orchestration and atomic import replacement remain intentionally unimplemented for Plans 04-03/04-04.

## Self-Check: PASSED

- Created files exist: `internal/archive/archive.go`, `internal/archive/pax_linux.go`, `internal/archive/archive_test.go`, `internal/dockerops/archive_helper.go`, `internal/dockerops/archive_helper_test.go`.
- Task commits exist: `7938953`, `f8eb1d3`, `224168f`, `bd0255c`, `6615460`, `3c0dfa2`, `adfa6e6`.
- `go test ./internal/archive -count=1` passed.
- `go test ./internal/dockerops ./internal/archive ./cmd/dcontext -run 'Test.*Archive|Test.*Helper|Test.*Protocol' -count=1` passed.
- `go test ./... -count=1` passed.
- `go vet ./...` passed.

---
*Phase: 04-export-import-locking*
*Plan: 02*
*Status: complete*
