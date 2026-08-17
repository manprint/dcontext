---
phase: 12-create-pipeline-branch-and-cli-surface
plan: 02
status: complete
subsystem: lifecycle-import, cli-surface
tags: [custom-image, imageReference, cobra-flag, validation-order, archive-roundtrip]
requires: [12-01]
provides: [CIM-01, CIM-09, CIM-10, CIM-12, CIM-13, CIM-17]
affects: [internal/lifecycle/import.go, cmd/dcontext/create.go, internal/archive]
tech-stack:
  added: []
  patterns: [D-54 verbatim import honoring, D-57 cmd-layer validation precedence, D-58 map-sourced help]
key-files:
  created: []
  modified:
    - internal/lifecycle/import.go
    - internal/lifecycle/import_test.go
    - internal/archive/archive_test.go
    - cmd/dcontext/create.go
    - cmd/dcontext/help_test.go
    - cmd/dcontext/mutation_lock_test.go
key-decisions:
  - "imageReference honors env.Image verbatim; legacy archives fall back to docker:<Version>-dind (D-54/D-37)"
  - "create --custom-image flag: RunE order Guard → ValidateCustomImage → ValidateName, pre-lock/pre-host (D-57/D-56)"
  - "help usage string built at construction from create.CustomImageNames() — single source of truth, side-effect-free (D-58)"
requirements-completed: [CIM-01, CIM-09, CIM-10, CIM-12, CIM-13, CIM-17]
duration: 12 min
completed: 2026-08-17
actuals:
  tokens: 1419      # chars/4 over realized diff (5677 chars)
  tasks: 2
  commits: 4
coverage:
  - deliverable: "Import honors recorded env.Image verbatim with legacy docker:<Version>-dind fallback (CIM-12)"
    verification:
      - kind: test
        ref: internal/lifecycle/import_test.go#TestImageReferenceHonorsRecordedImage
        status: pass
    human_judgment: false
  - deliverable: "Archive export→import roundtrip preserves Env.Image AND Env.Digest (CIM-13)"
    verification:
      - kind: test
        ref: internal/archive/archive_test.go#TestRoundTripPreservesRecordedImageAndDigest
        status: pass
    human_judgment: false
  - deliverable: "create --custom-image flag accepts curated names, unknown names fail before locks/host; absent flag keeps default (CIM-01, CIM-10)"
    verification:
      - kind: test
        ref: cmd/dcontext/mutation_lock_test.go#TestCreateValidatesCustomImageBeforeHostConstruction
        status: pass
    human_judgment: false
  - deliverable: "create --help lists --custom-image and every name from CustomImageNames(), side-effect-free (CIM-09)"
    verification:
      - kind: test
        ref: cmd/dcontext/help_test.go#TestCreateHelpListsCustomImageFlagAndNames
        status: pass
    human_judgment: false
---

# Phase 12 Plan 2: Import Image Honoring + create --custom-image CLI Surface — Summary

Import rebuilds custom environments by their recorded `env.Image` ref verbatim (legacy archives fall back to `docker:<Version>-dind`), the archive roundtrip preserves image identity + digest through Pack/Inspect, and the CLI exposes `create --custom-image <name>` with locked validation order (Guard → ValidateCustomImage → ValidateName, before locks/host) and side-effect-free help sourced from the same curated map.

Duration: 12 min (2026-08-17T20:33Z → 20:45Z). Tasks: 2. Files: 6.

## Accomplishments

