<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions

#### UAT Warning Assertion (deterministic under live daemon)
- **D-59:** The custom-image UAT asserts the warning is NON-BLOCKING only: create succeeds (exit 0, env running) with or without a stderr warning — the warning's presence depends on host-vs-custom-image version match (D-51), unknowable against a live daemon. The warning-present/absent behavior itself is already deterministically unit-tested in Phase 12 (`TestRunCustomImageWarningOnMismatch`, `TestRunCustomImageHostVersionUnreadableOmitsWarning`, `TestRunPairingMismatchWarnsAndRecordsActual`). UAT captures stderr but does not assert on warning presence.

#### GHCR Reachability Pre-Flight
- **D-60:** `run.sh` runs a PRE-FLIGHT ghcr reachability check before custom-image scenarios. If unreachable: custom-image scenarios (t-31+ new ones) are SKIPPED, recorded as `"status":"skip"` with a `"reason":"ghcr unreachable"` field in RESULTS.json, and run.sh exits NON-ZERO at the end (a SKIP never masquerades as a pass; never silently skipped — CIM-19). Non-custom scenarios still run. The check is never auto-bypassed (no `|| true`, no silent fallback).

#### Docs Scope
- **D-61:** All relevant docs updated to match shipped behavior (CIM-20): `GETTING-STARTED.md` (--custom-image usage), `CONFIGURATION.md` (curated map: refs pinned 1.0.3, digest policy, warning semantics), `TESTING.md` (new UAT scenarios, pre-flight, residue policy), `ARCHITECTURE.md` (create branch + import substitution), `PROJECT.md` (stale `:latest` → `:1.0.3` refs, milestone status). README.md updated if it mentions create.

### Claude's Discretion
- New UAT scenario file names/numbers (t-31+), exact pre-flight probe method (docker pull manifest vs HEAD request) — must be reliable and never silently skipped.
- Owned-marker residue policy wording in POST-CLEANUP docs (mirroring existing `register_owned_fixture`/`cleanup_marker` mechanics).
- Exact docs wording and which README line references create.

### Deferred Ideas (OUT OF SCOPE)
- Shell completion for `--custom-image` values (`RegisterFlagCompletionFunc`) — FUT-CIM-01.
- "Did you mean" suggestions on unknown names — not in scope.
- More curated images / user-extensible list via config file — FUT-CIM-04.
- `Image` provenance surfaced in `list`/`inspect` display — not in scope.
</user_constraints>

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| CIM-18 | Automated UAT: dedicated custom-image scenario — create with both curated names, env running, env.json digest (`sha256:` prefix) + version, unknown-name error, stop→start lifecycle. Warning-present wording superseded by D-59 (non-blocking only). | Sections Key Findings F1-F2, Existing Patterns P1-P4, Integration Points t-31/t-32 |
| CIM-19 | Suite stays clean-host compliant: PRE-FLIGHT ghcr reachability check (never silently skipped), one pull per variant, documented owned-marker residue policy in POST-CLEANUP. | Sections Key Findings F3, Existing Patterns P2, Integration Points pre-flight, PITFALLS 1-3 |
| CIM-20 | User-facing + testing docs match shipped flag, map, digest, warning, import behavior. | Sections Key Findings F5-F6, Existing Patterns P6-P8, Integration Points docs table |

Note: `workflow.nyquist_validation` is `false` in `.planning/config.json` — the Validation Architecture section is omitted per protocol.
</phase_requirements>

# Phase 13: Custom-Image UAT and Quality Gates — Research

**Researched:** 2026-08-17
**Domain:** UAT harness mechanics, custom-image product surface, export/import roundtrip, docs inventory
**Confidence:** HIGH

## Summary

Phase 13 ships **no product code** — it certifies Phase 11+12 custom-image behavior through three new UAT scenarios (t-31 create-both-names, t-32 no-daemon help-matrix, t-33 custom-image roundtrip), a `run.sh` PRE-FLIGHT ghcr reachability probe with `"status":"skip"` recording + non-zero exit (D-60), and the D-61 docs sweep. Every mechanism needed already exists in the harness: scenario glob auto-enrollment, `register_owned_fixture`/`own_env`/`cleanup_owned_fixture` EXIT-trap residue cleanup, `assert_*` helpers, and the `cleanup_marker`/`UAT_CLEANUP_TRACE` audit channel — the new work is wiring, not invention.

The pre-flight probe was **live-verified this session**: the anonymous-token + manifest-HEAD recipe against `ghcr.io` returns HTTP 200 with an OCI index content-type for `ghcr.io/manprint/dind-official-full:1.0.3` — no pull side-effect, satisfying CIM-19's one-pull-per-variant constraint. Skip recording should reuse the standard exit-code-77 convention already referenced in `TESTING.md:48`, with run.sh converting 77 → `{"status":"skip","reason":"ghcr unreachable"}` and failing the run if any skip occurred.

