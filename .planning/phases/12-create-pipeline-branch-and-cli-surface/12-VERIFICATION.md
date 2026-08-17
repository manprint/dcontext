---
phase: 12-create-pipeline-branch-and-cli-surface
verified: 2026-08-17T23:15:00Z
status: passed
score: 11/11 must-haves verified
behavior_unverified: 0
overrides_applied: 0
gaps: []
decision_coverage:
  honored: 10
  total: 10
  not_honored: []
---

# Phase 12: Create Pipeline Branch and CLI Surface — Verification Report

**Phase Goal:** Users can create custom-image environments where the curated ref is used as-is, digest and actual daemon version are recorded in env.json, warnings stay non-blocking, and import preserves image identity — with all existing pipeline guarantees intact.
**Verified:** 2026-08-17T23:15:00Z
**Status:** passed
**Re-verification:** No — initial verification

## Goal Achievement

### Observable Truths

| # | Truth | Status | Evidence |
|---|-------|--------|----------|
| 1 | `create.Run` with `opts.CustomImage` set pulls the FULL curated ref as-is (no docker:*-dind), records the post-pull RepoDigests digest (sha256: prefix) and the full ref in env.json `image`, records the ACTUAL env daemon version, emits the success line | ✓ VERIFIED | `internal/create/create_test.go#TestRunCustomImageSuccess` — asserts `pulled == "ghcr.io/manprint/dind-official-full:1.0.3"`, `pullStateSeen==true`, `env.Image == full ref`, `env.Version == "29.7.2"`, digest `sha256:` prefix, success line present |
| 2 | Custom path makes NO daemon call at resolution (step 3) and never calls PullImage — only PullImageState | ✓ VERIFIED | `create.go` step-3 custom arm is pure `CustomImageRef` lookup (no `ServerVersion`/`ResolveTag`); `TestRunCustomImageHostVersionUnreadableOmitsWarning` succeeds with `svErr` set (would fail if step 3 called ServerVersion); single-occurrence `pulled` assertion proves `PullImage` never invoked on custom arm; `TestRunCustomImageSuccess` pins `pullStateSeen` |
| 3 | Custom pull yielding no RepoDigests fails closed with rollback BEFORE any container/context mutation; env.json stays creating with no digest key | ✓ VERIFIED | `TestRunCustomImageEmptyRepoDigestsFailsClosed` — `len(h.created)==0 && len(c.created)==0`, `assertRollbackState`, env.json `Status=="creating"`, `Digest==""` |
| 4 | Custom path warns on stderr iff best-effort host version read succeeds AND versions differ; read failure omits the warning and proceeds | ✓ VERIFIED | `TestRunCustomImageHostVersionUnreadableOmitsWarning` (svErr → no warning, create succeeds, actual version recorded) + `TestRunCustomImageWarningOnMismatch` (exact warning text `warning: env daemon version 29.7.2 does not match host 20.10.0 (recorded actual)`) |
| 5 | Default path (flag absent) is byte-identical: PullImageState never invoked, env.Image empty, Digest from DistributionInspect, tag-based Version semantics unchanged | ✓ VERIFIED | `TestRunDefaultPathNeverUsesPullImageState` — `pullStateSeen==false`, `env.Image==""`, `env.Digest==testDigest2` (DistributionInspect source), `pulled == "docker:29.7.2-dind"`; default arms in create.go carry only branch-wrapping (reviewed diff) |
| 6 | Run re-validates CustomImage at the top, before env-name validation and before any daemon event or mutation | ✓ VERIFIED | `TestRunRevalidatesCustomImageAtTop` — error contains "invalid custom image", `len(h.events)==0 && len(c.created)==0`; `create.go:142-149` order `ValidateCustomImage` → `ValidateName` |
| 7 | Import of a custom environment pulls the recorded env.Image ref verbatim; legacy archives without Image fall back to docker:`<Version>`-dind | ✓ VERIFIED | `internal/lifecycle/import_test.go#TestImageReferenceHonorsRecordedImage` — both shapes asserted; `import.go:641-646` `imageReference` honors verbatim, legacy fallback intact; all 4 call sites (377, 493, 555, 584) via single function |
| 8 | Export→import roundtrip preserves env.Image identity through the archive | ✓ VERIFIED | `internal/archive/archive_test.go#TestRoundTripPreservesRecordedImageAndDigest` — WriteEnv → Pack → Inspect asserts `Env.Image` AND `Env.Digest` preserved |
| 9 | `create --custom-image <name>` accepts a curated name; unknown name fails before locks/host construction with the choices-listing error; absent flag keeps default behavior | ✓ VERIFIED | `cmd/dcontext/mutation_lock_test.go#TestCreateValidatesCustomImageBeforeHostConstruction` — "invalid custom image" error, `newPinnedHost` stub never called, no environments root created; `TestRunDefaultPathNeverUsesPullImageState` covers absent-flag default |
| 10 | `create --help` shows --custom-image and every name from CustomImageNames(), side-effect-free | ✓ VERIFIED | `cmd/dcontext/help_test.go#TestCreateHelpListsCustomImageFlagAndNames` — output contains `--custom-image` and the exact joined names string (IN-03 fixed: substring-vacuous pass prevented); `TestHelpDoesNotInitializeLogger` still green (side-effect-free) |
| 11 | Validation precedence fixed in cmd layer: Guard → ValidateCustomImage → ValidateName | ✓ VERIFIED | `cmd/dcontext/mutation_lock_test.go#TestCreateCustomImageErrorWinsOverNameError` — both-invalid case surfaces the custom-image error (IN-02 fixed); `cmd/dcontext/create.go:47-60` order confirmed |

