---
phase: 04-export-import-locking
verified: 2026-08-14T09:26:16Z
status: passed
score: 12/12 must-haves verified
behavior_unverified: 0
re_verification:
  previous_status: gaps_found
  previous_score: 10/12
  gaps_closed:
    - "Golden export/import t-22 uses semantic mount comparison and owned EXIT cleanup, with repeated isolated proof."
    - "Strict t-01..t-26 gate records exactly one pass per scenario and leaves host/WORK clean after fresh make test-all."
  gaps_remaining: []
  regressions: []
---

# Phase 4: Export, Import & Locking Verification Report

**Phase Goal:** L'utente esporta/importa ambienti come singolo file tar.zstd consistente e sicuro (dind fermo, xattr/ACL preservate, anti tar-slip); comandi concorrenti non corrompono lo stato (flock globale + per-ambiente).
**Verified:** 2026-08-14T09:26:16Z
**Status:** passed
**Re-verification:** Yes — after gap-closure plan 04-07

## Goal Achievement

### Observable Truths

| # | Truth | Status | Evidence |
|---|---|---|---|
| 1 | Export emits one UTC-named tar.zst while stopped, streams content, and commits through temp/fsync/rename. | ✓ VERIFIED | `internal/lifecycle/export.go:43-103` validates state before temp creation and performs sync/close/rename/parent sync; `internal/archive/archive.go:136-268` streams PAX tar over zstd. Final `make test-all` passed t-22 and t-24. |
| 2 | Normal and force import perform staged replacement/recreation with rollback rather than in-place overlay. | ✓ VERIFIED | `internal/lifecycle/import.go:278-338,341-525` stages beside target, journals force replacement, and rolls back owned resources. Go lifecycle tests and fresh full-gate t-22/t-25 passed. |
| 3 | Archive safety validates complete zstd/tar input, root identity, paths, links, types, metadata, and space before mutation; metadata policy preserves PAX xattrs/raw ACLs or fails clearly. | ✓ VERIFIED | `internal/archive/archive.go:324-486,589-765` fully consumes and validates streams, paths, links, types, identity, and space; `internal/archive/pax_linux.go:13-112` enumerates/restores required xattrs and ACLs. Archive tests, t-23, and final suite passed. |
| 4 | All mutators use guard-first global/per-environment locking; same-name contention is nonblocking with exact busy error; list remains lock-free. | ✓ VERIFIED | `internal/registry/lock.go:23-105` implements global reservation, sorted per-name `TryLock`, immediate global release, and reverse unlock; command adapter is used by mutators while list is lock-free. Lock tests, t-12, t-26, and final suite passed. |
| 5 | Golden create/export/destroy/import preserves environment/image identity and filesystem metadata/content. | ✓ VERIFIED | t-22 passed in three isolated runs and final `make test-all`, covering exact image/privileged/network fields, semantic mount pairs, image digest, bytes, modes, timestamps, ownership, xattr, ACL, hardlink, symlink, archive root, and zstd integrity. |
| 6 | Export guard, schema/name/identity validation, stopped/non-current preconditions, and immediate source revalidation happen before output or mutation. | ✓ VERIFIED | `internal/lifecycle/export.go:21-66,108-127` and `cmd/dcontext/export.go:16-41` establish guard/validation/lock ordering; export lifecycle tests and t-24 passed. |
| 7 | Import is regular-file-only and remains bound to immutable spool bytes across validation and lock boundaries. | ✓ VERIFIED | `internal/lifecycle/import.go:40-125,258-275` enforces regular seekable input, spools bytes, hashes identity, and re-inspects the descriptor; helper extraction consumes the spool. Source replacement lifecycle test and t-23 passed. |
| 8 | Normal import rejects collisions before staging and performs image tag/digest/availability preflight before resource mutation, removing only newly owned resources on rollback. | ✓ VERIFIED | `internal/lifecycle/import.go:181-230,278-338,528-585` enforces collision and image preflight ordering with ownership-aware rollback. Named normal-import/image tests and t-22/t-23 passed. |
| 9 | Force import switches away from current target before teardown and restores prior filesystem, container, context, image ownership, and current context on failure. | ✓ VERIFIED | `internal/lifecycle/import.go:353-468` journals current context and old resources, switches before removal, and restores on failure. t-25 keeps exact image/privileged/network checks (`:59-61`, `:100-102`) and compares mount destination/source pairs through `t25_mount_comparator.py`; comparator tests, prior t-25 evidence, and fresh full-gate t-25 passed. |
| 10 | Root helper transport separates archive bytes from diagnostics, uses scoped binds, validates protocol, and cleans observed helper IDs on every path. | ✓ VERIFIED | `internal/dockerops/archive_helper.go:47-225` implements scoped read-only binds, `stdcopy` demux, terminal protocol checks, and observed-ID cleanup. Helper unit tests and final t-22 passed. |
| 11 | Lock setup is absent-root safe, never creates environments as a side effect, and port reservations prevent concurrent create collisions. | ✓ VERIFIED | `internal/registry/lock.go:108-190` creates only state/lock/port parents; lock tests and t-26 cover absent-root behavior. t-12 passed in final suite. |
| 12 | Required automated gate certifies exactly one pass for every t-01..t-26 and leaves Docker/default context, containers, contexts, temp paths, and WORK clean. | ✓ VERIFIED | Final `make test-all` exited 0: t-01..t-26 all passed, host-clean passed, strict-status passed, Go tests/vet/build passed. `RESULTS.json` has 27 records: one unit-suite plus exactly one pass for each required ID; independent validation passed. Final Docker and `/tmp/dctx-uat.*` inspection found no suite resources. |

