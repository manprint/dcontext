---
phase: 04-export-import-locking
plan: 04
refreshed_by: 04-06
status: passed
verified: 2026-08-14T09:30:00Z
human_judgment: false
coverage:
  - id: UAT-T22
    description: "Golden export/import round trip preserves archive identity, image digest, root-owned bytes, xattrs, ACLs, modes, timestamps, links, and WORK-only archive output."
    verification:
      - kind: e2e
        ref: "scripts/uat/t-22-export-import-roundtrip.sh"
        status: pass
    human_judgment: false
  - id: UAT-T23
    description: "Hostile, corrupt, schema/name-invalid, and unsafe-link archives fail before environment, Docker, context, or registry mutation."
    verification:
      - kind: e2e
        ref: "scripts/uat/t-23-archive-validation-no-mutation.sh"
        status: pass
    human_judgment: false
  - id: UAT-T24
    description: "Export guard, schema/name, running/current-context, no-output, and valid stopped/non-current preconditions pass."
    verification:
      - kind: e2e
        ref: "scripts/uat/t-24-export-preconditions.sh"
        status: pass
    human_judgment: false
  - id: UAT-T25
    description: "Force import rollback compares mount source/destination pairs semantically, retains exact security assertions, restores state, and cleans owned fixtures on assertion failure."
    verification:
      - kind: unit
        ref: "scripts/uat/test_t25_mount_comparator.py"
        status: pass
      - kind: e2e
        ref: "scripts/uat/t-25-import-force-rollback.sh (3 isolated runs)"
        status: pass
    human_judgment: false
  - id: UAT-CLEANUP
    description: "Forced assertion failure preserves status 1, removes only registered container/context/root data, preserves unrelated dcontext resources until parent teardown, and records ordered cleanup."
    verification:
      - kind: integration
        ref: "scripts/uat/test-owned-fixture-cleanup.sh"
        status: pass
      - kind: other
        ref: "scripts/uat/lib.sh#cleanup_owned_fixture"
        status: pass
    human_judgment: false
  - id: UAT-T26
    description: "Absent-root setup and real cross-process per-environment flock contention prove global reservation availability, fail-fast busy errors, and mutation-free mutators."
    verification:
      - kind: e2e
        ref: "scripts/uat/t-26-lock-busy.sh"
        status: pass
    human_judgment: false
  - id: UAT-T12-INT02
    description: "Independent concurrent creates acquire shared global reservation, retain distinct per-environment locks, reserve distinct ports, reach TLS-ready running state, and preserve exact busy semantics for same-name contention."
    verification:
      - kind: integration
        ref: "internal/registry/lock_test.go#TestCreateMutationLocksIndependentNames; TestReservePortAcrossProcesses"
        status: pass
      - kind: unit
        ref: "cmd/dcontext/mutation_lock_test.go#TestCreateMutationAdapterIndependentNamesAndBusyText"
        status: pass
      - kind: e2e
        ref: "scripts/uat/t-12-create-concurrent.sh; scripts/uat/test-t12-repeated.sh (3 rounds)"
        status: pass
    human_judgment: false
  - id: UAT-STRICT
    description: "Strict runner rejects skipped, missing, duplicate, and failed required statuses."
    verification:
      - kind: integration
        ref: "scripts/uat/run-strict-regression.sh"
        status: pass
    human_judgment: false
  - id: UAT-GATE
    description: "Final RESULTS.json contains exactly one pass record for every required t-01 through t-26 scenario."
    verification:
      - kind: e2e
        ref: "scripts/uat/run.sh --validate-results scripts/uat/results/RESULTS.json"
        status: pass
    human_judgment: false
  - id: UAT-WORK-CLEAN
    description: "Scenario WORK paths and archive/stage/backup/spool/helper residue are absent after the final full run."
    verification:
      - kind: e2e
        ref: "scripts/uat/lib.sh#assert_no_work_residue; scripts/uat/run.sh#postclean"
        status: pass
    human_judgment: false
  - id: UAT-HOST-CLEAN
    description: "Docker default context has no dcontext containers or contexts and no /tmp/dctx-uat.* residue after the final full suite."
    verification:
      - kind: e2e
        ref: "scripts/uat/run.sh#postclean; docker --context default inspection"
        status: pass
    human_judgment: false
  - id: QUALITY
    description: "Full Go tests, vet, build, strict regression, and make test-all pass."
    verification:
      - kind: other
        ref: "make test-all"
        status: pass
    human_judgment: false