**Score:** 11/11 truths verified (0 present, behavior-unverified)

### Required Artifacts

| Artifact | Expected | Status | Details |
| -------- | -------- | ------ | ------- |
| `internal/registry/env.go` | Image field, additive omitempty | ✓ VERIFIED | `Image string \`json:"image,omitempty"\`` (line 50), after Digest, D-34 precedent doc; `EnvSchemaVersion` stays "1" |
| `internal/create/create.go` | RunOptions.CustomImage, HostOps.PullImageState, step-3 branch, repoDigestOf, step-6 branch, step-11 warning block | ✓ VERIFIED | All present: `CustomImage` (line 42), `PullImageState` (line 51), exclusive custom-XOR-default branch (179-201), `repoDigestOf` sha256-only (396-402), step-6 fail-closed + immediate digest WriteEnv (286-308), step-11 best-effort warning (363-369) |
| `internal/create/create_test.go` | fakeHost.PullImageState + 6 new tests | ✓ VERIFIED | fake with `pullState`/`pullStateSeen`, distinct `pull:`/`pullstate:` events; all 6 tests present and passing |
| `internal/lifecycle/import.go` | imageReference honors env.Image | ✓ VERIFIED | Line 641-646 verbatim honoring + legacy fallback; digest contract `HasSuffix(candidate, "@"+digest)` matches repoDigestOf suffix output |
| `internal/lifecycle/import_test.go` | TestImageReferenceHonorsRecordedImage | ✓ VERIFIED | Line 338, both custom and legacy shapes |
| `internal/archive/archive_test.go` | roundtrip Image preservation test | ✓ VERIFIED | Line 340, Image + Digest preserved through Pack/Inspect |
| `cmd/dcontext/create.go` | --custom-image flag, RunE order, usage from CustomImageNames(), RunOptions passthrough | ✓ VERIFIED | Flag (line 93, no shorthand), order Guard→ValidateCustomImage→ValidateName (47-60), usage from `CustomImageNames()` (92), passthrough (81) |
| `cmd/dcontext/help_test.go` | TestCreateHelpListsCustomImageFlagAndNames | ✓ VERIFIED | Line 60, joined-names assertion |
| `cmd/dcontext/mutation_lock_test.go` | TestCreateValidatesCustomImageBeforeHostConstruction | ✓ VERIFIED | Line 248, host-stub pattern; plus TestCreateCustomImageErrorWinsOverNameError (line 285) |

### Key Link Verification

| From | To | Via | Status | Details |
| ---- | --- | --- | ------ | ------- |
| create.Run custom arm | curated ref | `CustomImageRef(opts.CustomImage)` pure map lookup | WIRED | `create.go:185-189`; zero daemon contact at step 3 (svErr test proves) |
| custom pull | env.Digest | `PullImageState` → `repoDigestOf(RepoDigests)` → `env.Digest` + immediate WriteEnv while creating | WIRED | `create.go:292-308`; fail-closed rollback on `!ok` (line 296-300); D-28/D-41 crash-window resolution |
| env.json Image/Digest | import pull | `imageReference(env)` verbatim → `preflightImage` PullImageState | WIRED | `import.go:584,595,641-646`; `verifyImageState` suffix contract matches repoDigestOf output (import.go:630-634 vs create.go:391-392) |
| curated map | CLI help | `strings.Join(create.CustomImageNames(), ", ")` at command construction | WIRED | `cmd/dcontext/create.go:92`; single source of truth, no drift (test reads same map) |
| cmd layer | create.Run | `RunOptions.CustomImage` passthrough | WIRED | `cmd/dcontext/create.go:81` |
| step-3 branch | step-6 pull | exclusive `custom` bool | WIRED | PullImageState unreachable on default arm (test-pinned); PullImage unreachable on custom arm (single-occurrence pulled assertion) |

