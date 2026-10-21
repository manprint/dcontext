#!/usr/bin/env bash
# Run all UAT scenarios with per-script isolated HOME/WORK state.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
RESULTS_DIR="${SCRIPT_DIR}/results"
RESULTS_FILE="${RESULTS_DIR}/RESULTS.json"
mkdir -p "${RESULTS_DIR}"

total=0
passed=0
failed=0
skipped=0
results=()

# Host leak accounting. Scenarios run against the developer's real Docker
# daemon, so a container a scenario forgets to remove survives the run and
# collides with the next one — the failure then surfaces in an unrelated
# scenario, hours later. Snapshot the dcontext-* container set up front,
# report anything pre-existing, and diff again at the end so a leak is
# attributed to the run that caused it.
host_dcontext_containers() {
  docker --context default ps -a --filter name=dcontext- --format '{{.Names}}' 2>/dev/null | sort
}

PRE_CONTAINERS="$(host_dcontext_containers)"
if [ -n "${PRE_CONTAINERS}" ]; then
  printf '%s\n' "--- WARNING: pre-existing dcontext-* containers on the host ---"
  printf '%s\n' "${PRE_CONTAINERS}"
  printf '%s\n' "--- scenarios that reuse these names will remove them; remove manually to be sure: docker rm -f <name> ---"
fi

# ghcr_reachable probes one curated image ref via curl anonymous-token +
# manifest HEAD (D-60, CIM-19 one-pull-per-variant). It never `docker pull`s
# and never uses `docker manifest inspect` (daemon/experimental dependency) —
# a manifest HEAD has zero pull side-effect.
ghcr_reachable() { # ref like ghcr.io/manprint/dind-official-full:1.2.2
  local ref="$1" repo tag token
  # Split "ghcr.io/<repo>:<tag>": the token scope and the manifest path take
  # the bare repository — with the tag left on, GHCR answers 403/404 and the
  # custom scenarios were skipped on every host.
  repo="${ref#ghcr.io/}"
  tag="${repo##*:}"
  repo="${repo%:*}"
  token="$(curl -fsS --max-time 10 "https://ghcr.io/token?scope=repository:${repo}:pull&service=ghcr.io" 2>/dev/null | jq -r .token 2>/dev/null)" || return 1
  [ -n "${token}" ] && [ "${token}" != "null" ] || return 1
  curl -fsSI --max-time 10 -H "Authorization: Bearer ${token}" \
    -H "Accept: application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json" \
    "https://ghcr.io/v2/${repo}/manifests/${tag}" >/dev/null 2>&1
}

# --- PRE-FLIGHT: ghcr reachability probe (D-60) ---
# Probes BOTH curated image refs (compile-time map constants,
# custom.go:17-20) before any scenario runs. UAT_GHCR_REACHABLE is exported 1
# only when BOTH refs answer manifest HEAD 200; otherwise 0 and the ghcr-gated
# custom scenarios (t-31/t-33) exit 77 and are recorded as SKIPs below. The
# probe is never auto-bypassed (no `|| true`, no fallback — D-60: never
# silently skipped); its result gates a SKIP status only — no image content is
# trusted from the probe (T-13-01/T-13-02).
export UAT_GHCR_REACHABLE=1
for ref in \
  "ghcr.io/manprint/dind-official-full:1.2.2" \
  "ghcr.io/manprint/dind-official-full-minimal:1.2.2"; do
  ghcr_reachable "${ref}" || export UAT_GHCR_REACHABLE=0
done
if [ "${UAT_GHCR_REACHABLE}" = "1" ]; then
  printf '%s\n' "--- PRE-FLIGHT: ghcr reachable ---"
else
  printf '%s\n' "--- PRE-FLIGHT: ghcr unreachable — custom-image scenarios will be SKIPPED ---"
fi

