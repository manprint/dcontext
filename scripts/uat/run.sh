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