**Score:** 12/12 truths verified (0 present, behavior-unverified)

## Required Artifacts

| Artifact | Expected | Status | Details |
|---|---|---|---|
| `internal/archive/archive.go` | Streaming PAX/zstd pack, inspect, extract, safety and space policy | ✓ VERIFIED | Substantive 862-line implementation; used by lifecycle/helper; archive tests pass. |
| `internal/archive/pax_linux.go` | No-follow xattr and raw ACL handling | ✓ VERIFIED | Substantive Linux implementation; called by pack/extract; metadata tests pass. |
| `internal/lifecycle/export.go` | Guarded durable export | ✓ VERIFIED | Wired by `cmd/dcontext/export.go`; focused tests and t-22/t-24 pass. |
| `internal/lifecycle/import.go` | Immutable import, preflight, normal/force rollback | ✓ VERIFIED | Substantive 615-line implementation; wired by `cmd/dcontext/import.go`; lifecycle tests and t-25 pass. |
| `internal/registry/lock.go` | Global reservation and sorted nonblocking locks | ✓ VERIFIED | Wired through `cmd/dcontext/mutation_lock.go` by all mutators; lock tests pass. |
| `internal/dockerops/archive_helper.go` | Scoped helper pack/extract, demux, protocol and cleanup | ✓ VERIFIED | Wired through pinned `Host` and private helper dispatch; helper tests pass. |
| `scripts/uat/t25_mount_comparator.py` | Order-insensitive destination/source comparator | ✓ VERIFIED | `canonical_mounts` parses, rejects malformed/duplicate records, and sorts pairs. |
| `scripts/uat/test_t25_mount_comparator.py` | Reordered and changed-input comparator coverage | ✓ VERIFIED | 3 unittest cases; direct run passed. |
| `scripts/uat/lib.sh` | Exact owned-fixture registration and EXIT cleanup | ✓ VERIFIED | `register_owned_fixture`, `unregister_owned_fixture`, and `cleanup_owned_fixture`; cleanup probe passed. |
| `scripts/uat/t-25-import-force-rollback.sh` | Semantic rollback/security assertions and owned fixture registration | ✓ VERIFIED | Uses comparator while retaining image, privilege, network, state, context, and residue assertions; 3/3 isolated runs passed. |
| `scripts/uat/t-22-export-import-roundtrip.sh` | Semantic round-trip mount/security assertions and owned fixture registration | ✓ VERIFIED | Uses comparator for only mount pair ordering while retaining exact image, privilege, network, digest, metadata, content, identity, and residue assertions; 3/3 fresh isolated runs passed. |
| `scripts/uat/test-t22-owned-fixture-cleanup.sh` | Forced-failure cleanup/status/unrelated-resource proof | ✓ VERIFIED | Child status exactly 1; owned resources removed; unrelated resources survive until parent teardown. |
| `scripts/uat/run.sh` and `scripts/uat/results/RESULTS.json` | Strict exact-pass matrix and host-clean gate | ✓ VERIFIED | Runner unchanged; final results validate as one pass for every t-01..t-26. |
| `.planning/phases/04-export-import-locking/04-UAT.md` | Automated UAT evidence with human judgment false | ✓ VERIFIED | Fresh gap-closure record covers comparator, t-22 cleanup, repeated t-22, exact matrix, quality, host-clean, and WORK-clean evidence. |

