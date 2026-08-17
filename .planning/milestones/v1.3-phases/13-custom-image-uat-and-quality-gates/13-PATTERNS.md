# Phase 13: Custom-Image UAT and Quality Gates — Pattern Map

**Mapped:** 2026-08-17
**Files analyzed:** 12 (3 new scenarios, 2 modified harness files, 7 doc edits)
**Analogs found:** 12 / 12

## File Classification

| New/Modified File | Role | Data Flow | Closest Analog | Match Quality |
|-------------------|------|-----------|----------------|---------------|
| `scripts/uat/t-31-custom-image-create.sh` (new) | test scenario | CRUD (create + inspect) | `scripts/uat/t-09-create-basic.sh` | exact (same role, same flow) |
| `scripts/uat/t-32-help-matrix.sh` (new) | test scenario | request-response (no daemon) | `cmd/dcontext/help_test.go` + `cmd/dcontext/mutation_lock_test.go` + `scripts/uat/t-10-create-invalid-name.sh` | exact (unit contract + UAT baseline-diff) |
| `scripts/uat/t-33-custom-image-roundtrip.sh` (new) | test scenario | file-I/O (export→import) | `scripts/uat/t-22-export-import-roundtrip.sh` | exact (slim delta) |
| `scripts/uat/run.sh` (modified) | harness runner | batch (scenario loop) | itself (additive edits) + `scripts/uat/lib.sh` leak-check convention | exact |
| `scripts/uat/lib.sh` (modified, optional) | harness helper | utility | itself (additive helper, optional) | exact |
| `docs/GETTING-STARTED.md` (modified) | docs | — | own section structure (First environment ¶58, Common setup issues ¶153-168) | exact |
| `docs/CONFIGURATION.md` (modified) | docs | — | own env.json table (47-56), image-selection (76-90), flags table (167-175) | exact |
| `docs/TESTING.md` (modified) | docs | — | own runner-steps list (37-42), coverage list (56-64), writing-new-tests (99-103) | exact |
| `docs/ARCHITECTURE.md` (modified) | docs | — | own env.json field list (53-59), create pipeline (117-155), import (212-230), abstractions table (283) | exact |
| `.planning/PROJECT.md` (modified) | docs | — | own Target features (36-40), Current Milestone (31, 82-84) | exact |
| `README.md` (modified) | docs | — | own Usage/Lifecycle code block (56-74) | exact |

## Pattern Assignments

### `scripts/uat/t-31-custom-image-create.sh` (test scenario, CRUD)

**Analog:** `scripts/uat/t-09-create-basic.sh` (52 lines, read in full)

**Structural mapping — mirrors t-09:**

| t-09 element | t-31 usage |
|---|---|
| header comment block (t-09:1-6) | same, documenting D-59 non-blocking warning contract |
| `source .../lib.sh` (t-09:7) | identical |
| `ID=...` + `need_daemon` + `need_jq` (t-09:8-10) | `ID=t-31-custom-image-create`; SAME guards + NEW early `exit 77` if `UAT_GHCR_REACHABLE != 1` (D-60 gate) |
| `ENV`/`CN`/`ENV_DIR` vars + `own_env` BEFORE create (t-09:12-15) | per-variant env name `uat-cim-<variant>`; `own_env` before EVERY create (Pitfall 6) |
| create + `rc=$?` + `assert_eq rc 0` (t-09:17-19) | same; capture stderr to `"${WORK}"` file, DO NOT assert warning presence (D-59; Pitfall 5) |
| env.json asserts: status/port/digest/version (t-09:21-26) | status `running`; **`.image` == full pinned ref exact**; `.digest | startswith("sha256:")`; `.version` non-empty |
| container inspect running/privileged/host-network (t-09:29-31) | same |
| context TLS reachability (t-09:38-40) | keep `docker --context ${CN} version --format '{{.Server.Version}}'` and assert == `.version` (CIM-06); **DROP host-version pairing assert** (t-09:41-42) — D-51 unknowable on custom path |
| self-clean rm container/context + `root_clean` (t-09:49-51) | same, `remove --force` per env or rely on EXIT trap; `rm` stderr captures; `assert_no_work_residue` |
| `pass "${ID}"` (t-09:52) | same |

