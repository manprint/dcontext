---
phase: 04-export-import-locking
plan: 04
status: passed
verified: 2026-08-14T01:36:00Z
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
    description: "Hostile, corrupt, schema/name-invalid, and unsafe-link archives fail before environment, Docker, context, or registry mutation; low-space and immutable-source branches are covered by targeted Go tests."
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
    description: "Force import switches away from current context, fails at deterministic readiness fault, restores old filesystem/state/container/context, and removes stage/backup/helper residue."
    verification:
      - kind: e2e
        ref: "scripts/uat/t-25-import-force-rollback.sh"
        status: pass
    human_judgment: false
  - id: UAT-T26
    description: "Absent-root setup and real cross-process per-environment flock contention prove global reservation availability, fail-fast busy errors, and mutation-free mutators."
    verification:
      - kind: e2e
        ref: "scripts/uat/t-26-lock-busy.sh"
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
    description: "Runner enumerates t-01 through t-26 and records exactly one pass for each required scenario."
    verification:
      - kind: e2e
        ref: "scripts/uat/run.sh; scripts/uat/results/RESULTS.json"
        status: pass
    human_judgment: false
  - id: UAT-WORK-CLEAN
    description: "Every Phase 4 scenario asserts archive/stage/backup/spool/helper paths under WORK and removes them; runner post-clean sees no dctx-uat WORK directories."
    verification:
      - kind: e2e
        ref: "scripts/uat/lib.sh#assert_work_only/assert_no_work_residue; scripts/uat/run.sh#postclean"
        status: pass
    human_judgment: false
  - id: UAT-HOST-CLEAN
    description: "Docker default context has no dcontext containers or contexts and no /tmp/dctx-uat.* residue after the full suite."
    verification:
      - kind: e2e
        ref: "scripts/uat/run.sh#postclean"
        status: pass
    human_judgment: false
  - id: QUALITY
    description: "Full Go tests, vet, build, strict regression, and make test-all pass."
    verification:
      - kind: other
        ref: "go test ./... -count=1; go vet ./...; make build; make test-all"
        status: pass
    human_judgment: false
---

# Phase 4 UAT: Export, Import & Locking

**Automated Docker UAT proves metadata-safe archive lifecycle, validation ordering, force rollback, fail-fast locking, strict scenario accounting, and clean teardown.**

## Environment

- Host Docker daemon: `29.7.2`
- Host context used for assertions: `default`
- Fixture isolation: per-scenario `WORK` with isolated `HOME`, `DOCKER_CONFIG`, and `TMPDIR`
- Archive tooling: Go PAX/zstd production path; GNU tar/zstd plus Linux ACL/xattr tools only for fixtures/assertions
- Human judgment: `false` for every coverage entry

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
| t-12 | `scripts/uat/t-12-create-concurrent.sh` | pass | `RESULTS.json` exact record |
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
| t-23 | `scripts/uat/t-23-archive-validation-no-mutation.sh` | pass | hostile archive matrix + targeted unit branches |
| t-24 | `scripts/uat/t-24-export-preconditions.sh` | pass | guard/precondition/no-output matrix |
| t-25 | `scripts/uat/t-25-import-force-rollback.sh` | pass | current-context force rollback |
| t-26 | `scripts/uat/t-26-lock-busy.sh` | pass | real flock contention and absent-root |

All required scenarios have exactly one `status: pass` record. No skip, missing, duplicate, or failed record exists.

## Gate Evidence

| Gate | Command | Result |
|---|---|---|
| Targeted scenarios | `bash scripts/uat/t-22-export-import-roundtrip.sh` | PASS |
| Targeted scenarios | `bash scripts/uat/t-23-archive-validation-no-mutation.sh` | PASS |
| Targeted scenarios | `bash scripts/uat/t-24-export-preconditions.sh` | PASS |
| Targeted scenarios | `bash scripts/uat/t-25-import-force-rollback.sh` | PASS |
| Targeted scenarios | `bash scripts/uat/t-26-lock-busy.sh` | PASS |
| Strict regression | `bash scripts/uat/run-strict-regression.sh` | PASS; mixed pass/skip, missing, duplicate, and fail fixtures rejected |
| Full Go tests | `go test ./... -count=1` | PASS |
| Vet | `go vet ./...` | PASS |
| Build | `make build` | PASS |
| Full gate | `make test-all` | PASS |
| Host-clean | `run.sh#postclean` | PASS; no dcontext containers/contexts/tmp dirs |
| WORK-clean | scenario `assert_no_work_residue` + runner temp-dir check | PASS |

## Final Marker

`PHASE-04-UAT-PASS`