## Key Link Verification

| From | To | Via | Status | Details |
|---|---|---|---|---|
| `t-25-import-force-rollback.sh` | `t25_mount_comparator.py` | Parse/sort destination/source pairs before rollback comparison | ✓ WIRED | `:103-105` invokes comparator; exact security/config assertions remain separate at `:59-61,100-102`. |
| `lib.sh` | default Docker host and `root_clean` | EXIT cleanup removes registered exact names/root paths before generic WORK cleanup | ✓ WIRED | `cleanup_owned_fixture:152-180`; marker order is tested by cleanup probe. |
| cleanup probe | `lib.sh` | Child registers owned fixture, fails deliberately, parent checks ownership scope/status | ✓ WIRED | `test-t22-owned-fixture-cleanup.sh`; direct probe passed. |
| `run.sh` | `RESULTS.json` | Explicit required-ID matrix and `validate_results` | ✓ WIRED | `run.sh:16-43,82-129,191`; final strict validation passed. |
| `RESULTS.json` | `04-UAT.md` | Final pass matrix is represented in UAT evidence | ✓ WIRED | Fresh 27 records, t-01..t-26 exactly once, all pass; UAT records matching pass evidence. |
| mutating Cobra commands | `registry.AcquireMutationLocks` | Shared adapter after guard/path derivation | ✓ WIRED | `cmd/dcontext/mutation_lock.go`; all mutator commands use adapter, list does not. |
| `cmd/dcontext/import.go` | `internal/lifecycle/import.go` | Spool → lock → source identity check → pinned host → Import | ✓ WIRED | `import.go:20-60`; descriptor remains lifecycle source. |

## Data-Flow Trace (Level 4)

| Artifact | Data Variable | Source | Produces Real Data | Status |
|---|---|---|---|---|
| `archive.Pack` | Archive bytes | Live environment tree, `env.json`, Linux xattrs/ACLs | Yes | ✓ FLOWING |
| `archive.Inspect` / `Extract` | Root identity, metadata, entries | Complete zstd/tar stream from file/spool | Yes | ✓ FLOWING |
| `lifecycle.Export` | State/current context/source identity | Registry state, pinned Docker inspection, context store, live filesystem identity | Yes | ✓ FLOWING |
| `lifecycle.Import` | Image/resources/context/state | Immutable spool, pinned Docker APIs, context operations, registry writes | Yes | ✓ FLOWING |
| Mutation locks | Contention state | Kernel flock files under `~/.dcontext/.lock` and `~/.dcontext/locks` | Yes | ✓ FLOWING |
| t-25 comparator | Mount configuration | Docker inspect source/destination records | Yes | ✓ FLOWING |
| UAT result gate | Scenario and cleanup status | Executed scripts plus Docker/default-context inspection | Yes | ✓ FLOWING |

## Behavioral Spot-Checks