**What's NEW in t-31 (no t-09 analog):**
- **Loop both curated names** — hardcode `dind-official-full` / `dind-official-full-minimal` (compile-time map constant, custom.go:17-20); cross-check both appear in `create --help` output (help_test.go:74-79 contract).
- **`--custom-image` flag** on create invocation.
- **stop→start lifecycle**: `docker dcontext deactivate ${ENV}` → `jq .status` == `stopped`; `docker dcontext activate ${ENV}` → `running` (deactivate precedent t-22:23).
- **stderr captured but warning presence never asserted** (D-59).

**Key implementation details (source excerpts):**

Env.json assert block to copy from t-09:23-26 (line 25 = digest sha256 pattern):
```bash
assert_eq "$(jq -r .status "${ej}")" "running" "${ID} env.json status"
jq -e '.digest | startswith("sha256:")' "${ej}" >/dev/null || fail "${ID}" "env.json digest missing sha256 prefix"
[ -n "$(jq -r .version "${ej}")" ] || fail "${ID}" "env.json version empty"
```
NEW: `assert_eq "$(jq -r .image "${ej}")" "ghcr.io/manprint/dind-official-full:1.0.3" "${ID} env.json image"` (refs from `internal/create/custom.go:17-20`; never write `:latest` — Pitfall 4).

Container inspect block to copy from t-09:29-31:
```bash
assert_eq "$(docker inspect "${CN}" --format '{{.State.Running}}')" "true" "${ID} container running"
assert_eq "$(docker inspect "${CN}" --format '{{.HostConfig.Privileged}}')" "true" "${ID} container privileged"
assert_eq "$(docker inspect "${CN}" --format '{{.HostConfig.NetworkMode}}')" "host" "${ID} container host network"
```

Skip gate (NEW, D-60; exit-77 convention per TESTING.md:48):
```bash
[ "${UAT_GHCR_REACHABLE:-0}" = "1" ] || exit 77
```
Place immediately after `need_*` guards, before any fixture work. `cleanup_owned_fixture` EXIT trap preserves rc (lib.sh:197,202: `exit "${rc}"`) so 77 propagates intact through `bash "${script}"` (A3).

---

### `scripts/uat/t-32-help-matrix.sh` (test scenario, request-response, NO daemon)

**Analogs:** `cmd/dcontext/help_test.go:60-79` (help contract), `cmd/dcontext/mutation_lock_test.go:248-299` (validation contract), `scripts/uat/t-10-create-invalid-name.sh` (UAT baseline-diff mutation-free), `scripts/uat/t-02-zero-env-list.sh` (no-daemon scenario precedent)

**Structural mapping:**

| Source | Contract to replicate in UAT |
|---|---|
| help_test.go:60-79 `TestCreateHelpListsCustomImageFlagAndNames` | `create --help` exit 0; stdout+stderr contains `--custom-image` AND exact joined string `dind-official-full, dind-official-full-minimal` (IN-03 anti-substring; Pitfall 7) |
| mutation_lock_test.go:248-276 `TestCreateValidatesCustomImageBeforeHostConstruction` | `--custom-image bogus demo` → non-zero, stderr contains `invalid custom image` + both names (custom.go:51 format); nothing written under `${HOME}/.dcontext/environments` |
| mutation_lock_test.go:285-299 `TestCreateCustomImageErrorWinsOverNameError` | `--custom-image bogus UPPER_invalid` → error mentions `invalid custom image` (D-57 ordering) |
| t-10:14-18, 40-41 (baseline diff) | container/context sets unchanged by failed creates |
| t-02:1-8 (no-daemon) | **NO `need_daemon`** — HLP-06; only `need_jq` optional; NO `UAT_GHCR_REACHABLE` gate (network-free; Open Question 3) |

**Key implementation details:**

`--help` invocation, from t-02:5-8 pattern (daemon-free):
```bash
out="$(docker dcontext create --help 2>&1)"
rc=$?
assert_eq "${rc}" "0" "${ID} help exit code"
assert_contains "${out}" "--custom-image" "${ID} help lists flag"
assert_contains "${out}" "dind-official-full, dind-official-full-minimal" "${ID} help lists joined names"
```