**Primary recommendation:** Pre-flight = curl anonymous-token + manifest HEAD (not `docker pull`); skip = scenario exits 77 when `UAT_GHCR_REACHABLE != 1`; run.sh records skip with fixed reason and exits non-zero on any skip; unknown-name error asserted in t-32 (no-daemon, per CONTEXT), create+digest+version+lifecycle in t-31, identity+digest roundtrip in t-33.

## Key Findings

### F1 — UAT scenario conventions are fully established; new scenarios plug in by glob alone

- Runner discovers scenarios by glob — `for script in "${SCRIPT_DIR}"/t-*.sh` (run.sh:32) — **no id list to update** ([VERIFIED: scripts/uat/run.sh:32-44]). A new `t-31-*.sh` file auto-enrolls.
- Every scenario sources `lib.sh`, declares `ID=<name>`, and exits 0 on pass / `fail "${ID}" "..."` on error (lib.sh:25-26). Pattern verified in t-09/t-10/t-22.
- Per-scenario isolation is harness-enforced: `WORK=$(mktemp -d /tmp/dctx-uat.XXXXXX)`, `HOME=${WORK}/home`, `DOCKER_CONFIG=${HOME}/.docker`, `TMPDIR` (lib.sh:7,17-20). Two EXIT traps: the minimal `rm -rf "${WORK}"` armed at line 15, then the full `cleanup_owned_fixture` trap at line 205 ([VERIFIED: scripts/uat/lib.sh:7-20,15,175-205]).
- Host-clean is enforced by diff, not veto: `PRE_CONTAINERS` snapshot (run.sh:21-30), then `leak_check host-container-leak` + `leak_check work-root-leak` after the loop (run.sh:48-71). Both count toward totals, so a leak reds the run ([VERIFIED: scripts/uat/run.sh:21-30,48-71]).

### F2 — RESULTS.json has no skip status today; the shape is additive

Current writer emits only `"pass"`/`"fail"` per test, `{total, passed, failed, tests:[{name,status}], timestamp}` ([VERIFIED: scripts/uat/run.sh:39,42,73-82] verbatim: `results+=("{\"name\":\"${name}\",\"status\":\"pass\"}")` / `"status":"fail"`). A skip entry is purely additive — `{"name":...,"status":"skip","reason":"ghcr unreachable"}` — with a `skipped` counter and the exit condition extended from `[ "${failed}" -eq 0 ]` (run.sh:85) to `failed -eq 0 && skipped -eq 0` (D-60 non-zero exit on skip). `TESTING.md:48` already names exit code 77 as the skip convention the runner "does not reject" — reusing 77 makes run.sh's skip detection standard rather than novel.

### F3 — Curated map, names, and error format are the assertable surface

[VERIFIED: internal/create/custom.go:17-20] verbatim:
```go
var curatedImages = map[string]string{
	"dind-official-full":         "ghcr.io/manprint/dind-official-full:1.0.3",
	"dind-official-full-minimal": "ghcr.io/manprint/dind-official-full-minimal:1.0.3",
}
```
- `CustomImageNames()` returns **sorted** names (`sort.Strings`, custom.go:33-40) → help/error ordering deterministic: `dind-official-full, dind-official-full-minimal` (help join ", ") and `[dind-official-full dind-official-full-minimal]` (error join " ").
- `ValidateCustomImage` error, [VERIFIED: internal/create/custom.go:51] verbatim: `fmt.Errorf("invalid custom image %q: must be one of [%s]", name, strings.Join(CustomImageNames(), " "))`. UAT asserts: non-zero exit + stderr contains `invalid custom image` + both names.

### F4 — env.json custom-path surface under test

`Env.Image` (D-53), [VERIFIED: internal/registry/env.go:48-50] verbatim: `Image string \`json:"image,omitempty"\` // Image is the curated image ref the env was created from (D-53). // Written on the custom path only; empty on the default path.` Combined with the t-09 assertion pattern (env.json `status`=`running`, `.digest | startswith("sha256:")`, non-empty `.version` — t-09:23-26), a custom scenario asserts:
- `.image` == the full pinned ref (`ghcr.io/manprint/dind-official-full:1.0.3`), exact
- `.digest` startswith `sha256:` (digest captured post-pull from RepoDigests, fail-closed, create.go:286-308)
- `.version` non-empty AND == the env daemon's actual version (CIM-06: custom path records `envVersion` from post-boot verify, create.go:359-378; the default-path `tag` value is NOT used on the custom branch). Deterministic check: `docker --context dcontext-<env> version --format '{{.Server.Version}}'` equals `.version` — same pattern as t-09:39-42 but WITHOUT asserting host pairing (D-51: host-vs-custom version match is unknowable).
- `.status` == `running`; stop→start lifecycle via `deactivate` (→ `stopped`) + `activate` (→ `running`) — precedents t-09/t-22 (deactivate at t-22:23).