# Exit-77 skip contract (TESTING.md:48 convention): a scenario signals an
# unreachable prerequisite by exiting 77; run.sh records it as
# {"status":"skip","reason":"ghcr unreachable"} in tests[], increments the
# skipped counter, and reds the run via the final exit condition (D-60 — a
# SKIP never masquerades as a pass; Pitfall 1). The skip applies ONLY to the
# ghcr-gated custom scenarios (t-31/t-33); every other scenario is pass-only. The
# lib.sh cleanup_owned_fixture EXIT trap preserves the rc (lib.sh:197,202) so
# 77 propagates intact through `bash "${script}"`. Owned-marker residue
# policy: fixture residue is audited via the existing cleanup_marker →
# $UAT_CLEANUP_TRACE channel (lib.sh:170-173) plus the host-container-leak /
# work-root-leak checks below — no new audit mechanism.
for script in "${SCRIPT_DIR}"/t-*.sh; do
  [ -f "${script}" ] || continue
  name="$(basename "${script}")"
  total=$((total + 1))
  printf '%s\n' "--- ${name} ---"
  if bash "${script}"; then
    passed=$((passed + 1))
    results+=("{\"name\":\"${name}\",\"status\":\"pass\"}")
  else
    rc=$?
    if [ "${rc}" -eq 77 ]; then
      skipped=$((skipped + 1))
      results+=('{"name":"'"${name}"'","status":"skip","reason":"ghcr unreachable"}')
      printf '%s\n' "--- SKIP ${name}: ghcr unreachable (pre-flight) ---"
    else
      failed=$((failed + 1))
      results+=("{\"name\":\"${name}\",\"status\":\"fail\"}")
    fi
  fi
done

# Leak checks are scenarios in their own right: they count toward total/failed
# and land in RESULTS.json, so CI treats a leak as a red run.
leak_check() { # name, leaked-list
  total=$((total + 1))
  if [ -z "${2}" ]; then
    passed=$((passed + 1))
    results+=("{\"name\":\"${1}\",\"status\":\"pass\"}")
    return
  fi
  failed=$((failed + 1))
  results+=("{\"name\":\"${1}\",\"status\":\"fail\"}")
  printf '%s\n' "--- FAIL ${1} ---"
  printf '%s\n' "${2}"
}

# Any dcontext-* container the suite added and did not reclaim is a harness
# defect, reported against this run rather than as a mystery failure next run.
leak_check host-container-leak \
  "$(comm -13 <(printf '%s\n' "${PRE_CONTAINERS}") <(host_dcontext_containers))"

# /tmp/dctx-uat.* work roots must not survive: every scenario's EXIT trap
# removes its own, including root-owned dind writes.
if [ "${UAT_KEEP_WORK:-0}" != "1" ]; then
  leak_check work-root-leak \
    "$(find /tmp -maxdepth 1 -name 'dctx-uat.*' -print 2>/dev/null)"
fi

# RESULTS.json is additive-only (Pitfall 8): the existing
# {total,passed,failed,tests,timestamp} shape is preserved verbatim; the
# `skipped` counter and the per-test `reason` key (inside skip entries) are
# additions CI consumers can ignore safely. `total` includes skipped entries —
# they appear in tests[].
{
  printf '{\n  "total": %d,\n  "passed": %d,\n  "failed": %d,\n  "skipped": %d,\n  "tests": [' "${total}" "${passed}" "${failed}" "${skipped}"
  local_first=1
  for result in "${results[@]}"; do
    [ "${local_first}" -eq 1 ] || printf ', '
    printf '%s' "${result}"
    local_first=0
  done
  printf '],\n  "timestamp": "%s"\n}\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
} >"${RESULTS_FILE}"

printf '%s\n' "--- Results: ${passed}/${total} passed, ${skipped} skipped ---"
# A SKIP reds the run (D-60): failed==0 alone is not enough — skipped must be
# 0 too, so an unreachable ghcr never masquerades as a green run (CIM-19).
[ "${failed}" -eq 0 ] && [ "${skipped}" -eq 0 ]