Unknown-name error, from custom.go:47-52 (verbatim format `invalid custom image %q: must be one of [%s]`):
```bash
out="$(docker dcontext create --custom-image bogus demo 2>&1)"
rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "unknown custom image must exit non-zero"
assert_contains "${out}" "invalid custom image" "${ID} unknown name error"
assert_contains "${out}" "dind-official-full" "${ID} error lists name 1"
assert_contains "${out}" "dind-official-full-minimal" "${ID} error lists name 2"
```

Mutation-free baseline diff, from t-10:14-18 + 40-41 + 45-46:
```bash
dcontext_containers() { docker ps -a --filter name=dcontext- --format '{{.Names}}' | sort; }
dcontext_contexts() { docker context ls --format '{{.Name}}' | grep '^dcontext-' | sort || true; }
BASE_CONTAINERS="$(dcontext_containers)"; BASE_CONTEXTS="$(dcontext_contexts)"
# ... after each failed create:
assert_eq "$(dcontext_containers)" "${BASE_CONTAINERS}" "${ID} container set unchanged"
assert_eq "$(dcontext_contexts)" "${BASE_CONTEXTS}" "${ID} context set unchanged"
[ ! -e "${HOME}/.dcontext/environments/demo" ] || fail "${ID}" "env dir created for unknown image"
```

Note: t-10:12 calls `need_daemon` — t-32 must NOT (Pitfall 3). The baseline diff still works daemon-less: `docker ps`/`docker context ls` read-only.

---

### `scripts/uat/t-33-custom-image-roundtrip.sh` (test scenario, file-I/O)

**Analog:** `scripts/uat/t-22-export-import-roundtrip.sh` (112 lines, read in full) — **slim delta**

**Structural mapping — what t-33 mirrors from t-22:**

| t-22 element | t-33 usage |
|---|---|
| header + source lib.sh + ID + guards (t-22:2-8) | `need_daemon`+`need_jq`+`need_cmd tar`+`need_cmd zstd`; NO getfattr/setfattr/getfacl/setfacl (Pitfall 9); NEW `exit 77` if `UAT_GHCR_REACHABLE != 1` |
| `register_owned_fixture container/context/root_data` (t-22:20) | same (or `own_env`) BEFORE create (Pitfall 6) |
| create → deactivate (t-22:22-23) | create with `--custom-image <one variant>` → deactivate |
| capture `image_digest` (t-22:52) + `original_image` via `{{.Config.Image}}` (t-22:53) | ALSO capture `.image` from env.json (NEW — the custom delta) |
| export to WORK + archive locate + `assert_work_only` + basename check + zstd -t + listing (t-22:58-69) | same; keep `zstd -t` + env.json-in-archive listing only |
| archive env.json digest equality (t-22:71-72) | `.image` AND `.digest` equality live↔archive |
| remove --force → import (t-22:74-75) | same; import's imageReference honors `env.Image` verbatim (import.go:641-646) — the ref IS the ghcr pinned ref |
| post-import container inspect (t-22:96-100) | `Config.Image` == ghcr ref; privileged/network optional (t-22:101-102 pattern); skip mount comparator (python3, t-22:103) |
| imported digest re-check (t-22:106) | same, PLUS `.image` unchanged |
| cleanup: remove → `unregister_owned_fixture` → rm archive/stderr → `assert_no_work_residue` (t-22:108-111) | same |

**What t-33 DROPS from t-22 (belongs to t-22, Pitfall 9):**
- root-owned/xattr/ACL/hardlink/symlink fixtures (t-22:27-51)
- mount-source/destination comparator (t-22:103-105)
- chmod-0777 inspectability dance (t-22:80)

**Key implementation details:**

Archive env.json extraction pattern (t-22:71-72), extended:
```bash
archive_env_digest="$(tar --use-compress-program=zstd -xOf "${ARCHIVE}" "${ENV}/env.json" | jq -r .digest)"
archive_env_image="$(tar --use-compress-program=zstd -xOf "${ARCHIVE}" "${ENV}/env.json" | jq -r .image)"
assert_eq "${archive_env_digest}" "${image_digest}" "${ID} image digest metadata"
assert_eq "${archive_env_image}" "${image_ref}" "${ID} image ref metadata"
```