---

# Phase 4 UAT: Export, Import & Locking

**Fresh automated evidence adds deterministic independent-create locking and three-round t-12 proof to existing semantic t-25 rollback, ownership-scoped cleanup, exact t-01..t-26 accounting, and clean host/WORK evidence.**

## Environment

- Host Docker daemon: `29.7.2`
- Host context used for assertions: `default`
- Fixture isolation: per-scenario `WORK` with isolated `HOME`, `DOCKER_CONFIG`, and `TMPDIR`
- Human judgment: `false` for every coverage entry

## Gap-Closure Evidence

| Gap | Automated evidence | Result |
|---|---|---|
| G-04-01 | `python3 scripts/uat/test_t25_mount_comparator.py` | PASS; reordered equivalent pairs compare equal; changed source/destination, missing, extra, duplicate, and malformed records reject |
| G-04-01 | `bash scripts/uat/test-owned-fixture-cleanup.sh` | PASS; child exit status exactly `1`, owned resources absent, unrelated resources observed before parent teardown, markers `container → context → root-data → generic-work` |
| G-04-01 | `bash scripts/uat/t-25-import-force-rollback.sh` repeated runs 1–3 | PASS on all three isolated invocations; image, privileged, network mode, mount pairs, rollback state, context, and residue assertions active |
| G-04-02 | `make test-all` | PASS; unit suite, strict regression, t-01..t-26, host-clean, exact-status validation, and vet |

| INT-02 / LIFE-01 / STATE-02 | `go test ./internal/registry ./cmd/dcontext -run 'Test(CreateMutationLocks|MutationAdapter|ReservePort|.*Lock)' -count=1` | PASS; shared create lock handoff, exact same-name busy, command adapter routing, and cross-process port reservation |
| INT-02 / LIFE-01 | `bash scripts/uat/test-t12-repeated.sh` | PASS; rounds 1, 2, and 3 each returned zero with two TLS-reachable running environments on distinct reserved ports |

## Scenario Evidence

