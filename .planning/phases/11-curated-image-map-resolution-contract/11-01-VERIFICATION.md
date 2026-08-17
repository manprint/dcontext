---
phase: 11-curated-image-map-resolution-contract
verified: 2026-08-17T21:30:00Z
status: passed
score: 5/5 must-haves verified
behavior_unverified: 0
overrides_applied: 0
deferred:
  - truth: "Unknown --custom-image names fail hard before any mutation with a non-zero exit and stderr message listing valid choices (roadmap SC 2 CLI half)"
    addressed_in: "Phase 12"
    evidence: "Phase 12 SC #4: 'validation order (custom-image name, then env name) is fixed and tested'; CIM-01 (flag acceptance) is Phase 12; plan T-11-04 accepts no runtime call site in Phase 11 (pure package, zero consumers yet); D-31 dual placement (cmd pre-check + create.Run re-validation) explicitly Phase 12"
---

# Phase 11: Curated Image Map and Resolution Contract Verification Report

**Phase Goal:** Users get a deterministic, code-locked curated image map with exact-match selection, validated pre-mutation, and a decided import/digest policy that makes custom environments reproducible.
**Verified:** 2026-08-17T21:30:00Z
**Status:** passed
**Re-verification:** No — initial verification

## Goal Achievement

### Observable Truths

| #   | Truth   | Status     | Evidence       |
| --- | ------- | ---------- | -------------- |
| 1   | CustomImageRef(name) resolves both curated names to full ghcr.io refs tagged 1.0.3, ok=false for unknown names | ✓ VERIFIED | `internal/create/custom.go:24-27` — bare map lookup, no lowercasing/prefix matching; `custom_test.go:45-58` TestCustomImageRefResolvesAllNames PASSES (run live) |
| 2   | CustomImageNames() returns exactly the two curated names in sorted order; list non-empty | ✓ VERIFIED | `custom.go:33-40` — fresh slice cap len(map), sort.Strings; TestCustomImageNamesNonEmpty/Sorted/Unique all PASS |
| 3   | ValidateCustomImage(name) nil for exact matches; error `invalid custom image %q: must be one of [...]` naming EVERY valid choice for unknown/case-mismatched | ✓ VERIFIED | `custom.go:47-51` — error built from `strings.Join(CustomImageNames(), " ")` (derived from map, cannot drift); TestValidateCustomImageValid/UnknownListsChoices/CaseSensitive PASS; D-33 shape pinned via HasPrefix in test |
| 4   | Every curated ref parses with distribution/reference grammar, fully qualified on ghcr.io, explicit tag, never bare latest | ✓ VERIFIED | `custom_test.go:102-127` TestCuratedRefsGrammar PASSES: ParseNormalizedNamed, Domain=="ghcr.io", NamedTagged assert, Tag()!="latest" for both refs; GHCR live tag check confirms 1.0.3 exists on both repos |
| 5   | go.mod lists github.com/distribution/reference v0.6.0 in direct require block (no `// indirect`), no new module hash in go.sum | ✓ VERIFIED | `go.mod:6` — direct block, no indirect comment; `git diff go.sum` = 0 lines (byte-identical); hash anchored at go.sum:29-30; `go mod tidy` re-run idempotent (no diff) |

**Score:** 5/5 truths verified (0 present, behavior-unverified)

### Deferred Items

| # | Item | Addressed In | Evidence |
|---|------|-------------|----------|
| 1 | Roadmap SC 2 CLI half — unknown `--custom-image` names fail hard pre-mutation with non-zero exit + stderr | Phase 12 | Phase 12 SC #4 "validation order (custom-image name, then env name) is fixed and tested"; CIM-01 (flag) Phase 12; D-31 dual placement; T-11-04 accepted: no call site in Phase 11 |
| 2 | Roadmap SC 2 stderr message surface (flag help/usage listing) | Phase 12 | Phase 12 SC #4 help-matrix extension; HLP-06 static help sourced from same map (CustomImageNames) |

### Required Artifacts

| Artifact | Expected    | Status | Details |
| -------- | ----------- | ------ | ------- |
| `internal/create/custom.go` | unexported 2-entry curatedImages map + 3 pure accessors | ✓ VERIFIED | 52 lines; stdlib imports only (fmt/sort/strings); no distribution/reference import in production code; map: `dind-official-full`→`ghcr.io/manprint/dind-official-full:1.0.3`, `dind-official-full-minimal`→`ghcr.io/manprint/dind-official-full-minimal:1.0.3` |
| `internal/create/custom_test.go` | 8 same-package tests (7 stdlib contract/invariant + TestCuratedRefsGrammar) | ✓ VERIFIED | 127 lines; all 8 run and PASS live; imports strings, fmt, testing, distribution/reference |
| `go.mod` | distribution/reference v0.6.0 promoted to direct require | ✓ VERIFIED | Line 6, no `// indirect`; indirect block no longer contains it; go.sum unchanged |

### Key Link Verification

| From | To  | Via | Status | Details |
| ---- | --- | --- | ------ | ------- |
| CustomImageRef / CustomImageNames / ValidateCustomImage | curatedImages map | All three read the same unexported map var | WIRED | `custom.go:17-20` single map; accessors at 24-27, 33-40, 47-51 — drift impossible by construction |
| ValidateCustomImage error | CustomImageNames() | `strings.Join(CustomImageNames(), " ")` | WIRED | `custom.go:51` — error text derived from map, not second copy; test asserts every name is substring of error |
| custom_test.go | distribution/reference (go.mod promotion) | import in test file drives tidy promotion | WIRED | `custom_test.go:8` imports `github.com/distribution/reference`; `go.mod:6` direct; `git diff go.sum` empty |