Post-import identity asserts (t-22:100, 106 pattern + NEW image):
```bash
imported_image="$(docker_default inspect "${CN}" --format '{{.Config.Image}}')"
assert_eq "${imported_image}" "${original_image}" "${ID} container image"
assert_eq "$(jq -r .digest "${ENV_DIR}/env.json")" "${image_digest}" "${ID} imported image digest"
assert_eq "$(jq -r .image "${ENV_DIR}/env.json")" "${image_ref}" "${ID} imported image ref"
```

Import/export invoke via `docker --context default dcontext ...` (t-22:59, 75 pattern).

---

### `scripts/uat/run.sh` (harness runner, batch) — PRE-FLIGHT + skip recording

**Analog:** itself (additive edits only; keep schema backward-compatible — Pitfall 8). Related prior art: phase-04 strict runner (milestones/v1.0-phases/04-export-import-locking/04-04-PLAN.md:136 — "runner currently records exit 77 as skip... strict runner rejects skip"); TESTING.md:48 documents exit-77 as the convention the runner "does not reject". **Phase 13 must NOT re-apply phase-04's strictness to required scenarios** — skip applies ONLY to t-31/t-33 (custom, ghcr-gated); t-01..t-30 remain required-pass, and a skip still reds the run (D-60).

**Edit points (existing run.sh, read in full):**

1. **PRE-FLIGHT probe** — insert between PRE_CONTAINERS warning (run.sh:25-30) and scenario loop (run.sh:32). Sets `export UAT_GHCR_REACHABLE=0|1`. Recipe (live-verified this session, research IP1):
```bash
ghcr_reachable() { # ref like ghcr.io/manprint/dind-official-full:1.0.3
  local ref="$1" token
  token="$(curl -fsS --max-time 10 "https://ghcr.io/token?scope=repository:${ref#ghcr.io/}:pull&service=ghcr.io" 2>/dev/null | jq -r .token 2>/dev/null)" || return 1
  [ -n "${token}" ] || return 1
  curl -fsSI --max-time 10 -H "Authorization: Bearer ${token}" \
    -H "Accept: application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json" \
    "https://ghcr.io/v2/${ref#ghcr.io/}/manifests/${ref##*:}" >/dev/null 2>&1
}
```
Probe BOTH refs from `internal/create/custom.go:17-20`; no `|| true`, no fallback (D-60, Pitfall 2). Manifest HEAD never pulls — one-pull-per-variant holds.

2. **Loop skip branch** — modify run.sh:37-43 else-branch; capture `rc=$?`:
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
Add `skipped=0` to counters (run.sh:10-13).

3. **RESULTS.json writer** — modify run.sh:73-82; ADD `"skipped": %d` field + keep existing `{total,passed,failed,tests,timestamp}` verbatim (additive only, Pitfall 8). `total` includes skipped.

4. **Exit condition** — run.sh:85 `[ "${failed}" -eq 0 ]` → `[ "${failed}" -eq 0 ] && [ "${skipped}" -eq 0 ]` (SKIP reds the run; Pitfall 1).

5. **Leak checks untouched** (run.sh:48-71) — they already count toward totals.

---

### `scripts/uat/lib.sh` (harness helper, utility) — optional additive helper

**Analog:** itself. Only-if-needed: `ghcr_reachable` may live inline in run.sh (research IP1) — lib.sh addition optional (research P1: `need_curl` exists at lib.sh:34 but scenario-level; probe is runner-level). If added, follow helper style: bash function, `local` vars, return-code signaling (lib.sh:33-43 need_* pattern). No changes to `cleanup_marker`/`UAT_CLEANUP_TRACE` (lib.sh:170-173) — owned-marker residue policy documents the EXISTING channel (D-61 wording only, no code).

---

### Docs edits (per-file analogs = own section structure)

