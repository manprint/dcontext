# Phase 13: Custom-Image UAT and Quality Gates - Context

**Gathered:** 2026-08-17
**Status:** Ready for planning

<domain>
## Phase Boundary

Phase 13 certifies the Phase 11+12 custom-image work end-to-end: a dedicated UAT scenario creates with both curated names (env running, env.json digest/version, warning non-blocking, stop→start lifecycle), the help-matrix extension asserts unknown-name errors and `--help` listing both names under no-daemon isolated HOME/DOCKER_CONFIG (HLP-06), export→import roundtrip preserves image identity + digest, and the suite stays clean-host compliant (PRE-FLIGHT ghcr reachability check, one pull per variant, documented owned-marker residue policy). User-facing and testing documentation are updated to match the shipped flag, map, digest, and warning behavior. Phase 13 delivers NO new product code — certification + docs only (unit-level product behavior already shipped in Phases 11-12).
</domain>

<decisions>
## Implementation Decisions

### UAT Warning Assertion (deterministic under live daemon)
- **D-59:** The custom-image UAT asserts the warning is NON-BLOCKING only: create succeeds (exit 0, env running) with or without a stderr warning — the warning's presence depends on host-vs-custom-image version match (D-51), unknowable against a live daemon. The warning-present/absent behavior itself is already deterministically unit-tested in Phase 12 (`TestRunCustomImageWarningOnMismatch`, `TestRunCustomImageHostVersionUnreadableOmitsWarning`, `TestRunPairingMismatchWarnsAndRecordsActual`). UAT captures stderr but does not assert on warning presence.

### GHCR Reachability Pre-Flight
- **D-60:** `run.sh` runs a PRE-FLIGHT ghcr reachability check before custom-image scenarios. If unreachable: custom-image scenarios (t-31+ new ones) are SKIPPED, recorded as `"status":"skip"` with a `"reason":"ghcr unreachable"` field in RESULTS.json, and run.sh exits NON-ZERO at the end (a SKIP never masquerades as a pass; never silently skipped — CIM-19). Non-custom scenarios still run. The check is never auto-bypassed (no `|| true`, no silent fallback).

### Docs Scope
- **D-61:** All relevant docs updated to match shipped behavior (CIM-20): `GETTING-STARTED.md` (--custom-image usage), `CONFIGURATION.md` (curated map: refs pinned 1.0.3, digest policy, warning semantics), `TESTING.md` (new UAT scenarios, pre-flight, residue policy), `ARCHITECTURE.md` (create branch + import substitution), `PROJECT.md` (stale `:latest` → `:1.0.3` refs, milestone status). README.md updated if it mentions create.

### Claude's Discretion
- New UAT scenario file names/numbers (t-31+), exact pre-flight probe method (docker pull manifest vs HEAD request) — must be reliable and never silently skipped.
- Owned-marker residue policy wording in POST-CLEANUP docs (mirroring existing `register_owned_fixture`/`cleanup_marker` mechanics).
- Exact docs wording and which README line references create.

</decisions>

<code_context>
## Existing Code Insights

### Reusable Assets
- `scripts/uat/` — 30 scenarios (t-01..t-30) + `lib.sh` (assert helpers, `need_daemon`/`need_jq`/`need_curl`, `register_owned_fixture`/`own_env`/`cleanup_owned_fixture` EXIT-trap residue cleanup, root-clean helper), `run.sh` (per-scenario isolated HOME/WORK, host-container + work-root leak checks, RESULTS.json).
- `internal/create/custom.go` — curated map, `CustomImageNames()` (2 names), `ValidateCustomImage` (Phase 11, the validation the UAT exercises).
- `internal/create/create.go` — custom path: `--custom-image` resolves full ref, post-pull RepoDigests digest capture, warning flow (Phase 12).
- `internal/lifecycle/import.go` — `imageReference` honors `env.Image` verbatim, legacy fallback (Phase 12).
- `cmd/dcontext/create.go` — `--custom-image` flag, validation order, map-sourced help (Phase 12).
- `internal/registry/env.go` — `Image` field (omitempty) added Phase 12; UAT asserts `env.json` `image` + `digest` fields.

### Established Patterns
- Scenario convention: `source lib.sh`, `ID=<name>`, `need_*` guards, `register_owned_fixture` BEFORE create, `pass`/`fail` with ID, isolated `HOME` per scenario (run.sh).
- Host-leak accounting in run.sh (PRE_CONTAINERS snapshot → leak_check diff) — extend for the owned-marker residue policy.
- `results/RESULTS.json` — `{total,passed,failed,tests:[{name,status}]}`; add `skip` status + reason.

### Integration Points
- `run.sh`: PRE-FLIGHT probe before the scenario loop; skip-recording + non-zero exit path.
- `scripts/uat/lib.sh`: any helper for the reachability probe (curl to ghcr) + skip marker.
- New scenario files: `t-31-custom-image-create.sh`, `t-32-help-matrix.sh`, `t-33-custom-image-roundtrip.sh` (numbers per convention).
- Docs: `GETTING-STARTED.md`, `CONFIGURATION.md`, `TESTING.md`, `ARCHITECTURE.md`, `PROJECT.md`, `README.md`.

</code_context>

<specifics>
## Specific Ideas

No specific requirements beyond the locked decisions — standard UAT/doc conventions apply.

</specifics>

<deferred>
## Deferred Ideas

- Shell completion for `--custom-image` values (`RegisterFlagCompletionFunc`) — FUT-CIM-01.
- "Did you mean" suggestions on unknown names — not in scope.
- More curated images / user-extensible list via config file — FUT-CIM-04.
- `Image` provenance surfaced in `list`/`inspect` display — not in scope.

</deferred>