### Data-Flow Trace (Level 4)

| Artifact | Data Variable | Source | Produces Real Data | Status |
| -------- | ------------- | ------ | ------------------ | ------ |
| curatedImages | map values | compile-time constants (PLAN/CONTEXT-locked refs) | Yes — refs verified live on GHCR (1.0.3 tag exists on both repos) | ✓ FLOWING |

No runtime data plane in this phase — pure accessor package, no daemon/I/O (by design, T-11-04).

### Behavioral Spot-Checks

| Behavior | Command | Result | Status |
| -------- | ------- | ------ | ------ |
| All 8 curated-map/validation/grammar tests pass | `go test ./internal/create/ -run 'TestCustomImage\|TestValidateCustomImage\|TestCuratedRefsGrammar' -v` | 8/8 PASS (non-empty, sorted, unique, resolve, valid, choices-listing, case-sensitive, grammar) | ✓ PASS |
| Package test suite green | `go test ./internal/create/...` | ok | ✓ PASS |
| Vet clean | `go vet ./internal/create/...` | clean | ✓ PASS |
| Full build | `go build ./...` | ok | ✓ PASS |
| go.sum unchanged | `git diff 177f12a~1..HEAD -- go.sum \| wc -l` | 0 lines | ✓ PASS |
| Tidy idempotent | `go mod tidy` then `git diff --stat go.mod go.sum` | no diff | ✓ PASS |
| `latest` absent from production code | `grep -c "latest" internal/create/custom.go` | 0 (plan gate ≤0 satisfied) | ✓ PASS |
| Tag 1.0.3 live on GHCR | `curl ghcr.io/v2/manprint/dind-official-full{,-minimal}/tags/list` | both repos list `1.0.3` | ✓ PASS (confirms PLAN live-verified claim) |

### Probe Execution

No probes declared in PLAN/SUMMARY — phase uses unit-test + CLI-command verification, all executed above. SKIPPED (no probe files; `find scripts -path '*/tests/probe-*.sh'` empty).

### Requirements Coverage

| Requirement | Source Plan | Description | Status | Evidence |
| ----------- | ---------- | ----------- | ------ | -------- |
| CIM-02 | 11-01 | code-constant map, single source of truth, sorted names, non-empty test | ✓ SATISFIED | custom.go:17-20, 33-40; TestCustomImageNamesNonEmpty/Sorted/Unique PASS |
| CIM-03 | 11-01 | exact case-sensitive validation, hard error listing every valid choice from map | ✓ SATISFIED (contract layer) | custom.go:47-51; Valid/UnknownListsChoices/CaseSensitive PASS; CLI non-zero-exit half deferred to Phase 12 (CIM-01, D-31) |
| CIM-08 | 11-01 | digest-pin policy: versioned tag over :latest, post-pull capture, documented | ✓ SATISFIED | map pins 1.0.3 (live-verified 2026-08-17); TestCuratedRefsGrammar enforces non-latest; Policy Record in PLAN.md:56-59 |
| CIM-16 | 11-01 | import-substitution policy decided + documented (additive Image field + import by recorded ref) | ✓ SATISFIED (policy record) | PLAN.md:61-64 Policy Record; doc comment custom.go:13-14; implementation Phase 12 per plan scope |
| CIM-17 | 11-01 | unit tests: map, exact-match validation, ref grammar (Phase 11 slice); branch/digest/Image-field/default-path tests Phase 12 | ✓ SATISFIED (Phase 11 slice) | 8 tests delivered per plan success criteria; remaining CIM-17 items explicitly Phase 12 (CONTEXT boundary) |

All 5 requirement IDs from PLAN frontmatter accounted for. No orphaned requirements — REQUIREMENTS.md maps exactly CIM-02/03/08/16/17 to Phase 11, all marked [x] Complete in tracking table.

### Anti-Patterns Found

| File | Line | Pattern | Severity | Impact |
| ---- | ---- | ------- | -------- | ------ |
| — | — | none | — | — |

No TBD/FIXME/XXX/TODO/HACK/placeholder markers. No stubs (all functions substantive, all behavior test-pinned). No hardcoded-empty props.

**Info note (not a gap):** SUMMARY.md:160 claims `grep -c "latest" custom.go` = 1 ("prose mention in doc comment"), but actual count is 0 — the doc comment says "never the floating tag" without the literal string. Actual state (0) is BETTER than the plan gate (≤0). SUMMARY note inaccurate in favorable direction; no remediation needed.

### Human Verification Required

None. All truths are behavior-exercised by passing named tests; map values cross-checked against CONTEXT-locked refs and live GHCR tags by this verifier; diff scope confirmed (only custom.go, custom_test.go, go.mod + planning docs — create.go/env.go/import.go/cmd/dcontext untouched).

### Gaps Summary

No gaps. Phase goal achieved: deterministic code-locked curated map (unexported, accessor-only, single source of truth), exact case-sensitive validation contract with choices-listing error (test-pinned), digest-pin (1.0.3, live-verified, never latest) and import-substitution (additive Image field, legacy fallback) policies decided and recorded for Phase 12. Pre-mutation CLI enforcement (non-zero exit + stderr) is Phase 12 scope by explicit design (D-31, CIM-01) — deferred, not missing.

---

_Verified: 2026-08-17T21:30:00Z_
_Verifier: Claude (gsd-verifier)_