### F5 — Roundtrip precedent and the custom-image delta

t-22 asserts archive fidelity: zstd integrity, PAX listing, env.json digest equality between archive and live env (t-22:65-72), container image/privileged/network/mounts after import (t-22:96-105), imported digest re-check (t-22:106). The **custom delta** (CIM-12/CIM-13) is image identity + digest:
- `imageReference` honors `env.Image` verbatim, [VERIFIED: internal/lifecycle/import.go:641-646] verbatim: `if env.Image != "" { return env.Image }; return "docker:" + env.Version + "-dind"` — the legacy fallback exists precisely for old archives; a custom archive rebuilds from its recorded ref.
- `verifyImageState` (import.go:620-636) matches the archived digest against the pulled image's `RepoDigests` (`candidate == digest || strings.HasSuffix(candidate, "@"+digest)`); the digest in the archived env.json is what import re-verifies — same pinned tag ⇒ same manifest ⇒ deterministic.
- t-33 assertions: archive env.json `.image` == live env.json `.image`; `.digest` equality across export→import (t-22:71-72,106 pattern); container `Config.Image` == the ghcr ref after import (t-22:96,100 pattern). Metadata/xattr/hardlink fidelity fixtures (t-22:27-51) are **not** needed in t-33 — that coverage belongs to t-22; t-33 is the identity+digest delta.
- Roundtrip ordering precedent: create → deactivate → export → remove --force → import → assert → remove (t-22:22-23,74-76,108). `own_env` BEFORE create; `unregister_owned_fixture` + `rm` of archive/stderr files + `assert_no_work_residue` at end (t-22:110-111).

### F6 — Help-matrix extension: exact unit-test contract to replicate in UAT

`TestCreateHelpListsCustomImageFlagAndNames` (help_test.go:60-79) asserts `create --help` output contains `--custom-image` AND the exact joined names `strings.Join(create.CustomImageNames(), ", ")` — the joined-string assertion exists to prevent substring-vacuous passes (IN-03). `TestCreateValidatesCustomImageBeforeHostConstruction` (mutation_lock_test.go:248-276) proves validation precedes host construction and writes nothing under HOME. `TestCreateCustomImageErrorWinsOverNameError` (mutation_lock_test.go:285-299) pins D-57 ordering. The UAT t-32 scenario must replicate the *user-facing* surface of these three under `docker dcontext create --help` / `docker dcontext create --custom-image bogus demo` with **no `need_daemon`** — the no-daemon property (HLP-06) is already unit-proven; t-32 asserts the shipped surface. Warning: do NOT assert on warning presence in t-31 (D-59) — warning-present/absent is deterministically covered by the Phase 12 unit tests [VERIFIED: internal/create/create_test.go:339,356,515].

### F7 — Docs inventory: exact edit anchors

| Doc | Custom-image additions needed | Anchor (file:line) |
|-----|-------------------------------|--------------------|
| GETTING-STARTED.md | New "Custom images" subsection after first-environment create description: `--custom-image` usage, both names, digest/version semantics, warning non-blocking note; Common setup issues entry for unknown-name error | after line 58 (`create` paragraph), setup-issues list lines 153-168 |
| CONFIGURATION.md | env.json table: add `Image` row; "Docker image selection": custom path (map pinned 1.0.3, post-pull RepoDigests digest, fail-closed, warning semantics); CLI flags table: `create` row gains `--custom-image` | env.json table lines 47-56; image-selection section lines 76-90; flags table line 171 (verbatim `\| \`dcontext create <name>\` \| none beyond the persistent flag — port is auto-allocated (D-21), image tag auto-resolved \|`) |
| TESTING.md | Runner steps: insert PRE-FLIGHT before scenario loop; skip status + reason + non-zero exit; owned-marker residue policy (UAT_CLEANUP_TRACE); scenario count 30→33 and t-31/t-32/t-33 entries; help acceptance note | runner steps lines 37-42; coverage list line 56 ("The 30 scenarios in `scripts/uat/` cover:") and 58-64; writing-new-tests lines 99-103 |
| ARCHITECTURE.md | env.json field list: add `image` (lines 53-59); create pipeline steps 3/6/11 custom branch (lines 117-155); import section: imageReference verbatim + legacy fallback (lines 212-230); abstractions table `create.RunOptions` (line 283) | cited lines |
| PROJECT.md | **Stale `:latest` at line 37** ([VERIFIED: .planning/PROJECT.md:37] verbatim: ``dind-official-full` → `ghcr.io/manprint/dind-official-full:latest`; `dind-official-full-minimal` → `ghcr.io/manprint/dind-official-full-minimal:latest``) → `:1.0.3`; milestone status lines 31, 82-84 ("Current Milestone: v1.3 custom-image (planning)" → shipped); target features lines 36-40 → checked | cited lines |
| README.md | Mentions create (lines 33, 58) → add one `--custom-image` line in Usage/Lifecycle after `create demo` bullet | lines 56-59 |
| DEVELOPMENT.md | Not in D-61 scope; optional count/pre-flight mention (lines 92-99) | — |

