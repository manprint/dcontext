#!/usr/bin/env bash
# Regression probe for independent concurrent creates. Not part of t-01..t-26.
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
ID=t-12-repeated

docker --context default info >/dev/null 2>&1 || {
  echo "FAIL ${ID}: required host Docker daemon is unreachable"
  exit 1
}

for round in 1 2 3; do
  round_work="$(mktemp -d /tmp/dctx-uat.t12-repeat.XXXXXX)" || {
    echo "FAIL ${ID}: cannot create isolated WORK for round ${round}"
    exit 1
  }

  set +e
  output="$(UAT_WORK_DIR="${round_work}" bash "${ROOT}/scripts/uat/t-12-create-concurrent.sh" 2>&1)"
  rc=$?
  set -e

  if [ "${rc}" -ne 0 ]; then
    printf 'FAIL %s round %d: exit %d\n%s\n' "${ID}" "${round}" "${rc}" "${output}"
    [ ! -e "${round_work}" ] || printf 'FAIL %s round %d: WORK residue: %s\n' "${ID}" "${round}" "${round_work}"
    exit 1
  fi
  if [ -e "${round_work}" ]; then
    printf 'FAIL %s round %d: WORK residue: %s\n%s\n' "${ID}" "${round}" "${round_work}" "${output}"
    exit 1
  fi
  printf 'PASS %s round %d\n' "${ID}" "${round}"
done

printf 'PASS %s: three isolated two-process runs\n' "${ID}"