### Data-Flow Trace (Level 4)

| Artifact | Data Variable | Source | Produces Real Data | Status |
| -------- | ------------- | ------ | ------------------ | ------ |
| create.go custom pull | `imageRef` | `CustomImageRef` map constant (curated 1.0.3 refs) | ✓ FLOWING | full curated ref, never docker:*-dind |
| create.go env.Digest | `digest` | `PullImageState` → `InspectImage` → `RepoDigests` | ✓ FLOWING | post-pull real daemon data; sha256-only enforced in repoDigestOf |
| env.go `Image` | `env.Image` | custom-arm `imageRef` (D-53) | ✓ FLOWING | written custom path only; empty default |
| import.go ref | `env.Image`/`env.Version` | env.json recorded fields | ✓ FLOWING | verbatim honoring; legacy fallback docker:`<Version>`-dind |
| CLI help names | usage string | `CustomImageNames()` fresh sorted slice | ✓ FLOWING | same map as validation/resolution (CIM-02) |

### Behavioral Spot-Checks

| Behavior | Command | Result | Status |
| -------- | ------- | ------ | ------ |
| Full module test suite | `go test -count=1 ./...` | 9 packages ok, 0 failures | ✓ PASS |
| Build | `go build ./...` | exit 0 | ✓ PASS |
| Vet | `go vet ./...` | exit 0 | ✓ PASS |
| Named behavioral tests (11) | `go test -count=1 -v -run 'TestRunCustomImageSuccess\|TestRunDefaultPathNeverUsesPullImageState\|TestRunCustomImageEmptyRepoDigestsFailsClosed\|TestRunCustomImageHostVersionUnreadableOmitsWarning\|TestRunCustomImageWarningOnMismatch\|TestRunRevalidatesCustomImageAtTop\|TestImageReferenceHonorsRecordedImage\|TestRoundTripPreservesRecordedImageAndDigest\|TestCreateHelpListsCustomImageFlagAndNames\|TestCreateValidatesCustomImageBeforeHostConstruction\|TestCreateCustomImageErrorWinsOverNameError'` | all 11 PASS | ✓ PASS |

### Probe Execution

No probes declared in PLANs or SUMMARYs; no `scripts/*/tests/probe-*.sh` conventional probes exist. Step 7c: N/A.

### Requirements Coverage

| Requirement | Description | Status | Evidence |
| ----------- | ----------- | ------ | -------- |
| CIM-01 | `create` accepts `--custom-image <name>`; absent flag keeps default | ✓ SATISFIED | flag + passthrough (cmd/dcontext/create.go:93,81); byte-identity test |
| CIM-04 | Custom path uses full ref as-is, skips host-version chain; ServerVersion best-effort only | ✓ SATISFIED | step-3 branch + svErr test + TestRunCustomImageSuccess |
| CIM-05 | Digest captured post-pull from RepoDigests, persisted in env.json; fail closed with rollback | ✓ SATISFIED | step-6 + repoDigestOf + fail-closed test |
| CIM-06 | env.json records actual env daemon version on both paths | ✓ SATISFIED | step-11 `recordedVersion=envVersion`; custom records actual (TestRunCustomImageSuccess Version=="29.7.2") |
| CIM-07 | Warning preserved, non-blocking, fails safe on unreadable host | ✓ SATISFIED | D-52 err==nil guard + 2 warning tests |
| CIM-09 | `create --help` shows flag + names from same map, side-effect-free | ✓ SATISFIED | help test + TestHelpDoesNotInitializeLogger green |
| CIM-10 | Validation precedence fixed and tested (custom-image first, then env name) | ✓ SATISFIED | cmd layer + Run top + both-invalid test |
| CIM-11 | env.json gains additive omitempty Image field; no migration | ✓ SATISFIED | env.go:50, schema "1" |
| CIM-12 | Import rebuilds by recorded image ref; no stock substitution | ✓ SATISFIED | imageReference verbatim + test |
| CIM-13 | Export→import roundtrip preserves image identity and digest | ✓ SATISFIED | archive roundtrip test |
| CIM-14 | Default behavior unchanged when flag absent | ✓ SATISFIED | byte-identity test + full suite green |
| CIM-15 | Full safety pipeline preserved for custom images (TLS, port, locks, write-ahead, rollback, stderr-only) | ✓ SATISFIED | steps 2/4/7-10/12 untouched; fail-closed test asserts zero container/context mutation before rollback; pre-existing pipeline tests green |
| CIM-17 | Unit tests cover map, validation, branch, digest capture, Image field, unchanged default | ✓ SATISFIED | 11 phase tests + full suite |