`grep -rn ":latest"` confirms the only **stale shipped-surface** ref is PROJECT.md:37 (other hits are decision records in `.planning/REQUIREMENTS.md:19`, `ROADMAP.md:31`, phase-11 artifacts — historical, leave untouched).

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| UAT scenario certification (create/help/roundtrip) | scripts/uat (test suite) | — | Phase 13 is certification-only; the product surface lives in cmd/dcontext + internal/* (Phases 11-12, already shipped) |
| Pre-flight ghcr reachability + skip recording | scripts/uat/run.sh | — | D-60 places the probe in run.sh before the scenario loop; scenarios consume the decision |
| Residue/clean-host enforcement | scripts/uat/lib.sh (EXIT traps) + run.sh (leak checks) | — | `register_owned_fixture`/`cleanup_owned_fixture`/`cleanup_marker` already own this; t-31/t-33 register before create |
| Docs accuracy (D-61) | docs/ + .planning/ | — | No code tier involved; edits only |

## Existing Patterns

### P1 — Harness helpers (scripts/uat/lib.sh)

- `need_daemon`/`need_jq`/`need_curl`/`need_cmd` guards fail-fast with the scenario ID (lib.sh:33-43) ([VERIFIED: scripts/uat/lib.sh:33-43]). **t-32 must call none of `need_daemon`** — HLP-06 no-daemon help; `need_curl` irrelevant there.
- `assert_eq`/`assert_contains`/`assert_not_contains`/`assert_json` (lib.sh:28-31); `assert_work_only` (lib.sh:49-57) — every archive/fixture path must stay under WORK; `assert_no_work_residue` (lib.sh:61-74) rejects `*.tar.zst`/`*.tmp`/spool/import-stage/import-backup/helper residue.
- `root_clean` (lib.sh:95-105) removes root-owned dind paths via an alpine helper — needed at the end of t-31/t-33 when the EXIT trap tears down dind-written data (t-22:110 pattern removes container+context first, then lets the trap handle the env dir).
- `register_owned_fixture` (lib.sh:114-147) refuses already-existing names — a scenario that re-runs must `docker rm -f` before re-registering (TESTING.md:102). `own_env` (lib.sh:156-162) registers container+context+root_data for one env name — call **before** `create`.
- `cleanup_marker` (lib.sh:170-173) appends to `$UAT_CLEANUP_TRACE` when set; `cleanup_owned_fixture` (lib.sh:175-203) writes `container`/`context`/`root-data`/`generic-work` markers then reclaims. **This IS the owned-marker residue-policy mechanism** — D-61/CIM-19 asks to document it, not build it.

### P2 — Runner mechanics (scripts/uat/run.sh)

Loop at run.sh:32-44 (pass/fail only); leak checks at 48-71; RESULTS.json writer at 73-82; exit `[ "${failed}" -eq 0 ]` at 85. Pre-flight insertion point: between the PRE_CONTAINERS warning (run.sh:30) and the `for` loop (run.sh:32). One design constraint: run.sh must decide *recording* (D-60: "recorded as status skip"), but the *decision* can flow via env var: `export UAT_GHCR_REACHABLE=0|1`; scenario checks and `exit 77`; run.sh maps 77 → skip entry + `skipped` counter. This keeps run.sh agnostic of scenario internals and keeps the skip reason fixed ("ghcr unreachable", per D-60).

### P3 — Create-assertion precedent (t-09) and mutation-free rejection precedent (t-10)

t-09 asserts env.json fields + container properties + TLS reachability + no vfs warning (t-09:17-45). t-10 asserts error text + no env dir + container/context set unchanged (baseline diff, t-10:17-46) — the exact pattern t-32's unknown-name check should mirror for "nothing was created".

### P4 — Roundtrip precedent (t-22) — see F5.

### P5 — Help tests (help_test.go, mutation_lock_test.go) — see F6.

### P6-P8 — Docs anchors — see F7.

## Integration Points

### IP1 — run.sh PRE-FLIGHT (new, before run.sh:32)

Live-verified recipe (executed against ghcr this session, HTTP 200, OCI index):
```bash
# scripts/uat/run.sh — before the t-*.sh loop
ghcr_reachable() { # ref like ghcr.io/manprint/dind-official-full:1.0.3
  local ref="$1" token
  token="$(curl -fsS --max-time 10 "https://ghcr.io/token?scope=repository:${ref#ghcr.io/}:pull&service=ghcr.io" 2>/dev/null | jq -r .token 2>/dev/null)" || return 1
  [ -n "${token}" ] || return 1
  curl -fsSI --max-time 10 -H "Authorization: Bearer ${token}" \
    -H "Accept: application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json" \
    "https://ghcr.io/v2/${ref#ghcr.io/}/manifests/${ref##*:}" >/dev/null 2>&1
}
```
Probe **both** curated refs (the map is the source of truth — refs pinned `1.0.3`; custom.go:17-20). Set `UAT_GHCR_REACHABLE=0` on any failure. No `|| true`, no fallback (D-60: never auto-bypassed). The probe is a manifest HEAD — it **never pulls**, so CIM-19's one-pull-per-variant holds (t-31 pulls once per variant; t-33's import pull is a local no-op when the image is cached; pre-flight adds zero pulls).

### IP2 — Skip recording in run.sh

```bash
if bash "${script}"; then
  passed=$((passed + 1)); results+=("{\"name\":\"${name}\",\"status\":\"pass\"}")
else
  rc=$?
  if [ "${rc}" -eq 77 ]; then
    skipped=$((skipped + 1)); results+=("{\"name\":\"${name}\",\"status\":\"skip\",\"reason\":\"ghcr unreachable\"}")
    printf '%s\n' "--- SKIP ${name}: ghcr unreachable (pre-flight) ---"
  else
    failed=$((failed + 1)); results+=("{\"name\":\"${name}\",\"status\":\"fail\"}")
  fi
fi
```
`total` includes skipped entries (they appear in `tests[]`); final exit: `[ "${failed}" -eq 0 ] && [ "${skipped}" -eq 0 ]` (D-60 non-zero on skip). RESULTS.json gains a `skipped` counter field (additive; existing `{total,passed,failed,tests,timestamp}` shape preserved).

### IP3 — t-31-custom-image-create.sh (draft contract)

- Source lib.sh; `ID=t-31-custom-image-create`; `need_daemon` + `need_jq`; early `exit 77` if `UAT_GHCR_REACHABLE != 1`.
- Loop both names from `docker dcontext create --help`-derived expectations — but better: hardcode the two curated names (the map is compile-time constant; the help test already pins the joined list, so the UAT list is cross-checked against `create --help` output containing both).
- Per name: env name `uat-cim-<variant>`; `own_env` BEFORE create; create with `--custom-image`; assert exit 0, env.json `{status:"running", image:<full ref>, digest|startswith("sha256:"), version non-empty}`; `.version` == `docker --context dcontext-<env> version --format '{{.Server.Version}}'`; container running/privileged/host-network (t-09:29-31 pattern); capture stderr to `"${WORK}"` and assert create succeeded regardless of warning content (D-59 — no assertion on warning presence; optionally `assert_not_contains` nothing). Stop→start: `deactivate` → `jq .status` == `stopped`; `activate` → `running`.
- Cleanup: `remove --force` per env (or rely on EXIT trap); `rm` stderr captures; `assert_no_work_residue`.

### IP4 — t-32-help-matrix.sh (draft contract)

- Source lib.sh; `ID=t-32-help-matrix`; **no** `need_daemon`; no `UAT_GHCR_REACHABLE` gate (network-free).
- Assert `docker dcontext create --help` (exit 0) stdout+stderr contains `--custom-image` and the exact joined string `dind-official-full, dind-official-full-minimal` (help_test.go:74-78 contract, IN-03 anti-substring).
- Unknown-name: `docker dcontext create --custom-image bogus demo` → non-zero exit; stderr contains `invalid custom image` and both names (custom.go:51 format); mutation-free baseline diff: no env dir under `${HOME}/.dcontext/environments`, `dcontext-*` container/context sets unchanged (t-10:17-46 pattern).
- Both-invalid ordering (mutation_lock_test.go:285-299): `--custom-image bogus UPPER_invalid` → error mentions `invalid custom image` (D-57).

### IP5 — t-33-custom-image-roundtrip.sh (draft contract)

- Slim t-22 delta: source lib.sh; `need_daemon`+`need_jq`+`need_cmd tar`+`need_cmd zstd`; `exit 77` if `UAT_GHCR_REACHABLE != 1`.
- create (custom, one variant) → deactivate → capture `image`+`digest` from env.json → export (t-22:58-63 pattern) → archive env.json `.image`/`.digest` equality (t-22:71-72 pattern) → remove --force → import (t-22:75) → assert env.json `.image`/`.digest` unchanged (t-22:106 pattern), container `Config.Image` == ghcr ref (t-22:96-100 pattern) → remove → `unregister_owned_fixture`; `rm` archive + stderr files; `assert_no_work_residue` (t-22:110-111 pattern).
- No root-owned/xattr/ACL fixtures (t-22:27-51) — t-22 owns that fidelity; t-33 owns identity+digest (CIM-13).

### IP6 — Docs edits

Per F7 table; PROJECT.md:37 `:latest`→`:1.0.3` is the only stale-ref fix; TESTING.md:56 count 30→33; CONFIGURATION.md env.json table + image-selection section + flags row; ARCHITECTURE.md env fields + create-pipeline custom branch + import substitution; GETTING-STARTED.md custom-image subsection; README.md one-line mention at the create bullet (README.md:58).

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Fixture cleanup / residue accounting | Custom per-scenario teardown logic | `own_env`/`register_owned_fixture`/`cleanup_owned_fixture` (lib.sh:114-203) | EXIT trap already reclaims containers/contexts/root-owned data even on failed assertions; per-scenario cleanup is what leaks (Pitfall: mid-scenario failure) |
| Skip signaling | New protocol/exit codes | Standard exit 77 (already named in TESTING.md:48) | Runner maps 77 → skip; convention documented; no novel machinery |
| ghcr reachability | `docker pull` dry-run or `docker manifest inspect` | curl anonymous-token + manifest HEAD | Pull violates one-pull-per-variant; `docker manifest inspect` needs daemon/experimental; curl is side-effect-free and was live-verified 200 |
| Roundtrip fidelity | Re-asserting xattr/hardlink/metadata in t-33 | t-22 already covers it; t-33 asserts only identity+digest | Duplication costs runtime; coverage already exists |
| Owned-marker residue policy | New audit file format | Existing `UAT_CLEANUP_TRACE`/`cleanup_marker` (lib.sh:170-173) | Mechanism ships; D-61 only asks to document it |

**Key insight:** every primitive Phase 13 needs already exists in the harness. The phase is wiring three scenarios + one probe + docs onto shipped mechanics — any plan that invents new harness machinery is overbuilding.

## Environment

| Dependency | Required By | Available | Version | Fallback |
|------------|------------|-----------|---------|----------|
| Docker daemon (host) | t-31, t-33, need_daemon | ✓ | 29.7.2 (probed this session) | — |
| jq | env.json/help assertions | ✓ | present | — |
| curl | pre-flight probe, need_curl | ✓ | present | — |
| zstd / tar | t-33 archive checks | ✓ | present | — |
| python3 | (t-22 mount comparator only — not needed by t-33) | ✓ | present | — |
| getfattr/setfattr/getfacl/setfacl | t-22 metadata fixtures (not t-33) | ✓ | present | — |
| ghcr.io reachability | t-31/t-33 (pre-flight) | ✓ (live-verified 200 for `manprint/dind-official-full:1.0.3` manifest HEAD) | — | D-60 skip path: scenarios exit 77, run.sh records skip + non-zero exit |
| make test-e2e / test-all | suite entry | ✓ | Makefile:29,33 | — |

**Missing with no fallback:** none.
**Missing with fallback:** ghcr reachability — D-60 defines the fallback (skip + non-zero exit); non-custom scenarios unaffected.

## Open Questions

1. **Pre-flight probe method — (RESOLVED).** Chose curl anonymous-token + manifest HEAD (IP1), live-verified 200 against ghcr this session. Rejected `docker pull` (violates one-pull-per-variant, CIM-19) and `docker manifest inspect` (daemon/experimental dependency). Within Claude's discretion per CONTEXT.
2. **Skip mechanism — (RESOLVED).** Scenario checks `UAT_GHCR_REACHABLE` and exits 77; run.sh converts 77 → `{"status":"skip","reason":"ghcr unreachable"}` + `skipped` counter + non-zero final exit. Standard convention already cited in TESTING.md:48.
3. **Which scenarios skip on unreachable ghcr — (RESOLVED).** t-31 and t-33 only (they pull custom images). t-32 (help matrix) is network-free and must always run — a skip there would silently drop HLP-06 coverage.
4. **Unknown-name error placement — (RESOLVED).** t-32 per CONTEXT line 9 ("help-matrix extension asserts unknown-name errors … under no-daemon isolated HOME/DOCKER_CONFIG"). CIM-18's coverage then spans t-31 (create+digest+version+lifecycle) + t-32 (unknown-name) — traceability table should cite both.
5. **CIM-18 "warning-present on stderr" wording — (RESOLVED).** Superseded by D-59: UAT captures stderr, asserts non-blocking success only. Unit tests own presence/absence determinism (create_test.go:339,356,515).
6. **t-33 fidelity scope — (RESOLVED).** Identity+digest only (image field, digest, container Config.Image). Metadata/xattr/hardlink fidelity belongs to t-22 and is not duplicated.
7. **Owned-marker residue policy — (RESOLVED).** Document the existing `cleanup_marker`/`UAT_CLEANUP_TRACE` channel (lib.sh:170-173) as the POST-CLEANUP residue audit in TESTING.md + run.sh comments; no new mechanism.
8. **Version-field assertion determinism — (RESOLVED).** Assert `.version` non-empty AND equal to `docker --context dcontext-<env> version --format '{{.Server.Version}}'` (actual env daemon version, CIM-06). Never assert host-pairing equality on the custom path (D-51).
9. **Docs count drift — (RESOLVED).** TESTING.md:56 "The 30 scenarios" → 33; DEVELOPMENT.md has no count. PROJECT.md:37 `:latest` → `:1.0.3` (only stale shipped-surface ref; other `:latest` hits are historical decision records — untouched).

## PITFALLS

### Pitfall 1: Skip masquerading as pass
**What goes wrong:** A skipped custom scenario recorded as `"status":"pass"` (or omitted) makes CI green while zero custom-image coverage ran — exactly what D-60/CIM-19 forbid.
**Why:** run.sh:39 only knows pass/fail; adding skip recording is a new branch.
**How to avoid:** exit-77 contract; run.sh maps 77 → skip entry in `tests[]`, increments `skipped`, and final exit is `failed -eq 0 && skipped -eq 0` — a SKIP reds the run.
**Warning signs:** RESULTS.json shows fewer entries than scenario files; `skipped` counter missing.

### Pitfall 2: Pre-flight pulls → double pull
**What goes wrong:** `docker pull` as the probe downloads the image, then t-31 pulls again — violates CIM-19 one-pull-per-variant and can fail on slow networks.
**How to avoid:** manifest HEAD via curl (IP1); probe verified 200 with zero pull side-effect this session.
**Warning signs:** probe taking minutes; pull progress in pre-flight output.

### Pitfall 3: t-32 calling `need_daemon`
**What goes wrong:** HLP-06's whole point is help/unknown-name without a daemon; a `need_daemon` guard makes t-32 fail on daemon-less hosts and contradict the unit-tested contract.
**How to avoid:** t-32 sources lib.sh only; no `need_*` beyond nothing (jq optional). Do not gate on `UAT_GHCR_REACHABLE`.
**Warning signs:** t-32 fails "required host Docker daemon is unreachable".

### Pitfall 4: `:latest` creeping back into docs
**What goes wrong:** PROJECT.md:37 currently ships stale `:latest` refs; a docs sweep that forgets it (or re-introduces it in GETTING-STARTED examples) undermines the CIM-08 digest-pin policy.
**How to avoid:** fix PROJECT.md:37 to `:1.0.3`; docs examples must copy the pinned refs from the map (custom.go:17-20).
**Warning signs:** `grep -rn ":latest" docs/ .planning/PROJECT.md` hits shipped-surface text.

### Pitfall 5: Asserting warning presence in t-31
**What goes wrong:** Host-vs-custom version match is unknowable against a live daemon (D-51); asserting presence is flaky by construction.
**How to avoid:** D-59: assert create succeeds with stderr captured; never assert warning presence/absence. Determinism lives in Phase 12 unit tests.
**Warning signs:** t-31 intermittently red on different host versions.

### Pitfall 6: `own_env` after create / missing registration
**What goes wrong:** A mid-scenario assertion failure leaks the daemon-side container onto the host, wedging later runs on name collision (lib.sh:149-154 rationale).
**How to avoid:** `own_env "${ENV}"` before each `create` in t-31/t-33 (t-22:20 pattern). Re-run scenarios must `docker rm -f` the fixture name before re-registering (registration refuses existing names, lib.sh:125).
**Warning signs:** `host-container-leak` fires on reruns; registration `FAIL owned-fixture: container already exists`.

### Pitfall 7: Substring-vacuous help assertion
**What goes wrong:** Asserting only `dind-official-full` passes even if the flag or the second name vanished (IN-03).
**How to avoid:** assert the exact joined string `dind-official-full, dind-official-full-minimal` and `--custom-image` (help_test.go:74-78 contract).
**Warning signs:** help shows one name only; UAT still green.

### Pitfall 8: RESULTS.json schema break
**What goes wrong:** CI consumers parse `{total,passed,failed,tests}`; replacing entries or renaming fields breaks the gate.
**How to avoid:** additive only: keep the existing fields, add `skipped` and the per-test `reason` key inside skip entries.
**Warning signs:** schema-validating consumer fails after the change.

### Pitfall 9: t-33 duplicating t-22 fixtures
**What goes wrong:** Copying the root-owned/xattr/ACL fixture block into t-33 doubles runtime for coverage t-22 already provides.
**How to avoid:** t-33 = identity + digest delta (F5). Archive integrity via `zstd -t` + listing (t-22:65-67) is enough.
**Warning signs:** t-33 runtime close to t-22's.

## Security Domain

`security_enforcement: true` in `.planning/config.json` (ASVS level 1, block on high). Phase 13 adds no product code and no new attack surface.

### Applicable ASVS Categories

| ASVS Category | Applies | Standard Control |
|---------------|---------|-----------------|
| V2 Authentication | no | — (no auth surface in UAT/docs) |
| V3 Session Management | no | — |
| V4 Access Control | no | — (host-clean discipline is the equivalent: leak checks run.sh:48-71) |
| V5 Input Validation | no (new) | Validation already shipped (custom.go:47-52, create.go:142-149); UAT asserts the user-visible behavior only |
| V6 Cryptography | no | Digest capture is verification, not crypto: sha256 manifest digests (create.go:396-402), registry over HTTPS |

### Known Threat Patterns

| Pattern | STRIDE | Standard Mitigation |
|---------|--------|---------------------|
| Registry MITM during pre-flight | Tampering | Probe is HTTPS-only; the probe result only gates a SKIP — the actual pull (t-31/t-33) uses the daemon's normal TLS verification; no image content is trusted from the probe |
| Credential leak in probe | Information Disclosure | Anonymous token flow only; no credentials stored or exported; probe output discarded |
| Host pollution from UAT | Tampering | `register_owned_fixture` EXIT-trap cleanup (lib.sh:175-203) + `host-container-leak`/`work-root-leak` diff checks (run.sh:48-71) |

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|-------|---------|---------------|
| A1 | `jq -r .token` is the right anonymous-token extraction for the ghcr token endpoint | Integration Points IP1 | Live-verified this session against `manprint/dind-official-full` — HTTP 200, token issued, manifest HEAD 200. Low residual risk (endpoint contract stable) |
| A2 | The daemon treats a pull of an already-present pinned image as a no-op, so t-33's import after t-31 does not count as a second "pull per variant" | Key Findings F5, PITFALLS 2 | If the registry enforces re-validation on pull even when cached, one-pull-per-variant wording may need loosening — same semantics as the existing default path (t-09 already relies on cache behavior across scenarios) |
| A3 | Exit code 77 in a scenario propagates intact through `bash "${script}"` (run.sh:37) | Integration Points IP2 | `bash` returns the script's exit status verbatim when no trap overrides it; lib.sh's EXIT trap runs `exit "${rc}"` preserving the code (lib.sh:197,202) — verified by inspection |
| A4 | `docker dcontext create --help` works with no reachable daemon in a UAT run | Existing Patterns P6, PITFALLS 3 | Unit-proven at the cobra level (help_test.go:60-79, TestHelpDoesNotInitializeLogger); the Docker CLI plugin wrapper adds no daemon dependency for `--help` — matches t-02 (zero-env list, "no daemon contact") precedent |

## Sources

### Primary (HIGH confidence — all read this session)
- [VERIFIED: scripts/uat/run.sh:1-85] — loop, leak checks, RESULTS.json writer, exit condition
- [VERIFIED: scripts/uat/lib.sh:1-205] — WORK/HOME isolation, traps, need_*, assert_*, register_owned_fixture, own_env, cleanup_marker, cleanup_owned_fixture
- [VERIFIED: scripts/uat/t-09-create-basic.sh:1-52] and t-10 (1-48), t-22 (1-112) — scenario conventions and assertion precedents
- [VERIFIED: internal/create/custom.go:17-52] — map, names, validation error format
- [VERIFIED: internal/create/create.go:142-403] — custom branch, digest capture, warning flow, success line
- [VERIFIED: internal/lifecycle/import.go:579-646] — preflightImage, verifyImageState, imageReference
- [VERIFIED: internal/registry/env.go:48-50] — Image field (omitempty, custom-path only)
- [VERIFIED: cmd/dcontext/create.go:53-93] — flag, validation order, map-sourced usage
- [VERIFIED: cmd/dcontext/help_test.go:60-79], mutation_lock_test.go:248-299 — help/validation unit contracts
- [VERIFIED: internal/create/create_test.go:339,356,515] — Phase 12 warning unit tests (D-59 determinism)
- [VERIFIED: docs/*.md, README.md:1-120, .planning/PROJECT.md:1-119] — docs inventory and anchors
- Live probe this session: ghcr anonymous-token + manifest HEAD for `ghcr.io/manprint/dind-official-full:1.0.3` → HTTP 200, `application/vnd.oci.image.index.v1+json`, `docker-content-digest: sha256:155f7ceb…`

### Secondary / Tertiary
None — all claims verified against the repo or live registry this session. No external packages researched (phase installs none).

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH — no new deps; harness tools all present and probed
- Architecture: HIGH — every integration point mapped to existing verified code
- Pitfalls: HIGH — derived from harness invariants read this session (D-59/D-60 texts, lib.sh trap ordering, RESULTS.json shape)

**Research date:** 2026-08-17
**Valid until:** 2026-09-16 (harness + pinned refs are stable; map contents are compile-time constants)