| File | Edit anchor (file:line) | Pattern to follow |
|---|---|---|
| `docs/GETTING-STARTED.md` | new "Custom images" subsection after ¶58 (create paragraph); setup-issues list 153-168 | code-block style ¶51-53 (`docker dcontext create --custom-image <name>`); bullet style 155-168; pinned refs `:1.0.3` (Pitfall 4) |
| `docs/CONFIGURATION.md` | env.json table 47-56 (add `Image` row, mirroring `Digest` row style line 56); image-selection 76-90 (custom path paragraph, mirroring tag-chain block 82-84); flags table 171 (`create` row gains `--custom-image`) | table format `\| Field \| JSON key \| Type \| Meaning \|`; `<!-- VERIFY:` comment convention line 90 if needed |
| `docs/TESTING.md` | runner steps 37-42 (insert PRE-FLIGHT as new step 2, renumber); coverage list 56-64 (30→33 + t-31/t-32/t-33 bullets under Create/Export-import, mirroring bullet style 58-64); writing-new-tests 99-103 (skip/exit-77 note); line 48 exit-77 sentence (runner now DOES convert 77 → skip for custom scenarios) | numbered-list style 37-42; dash-bullet coverage style 58-64; `t-XX` backtick naming |
| `docs/ARCHITECTURE.md` | env.json field list 53-59 (add `image`); create pipeline steps 3/6/11 (117-155) custom branch; import section 212-230 (imageReference verbatim + legacy fallback); abstractions table 283 (`create.RunOptions` row) | numbered pipeline style 123-155; prose style 212-230 |
| `.planning/PROJECT.md` | line 37 stale `:latest` → `:1.0.3` (ONLY stale shipped-surface ref; historical `:latest` in REQUIREMENTS.md:19/ROADMAP.md:31 untouched); milestone status 31, 82-84 planning→shipped; target features 36-40 → checked | `- [x]`/`✓` checklist style 15-18 |
| `README.md` | one `--custom-image` line after `create demo` bullet in Usage/Lifecycle (58) | code-block line style 57-58 |

## Shared Patterns

### Scenario skeleton (all three new scenarios)
**Source:** t-09:7-10 / t-22:2-8 / lib.sh conventions
```bash
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-3X-<name>
need_daemon "${ID}"          # t-32: OMIT (HLP-06 no-daemon, Pitfall 3)
need_jq "${ID}"
[ "${UAT_GHCR_REACHABLE:-0}" = "1" ] || exit 77   # t-31/t-33 only; t-32: OMIT
```

### Fixture ownership (t-31, t-33)
**Source:** lib.sh:114-162 — `own_env "${ENV}"` BEFORE create; registration refuses existing names (lib.sh:125); re-runs must `docker rm -f` first (TESTING.md:102). EXIT trap `cleanup_owned_fixture` (lib.sh:175-203) reclaims container/context/root-data and PRESERVES rc — 77 propagates (A3).

### Residue discipline
**Source:** lib.sh:61-74 `assert_no_work_residue`; run.sh:48-71 leak checks. t-31/t-33 end with `rm` of stderr/archive files + `assert_no_work_residue` (t-22:110-111 pattern). Owned-marker channel = `cleanup_marker` → `UAT_CLEANUP_TRACE` (lib.sh:170-173) — document, don't build.

### Error-format surface to assert (product truth)
**Source:** internal/create/custom.go:17-52 — map (17-20), sorted names (33-40), error format (51). Help join = `", "`; error join = `" "`. UAT hardcodes these strings (map is compile-time constant).

### Exit-77 skip convention
**Source:** TESTING.md:48 (existing doc) + phase-04 strict-runner prior art (04-04-PLAN.md:136). Phase 13: 77 → `{"status":"skip","reason":"ghcr unreachable"}` + `skipped` counter + non-zero exit. NOT a general skip license — required scenarios t-01..t-30 stay pass-only.

## No Analog Found

None — every new file maps to an existing analog. Newness is confined to: `--custom-image` flag surface, skip-status recording (additive), and PRE-FLIGHT probe (new but composed of existing curl/jq primitives).

## Metadata

**Analog search scope:** `scripts/uat/*.sh` (35 files), `cmd/dcontext/*_test.go` (7), `internal/create/custom.go`, `internal/lifecycle/import.go`, `docs/*.md`, `README.md`, `.planning/PROJECT.md`, phase-04 strict-runner artifacts
**Files scanned:** ~50
**Pattern extraction date:** 2026-08-17