| Behavior | Command | Result | Status |
|---|---|---|---|
| Comparator reordered/changed-input behavior | `python3 scripts/uat/test_t25_mount_comparator.py` | 3 tests passed | ✓ PASS |
| Owned t-22 cleanup preserves failure status and scope | `bash scripts/uat/test-t22-owned-fixture-cleanup.sh` | Child status 1 preserved; owned removed; unrelated survived; probe passed | ✓ PASS |
| Repeated t-22 round-trip stability | `for run in 1 2 3; do bash scripts/uat/t-22-export-import-roundtrip.sh; done` | 3/3 passed | ✓ PASS |
| Strict status regression | `bash scripts/uat/run-strict-regression.sh` | PASS | ✓ PASS |
| Go tests | `go test ./... -count=1` | All packages passed | ✓ PASS |
| Go vet | `go vet ./...` | Exit 0 | ✓ PASS |
| Go build | `go build ./...` | Exit 0 | ✓ PASS |
| Full phase gate | `make test-all` | Exit 0; unit, t-01..t-26, host-clean, strict-status, vet passed | ✓ PASS |
| Persisted exact matrix | `bash scripts/uat/run.sh --validate-results scripts/uat/results/RESULTS.json` | Exactly one pass for each t-01..t-26 | ✓ PASS |
| Runner preservation | `git diff --exit-code -- scripts/uat/run.sh` | No diff | ✓ PASS |
| Final host residue | Docker default-context and `/tmp/dctx-uat.*` inspection | No dcontext containers, contexts, or temporary UAT paths | ✓ PASS |

## Probe Execution

| Probe | Command | Result | Status |
|---|---|---|---|
| Comparator | `python3 scripts/uat/test_t25_mount_comparator.py` | 3 tests passed | PASS |
| Owned t-22 fixture cleanup | `bash scripts/uat/test-t22-owned-fixture-cleanup.sh` | PASS | PASS |
| Repeated t-22 | `bash scripts/uat/t-22-export-import-roundtrip.sh` ×3 | 3/3 PASS | PASS |
| Strict regression | `bash scripts/uat/run-strict-regression.sh` | PASS | PASS |
| Full runner | `make test-all` → `bash scripts/uat/run.sh` | t-01..t-26 pass; host-clean pass | PASS |
| Persisted result validator | `bash scripts/uat/run.sh --validate-results scripts/uat/results/RESULTS.json` | Exact matrix pass | PASS |

## Requirements Coverage

| Requirement | Source Plan | Description | Status | Evidence |
|---|---|---|---|---|
| LIFE-06 | 04-02, 04-03, 04-04, 04-05, 04-07 | Stopped Go-streamed tar.zstd export with contract naming | ✓ SATISFIED | Export implementation/tests, t-22/t-24, fresh repeated t-22, final full gate. |
| LIFE-07 | 04-02, 04-03, 04-04, 04-05, 04-07 | Collision refusal, staged restore, force rollback | ✓ SATISFIED | Lifecycle rollback tests, semantic t-22/t-25 assertions, cleanup probe, repeated t-22, final full gate. |
| SEC-04 | 04-02, 04-03, 04-04, 04-05, 04-07 | Anti-tar-slip, archive verification, atomic safe operations | ✓ SATISFIED | Archive tests, t-23, semantic t-22/t-25 source/destination/security assertions, cleanup probe, final full gate. |
| STATE-02 | 04-01, 04-03, 04-04, 04-05 | Global/per-environment flock concurrency protection | ✓ SATISFIED | Lock tests, t-12/t-26, strict runner and final full gate. |

No orphaned Phase 4 requirements found.

## Anti-Patterns Found

| File | Line | Pattern | Severity | Impact |
|---|---:|---|---|---|
| — | — | No unreferenced `TBD`, `FIXME`, or `XXX`; no production shell tar/zstd, `EncodeAll`, archive-sized buffering, static return, or orphaned gap-closure artifact found. | — | None. |

## Human Verification Required

None. All Phase 4 deliverables are covered by automated unit, integration, or UAT evidence with `human_judgment: false`.

## Gaps Summary

INT-03, LIFE-06, LIFE-07, and SEC-04 gap closure is fresh and complete. t-22 now canonicalizes only unordered mount-pair ordering while retaining exact image, privileged, network-mode, digest, metadata, rollback-state, context, source, and destination checks. Owned EXIT cleanup captures and returns original failure status, removes only registered exact resources in tested order, and preserves unrelated dcontext resources. The strict runner remains unchanged and still rejects pre-existing/leaked resources. Fresh repeated t-22 runs, exact persisted t-01..t-26 matrix, Go tests/vet/build, `make test-all`, host-clean, and WORK-clean checks all pass.

---

_Verified: 2026-08-14T09:26:16Z_
_Verifier: Claude (gsd-verifier)_
