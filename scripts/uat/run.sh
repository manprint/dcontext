#!/usr/bin/env bash
# dcontext automated UAT runner — no manual steps.
# Runs unit suite + every scripts/uat/t-*.sh scenario; collects RESULTS.json.
# Host-clean contract: never touches pre-existing resources (pre-flight abort)
# and removes everything it created (post-cleanup verify).
set -uo pipefail

HARNESS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "${HARNESS_DIR}/../.." && pwd)"
OUT_DIR="${HARNESS_DIR}/results"
mkdir -p "${OUT_DIR}"

results=()
failed=0

record() { results+=("{\"id\":\"${1}\",\"script\":\"${2}\",\"status\":\"${3}\"}"); }

# ─── Pre-flight: refuse to run if the host already has dcontext resources ────
# Never destroy or modify pre-existing resources: abort instead.
preflight() {
  local offenders=""
  offenders+="$(docker ps -a --filter name=dcontext- --format '{{.Names}}' 2>/dev/null)"
  offenders+="\n$(docker context ls --format '{{.Name}}' 2>/dev/null | grep '^dcontext-' || true)"
  offenders+="\n$(ls -d /tmp/dctx-uat.* 2>/dev/null || true)"
  offenders="$(printf '%b' "$offenders" | sed '/^$/d' | sort -u)"
  if [ -n "${offenders}" ]; then
    echo "PRE-FLIGHT FAIL: pre-existing dcontext resources found — refusing to run:"
    printf '%s\n' "${offenders}"
    echo "Clean them manually (they are NOT touched by this suite), then re-run."
    exit 1
  fi
}

# ─── Post-cleanup: every resource created by this suite must be gone ─────────
postclean() {
  local leftovers=""
  leftovers+="$(docker ps -a --filter name=dcontext- --format '{{.Names}}' 2>/dev/null)"
  leftovers+="\n$(docker context ls --format '{{.Name}}' 2>/dev/null | grep '^dcontext-' || true)"
  leftovers+="\n$(ls -d /tmp/dctx-uat.* 2>/dev/null || true)"
  leftovers="$(printf '%b' "$leftovers" | sed '/^$/d' | sort -u)"
  if [ -n "${leftovers}" ]; then
    echo "POST-CLEANUP FAIL: suite left resources behind:"
    printf '%s\n' "${leftovers}"
    failed=1
  else
    echo "PASS host-clean: no dcontext-* containers/contexts/tmp dirs left behind"
  fi
}

preflight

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

postclean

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