- **`imageReference` honoring (D-54/D-37, CIM-12):** one pure-function change in `internal/lifecycle/import.go` — `env.Image != ""` returns the recorded curated ref verbatim, else `"docker:" + env.Version + "-dind"` (legacy backward compatibility). No signature change; the same function serves all four call sites (normal import, force-import recreate, force-import new container, preflight pull). `verifyImageState` digest contract untouched.
- **Archive roundtrip preservation (CIM-13):** new `TestRoundTripPreservesRecordedImageAndDigest` in `internal/archive/archive_test.go` writes env.json via `registry.WriteEnv` carrying both `image` and `digest` fields, then Pack → Inspect — asserts `Inspection.Env.Image` AND `Inspection.Env.Digest` round-trip (additive fields flow through `readAuthoritativeEnv`; `validateEnv` untouched, still checks only schemaVersion/name).
- **`create --custom-image` flag (D-55/D-56/D-57/D-58, CIM-01/CIM-10/CIM-09):** `cmd/dcontext/create.go` — string flag, no shorthand, no completion func (FUT-CIM-01 deferred); RunE order Guard → `ValidateCustomImage` (if set) → `ValidateName` → mutationRoots → locks → newPinnedHost → `create.Run` with `CustomImage: customImage` passthrough (12-01 field); help usage built at construction from `strings.Join(create.CustomImageNames(), ", ")` — same map as validation, no drift, pure read (HLP-06); Long text mentions the flag.
- **Test pins:** `TestImageReferenceHonorsRecordedImage` (verbatim + fallback), `TestCreateHelpListsCustomImageFlagAndNames` (flag + every map name in help), `TestCreateValidatesCustomImageBeforeHostConstruction` (unknown name → "invalid custom image", `newPinnedHost` stub never called, no environments root created).

## Verification

| Command | Result |
|---------|--------|
| `go test ./internal/lifecycle/ ./internal/archive/` | PASS (both new tests + all pre-existing) |
| `go test ./cmd/dcontext/...` | PASS (new + entire cmd suite incl. help/mutation-lock) |
| `go vet ./internal/lifecycle/... ./internal/archive/... ./cmd/dcontext/...` | CLEAN |
| `go build ./...` | CLEAN |
| `go test ./...` | PASS (9 packages ok, no failures — default path byte-identity preserved) |
| `git diff --name-only` (this plan) | exactly the 6 files in `files_modified` |

## Success Criteria

- CIM-01: `create --custom-image <name>` accepts curated names; absent flag keeps default behavior — satisfied + test-pinned.
- CIM-09: help shows flag + every name from the same map, side-effect-free (`TestHelpDoesNotInitializeLogger` still green) — satisfied + test-pinned.
- CIM-10: cmd-layer precedence Guard → ValidateCustomImage → ValidateName before locks/host — satisfied + test-pinned.
- CIM-12: import rebuilds by recorded Image ref verbatim; legacy fallback `docker:<Version>-dind` — satisfied + test-pinned.
- CIM-13: archive roundtrip preserves env.Image (and Digest) — satisfied + test-pinned.
- CIM-17: Phase 12 test slice for CLI + import delivered (help names, validation order, imageReference honoring, roundtrip).
- `go test ./...` green across the module.

## TDD Gate Compliance

RED/GREEN pairs present in git log for both tasks:
- `test(12-02)` be5f235 → `feat(12-02)` 42bc13f (Task 1: imageReference)
- `test(12-02)` c86fd98 → `feat(12-02)` fdeb4c1 (Task 2: CLI flag)

No REFACTOR commits needed (no cleanup required). RED confirmed failing before implementation (imageReference test failed on legacy one-liner; CLI tests failed with `unknown flag: --custom-image`).

## Deviations from Plan

None - plan executed exactly as written.

## Threat Surface Scan

No new threat surface beyond the plan's `<threat_model>`: T-12-02 rows all mitigated by the implemented order + tests (validation before host construction; help from same map; env.Image checked first with both shapes tested). No new network endpoints, auth paths, or file access patterns.

## Known Stubs

None. No placeholder values, TODOs, or unwired components introduced.

## Self-Check: PASSED

- `internal/lifecycle/import.go` — modified, imageReference honoring present.
- `internal/lifecycle/import_test.go` — TestImageReferenceHonorsRecordedImage present.
- `internal/archive/archive_test.go` — TestRoundTripPreservesRecordedImageAndDigest present.
- `cmd/dcontext/create.go` — flag, order, usage, passthrough present.
- `cmd/dcontext/help_test.go` — TestCreateHelpListsCustomImageFlagAndNames present.
- `cmd/dcontext/mutation_lock_test.go` — TestCreateValidatesCustomImageBeforeHostConstruction present.
- Commits verified: be5f235, 42bc13f, c86fd98, fdeb4c1 all in `git log`.