#!/usr/bin/env bash
# dcontext automated UAT runner — no manual steps.
# Runs unit suite + every scripts/uat/t-*.sh scenario; collects RESULTS.json.
set -uo pipefail

HARNESS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "${HARNESS_DIR}/../.." && pwd)"
OUT_DIR="${HARNESS_DIR}/results"
mkdir -p "${OUT_DIR}"

results=()
failed=0

record() { results+=("{\"id\":\"${1}\",\"script\":\"${2}\",\"status\":\"${3}\"}"); }

echo "== dcontext UAT: build =="
make -C "${ROOT}" build || { echo "FAIL: build"; exit 1; }
echo "== dcontext UAT: unit suite =="
if (cd "${ROOT}" && go test ./... -count=1 >/dev/null 2>&1); then
  echo "PASS unit: go test ./..."
  record "unit-suite" "go test ./..." pass
else
  echo "FAIL unit: go test ./..."
  record "unit-suite" "go test ./..." fail
  failed=1
fi

for script in "${HARNESS_DIR}"/t-*.sh; do
  [ -f "${script}" ] || continue
  name="$(basename "${script}" .sh)"
  out="$("${script}" 2>&1)"
  rc=$?
  case ${rc} in
    0)
      echo "${out}" | grep '^PASS' || echo "PASS ${name}"
      record "${name}" "${name}.sh" pass
      ;;
    77)
      echo "${out}" | grep '^SKIP' || echo "SKIP ${name}: skipped"
      record "${name}" "${name}.sh" skip
      ;;
    *)
      echo "FAIL ${name}"
      echo "${out}"
      record "${name}" "${name}.sh" fail
      failed=1
      ;;
  esac
done

python3 - "${OUT_DIR}/RESULTS.json" "${results[@]}" <<'EOF'
import json, sys
path, entries = sys.argv[1], sys.argv[2:]
with open(path, 'w') as f:
    json.dump([json.loads(e) for e in entries], f, indent=2)
EOF

if [ ${failed} -eq 0 ]; then
  echo "== dcontext UAT: ALL PASS =="
  exit 0
fi
echo "== dcontext UAT: FAILURES PRESENT =="
exit 1