**Orphaned requirements:** none — union of plan claims (12-01: CIM-04,05,06,07,10,11,14,15,17; 12-02: CIM-01,09,10,12,13,17) covers all 13 Phase 12 requirements. CIM-18/19/20 correctly belong to Phase 13 (UAT) — out of scope per phase boundary.

### Decision Coverage

`gsd-tools query check.decision-coverage-verify` — **10/10 honored, 0 not_honored**: D-49/D-50/D-51/D-52/D-53/D-54/D-55/D-56/D-57/D-58 all implemented. Non-blocking gate.

### Code Review Findings Resolution (12-REVIEW.md)

| Finding | Severity | Resolution |
| ------- | -------- | ---------- |
| WR-01 import honors archive-controlled env.Image verbatim (privileged pull) | warning | Threat-model rationale corrected in commit 3c6c316 — accepted residual risk (no new privilege class; import already executed arbitrary images; digest gate self-consistent; D-54 locked decision). No runtime guard added — documented acceptance, not a phase-goal failure. |
| IN-01 list A1 fallback misreports custom envs' image | info | NOT fixed — `list.go` untouched this phase; display-side, pre-existing code, adjacent to CONTEXT-deferred "Image in list/inspect display" FUT item. Informational only. |
| IN-02 cmd-layer D-57 ordering not test-pinned | info | FIXED — `TestCreateCustomImageErrorWinsOverNameError` added |
| IN-03 help test substring collision | info | FIXED — joined-names assertion |
| IN-04 fail-closed error wording | info | FIXED — "no sha256 digest captured (RepoDigests %v)" |
| IN-05 repoDigestOf accepts any digest algorithm | info | FIXED — `strings.HasPrefix(d, "sha256:")` enforced in repoDigestOf |
| IN-06 transient creating record asymmetry | info | FIXED — documented in create.go step-5 comment (IN-06) |

### Anti-Patterns Found

| File | Line | Pattern | Severity | Impact |
| ---- | ---- | ------- | -------- | ------ |
| internal/create/create.go | 241 | "placeholder" in comment | ℹ️ Info | Comment text "no empty string, no placeholder" — describes the absence of a stub; not a stub itself. No TBD/FIXME/XXX/TODO/HACK markers anywhere in the 10 phase files. |

### Human Verification Required

N/A — Phase 12 is pipeline/CLI-surface infrastructure with every behavior test-pinned (11 named tests cover the resolution branch, fail-closed rollback, warning failsafe, byte-identity, validation order, import honoring, and roundtrip). Real-daemon end-to-end UAT (create with both curated names, env running, digest/version assertions, stop→start lifecycle) is explicitly Phase 13 scope (CIM-18/19/20), per phase boundary.

### Gaps Summary

No gaps. All 11 must-have truths verified with passing behavioral tests; all 5 ROADMAP success criteria satisfied; all 13 Phase 12 requirements satisfied; `go build`/`go vet`/`go test -count=1 ./...` all green; decision coverage 10/10; all 7 code-review findings resolved (5 fixed, 1 documented, 1 informational).

**Informational notes (non-blocking):**
- `REQUIREMENTS.md` checkboxes for CIM-04/05/06/07/11/14/15 and the status table rows remain "Pending" — state doc not yet updated for Phase 12 completion; orchestrator updates ROADMAP/STATE after this verification.
- IN-01 (list A1 fallback) remains open — suggest extending the fallback to prefer `env.Image` in the FUT work covering Image display.

---

_Verified: 2026-08-17T23:15:00Z_
_Verifier: Claude (gsd-verifier)_