| ID | Script | Actual status | Evidence |
|---|---|---:|---|
| t-01 | `scripts/uat/t-01-install-discovery.sh` | pass | `RESULTS.json` exact record |
| t-02 | `scripts/uat/t-02-zero-env-list.sh` | pass | `RESULTS.json` exact record |
| t-03 | `scripts/uat/t-03-table-reconcile.sh` | pass | `RESULTS.json` exact record |
| t-04 | `scripts/uat/t-04-active-marker.sh` | pass | `RESULTS.json` exact record |
| t-05 | `scripts/uat/t-05-missing.sh` | pass | `RESULTS.json` exact record |
| t-06 | `scripts/uat/t-06-json-purity.sh` | pass | `RESULTS.json` exact record |
| t-07 | `scripts/uat/t-07-quiet-list.sh` | pass | `RESULTS.json` exact record |
| t-08 | `scripts/uat/t-08-corrupt-env.sh` | pass | `RESULTS.json` exact record |
| t-09 | `scripts/uat/t-09-create-basic.sh` | pass | `RESULTS.json` exact record |
| t-10 | `scripts/uat/t-10-create-invalid-name.sh` | pass | `RESULTS.json` exact record |
| t-11 | `scripts/uat/t-11-create-duplicate.sh` | pass | `RESULTS.json` exact record |
| t-12 | `scripts/uat/t-12-create-concurrent.sh` | pass | captured child diagnostics, distinct ports, TLS reachability, running containers, exact owned cleanup |
| t-13 | `scripts/uat/t-13-create-tls-negative.sh` | pass | `RESULTS.json` exact record |
| t-14 | `scripts/uat/t-14-create-teardown.sh` | pass | `RESULTS.json` exact record |
| t-15 | `scripts/uat/t-15-activate.sh` | pass | `RESULTS.json` exact record |
| t-16 | `scripts/uat/t-16-deactivate.sh` | pass | `RESULTS.json` exact record |
| t-17 | `scripts/uat/t-17-remove.sh` | pass | `RESULTS.json` exact record |
| t-18 | `scripts/uat/t-18-env-var-guard.sh` | pass | `RESULTS.json` exact record |
| t-19 | `scripts/uat/t-19-broken-state.sh` | pass | `RESULTS.json` exact record |
| t-20 | `scripts/uat/t-20-remove-force-current-context.sh` | pass | `RESULTS.json` exact record |
| t-21 | `scripts/uat/t-21-remove-confirmation.sh` | pass | `RESULTS.json` exact record |
| t-22 | `scripts/uat/t-22-export-import-roundtrip.sh` | pass | archive identity/metadata/link assertions |
| t-23 | `scripts/uat/t-23-archive-validation-no-mutation.sh` | pass | hostile archive matrix and no-mutation assertions |
| t-24 | `scripts/uat/t-24-export-preconditions.sh` | pass | guard/precondition/no-output matrix |
| t-25 | `scripts/uat/t-25-import-force-rollback.sh` | pass | three isolated semantic rollback runs |
| t-26 | `scripts/uat/t-26-lock-busy.sh` | pass | real flock contention and absent-root |

Final `RESULTS.json` contains 27 records: one `unit-suite` pass plus exactly one `status: pass` record for each t-01 through t-26. No skip, missing, duplicate, failed, or unknown scenario record exists.

## Gate Evidence

| Gate | Command | Result |
|---|---|---|
| Comparator unit suite | `python3 scripts/uat/test_t25_mount_comparator.py` | PASS; 3 tests |
| Owned cleanup regression | `bash scripts/uat/test-owned-fixture-cleanup.sh` | PASS |
| Repeated rollback | `for run in 1 2 3; do bash scripts/uat/t-25-import-force-rollback.sh; done` | PASS; 3/3 |
| Strict regression | `bash scripts/uat/run-strict-regression.sh` | PASS |
| Full gate | `make test-all` | PASS |
| Exact result validation | `bash scripts/uat/run.sh --validate-results scripts/uat/results/RESULTS.json` | PASS; t-01..t-26 exactly once, all pass |
| Build | `make build` via `run.sh` | PASS |
| Go unit suite | `go test ./...` via `make test-all` | PASS |
| Vet | `go vet ./...` via `make test-all` | PASS |
| Create lock/process tests | `go test ./internal/registry ./cmd/dcontext -run 'Test(CreateMutationLocks|MutationAdapter|ReservePort|.*Lock)' -count=1` | PASS |
| Repeated concurrent create | `bash scripts/uat/test-t12-repeated.sh` | PASS; round 1, round 2, round 3 |
| WORK-clean | `run.sh#postclean` and scenario `assert_no_work_residue` | PASS |
| Host-clean | `run.sh#postclean`; default Docker inspection; `/tmp/dctx-uat.*` inspection | PASS; no containers, contexts, or tmp dirs |
| Harness preservation | `git diff --exit-code -- scripts/uat/run.sh` | PASS; run.sh unchanged |

## Final Marker

`PHASE-04-UAT-PASS`

Plan 04-06 marker: `PHASE-04-06-T12-REPEATED-PASS`.
Final Phase 4 re-verification remains downstream; `04-VERIFICATION.md` was not edited.
