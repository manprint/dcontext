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

for script in "${SCRIPT_DIR}"/t-*.sh; do
  [ -f "${script}" ] || continue
  name="$(basename "${script}")"
  total=$((total + 1))
  printf '%s\n' "--- ${name} ---"
  if bash "${script}"; then
    passed=$((passed + 1))
    results+=("{\"name\":\"${name}\",\"status\":\"pass\"}")
  else
    failed=$((failed + 1))
    results+=("{\"name\":\"${name}\",\"status\":\"fail\"}")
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

{
  printf '{\n  "total": %d,\n  "passed": %d,\n  "failed": %d,\n  "tests": [' "${total}" "${passed}" "${failed}"
  local_first=1
  for result in "${results[@]}"; do
    [ "${local_first}" -eq 1 ] || printf ', '
    printf '%s' "${result}"
    local_first=0
  done
  printf '],\n  "timestamp": "%s"\n}\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
} >"${RESULTS_FILE}"

printf '%s\n' "--- Results: ${passed}/${total} passed ---"
[ "${failed}" -eq 0 ]
