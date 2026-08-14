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

EXPECTED_IDS=(
  t-01-install-discovery
  t-02-zero-env-list
  t-03-table-reconcile
  t-04-active-marker
  t-05-missing
  t-06-json-purity
  t-07-quiet-list
  t-08-corrupt-env
  t-09-create-basic
  t-10-create-invalid-name
  t-11-create-duplicate
  t-12-create-concurrent
  t-13-create-tls-negative
  t-14-create-teardown
  t-15-activate
  t-16-deactivate
  t-17-remove
  t-18-env-var-guard
  t-19-broken-state
  t-20-remove-force-current-context
  t-21-remove-confirmation
  t-22-export-import-roundtrip
  t-23-archive-validation-no-mutation
  t-24-export-preconditions
  t-25-import-force-rollback
  t-26-lock-busy
  t-27-rclone-cat-import
  t-28-rclone-rcat-export
)

record() { results+=("{\"id\":\"${1}\",\"script\":\"${2}\",\"status\":\"${3}\"}"); }

# ─── Pre-flight: refuse to run if the host already has dcontext resources ────
# Never destroy or modify pre-existing resources: abort instead.
preflight() {
  local offenders=""
  offenders+="$(docker --context default ps -a --filter name=dcontext- --format '{{.Names}}' 2>/dev/null)"
  offenders+="\n$(docker --context default ps -a --filter name=dcontext-rclone- --format '{{.Names}}' 2>/dev/null)"
  offenders+="\n$(docker --context default context ls --format '{{.Name}}' 2>/dev/null | grep '^dcontext-' || true)"
  offenders+="\n$(ls -d /tmp/dctx-uat.* 2>/dev/null || true)"
  offenders+="\n$(ls -d /tmp/dctx-uat.*/rclone /tmp/dctx-uat.*/rclone/data /tmp/dctx-uat.*/rclone/*.tar.zst 2>/dev/null || true)"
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
  leftovers+="$(docker --context default ps -a --filter name=dcontext- --format '{{.Names}}' 2>/dev/null)"
  leftovers+="\n$(docker --context default ps -a --filter name=dcontext-rclone- --format '{{.Names}}' 2>/dev/null)"
  leftovers+="\n$(docker --context default context ls --format '{{.Name}}' 2>/dev/null | grep '^dcontext-' || true)"
  leftovers+="\n$(ls -d /tmp/dctx-uat.* 2>/dev/null || true)"
  leftovers+="\n$(ls -d /tmp/dctx-uat.*/rclone /tmp/dctx-uat.*/rclone/data /tmp/dctx-uat.*/rclone/*.tar.zst 2>/dev/null || true)"
  leftovers="$(printf '%b' "$leftovers" | sed '/^$/d' | sort -u)"
  if [ -n "${leftovers}" ]; then
    echo "POST-CLEANUP FAIL: suite left resources behind:"
    printf '%s\n' "${leftovers}"
    failed=1
  else
    echo "PASS host-clean: no dcontext/rclone containers/contexts/tmp/remote data left behind"
  fi
}

# Validate the persisted result contract independently of scenario execution.
# This entry point is used by the regression fixture and is intentionally
# strict: required scenarios must be present exactly once and pass.
validate_results() {
  python3 - "${1}" "${EXPECTED_IDS[@]}" <<'PY'
import json
import pathlib
import sys

path = pathlib.Path(sys.argv[1])
expected = sys.argv[2:]
try:
    rows = json.loads(path.read_text())
except Exception as exc:
    print(f"STRICT FAIL: cannot parse RESULTS.json: {exc}")
    raise SystemExit(1)

if not isinstance(rows, list):
    print("STRICT FAIL: RESULTS.json must contain an array")
    raise SystemExit(1)

counts = {scenario: 0 for scenario in expected}
errors = []
for row in rows:
    scenario = row.get("id") if isinstance(row, dict) else None
    if scenario == "unit-suite":
        if row.get("status") != "pass":
            errors.append(f"unit-suite: status={row.get('status')!r}; required status=pass")
        continue
    if scenario not in counts:
        errors.append(f"unexpected scenario record: {scenario!r}")
        continue
    counts[scenario] += 1
    status = row.get("status")
    if status != "pass":
        errors.append(f"{scenario}: status={status!r}; required status=pass")
    if row.get("script") != f"{scenario}.sh":
        errors.append(f"{scenario}: script record mismatch: {row.get('script')!r}")

for scenario, count in counts.items():
    if count == 0:
        errors.append(f"{scenario}: missing result record")
    elif count != 1:
        errors.append(f"{scenario}: duplicate result records ({count})")

if errors:
    print("STRICT FAIL: required t-01..t-26 exact-pass matrix failed (Phase 7 IDs included)")
    print("\n".join(f" - {error}" for error in errors))
    raise SystemExit(1)
print("PASS strict-status: every required scenario has exactly one pass record")
PY
}

if [ "${1:-}" = "--validate-results" ]; then
  [ -n "${2:-}" ] || { echo "STRICT FAIL: results path required"; exit 1; }
  validate_results "${2}"
  exit $?
fi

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

for name in "${EXPECTED_IDS[@]}"; do
  script="${HARNESS_DIR}/${name}.sh"
  if [ ! -f "${script}" ]; then
    echo "FAIL ${name}: required scenario script is missing"
    record "${name}" "${name}.sh" missing
    failed=1
    continue
  fi
  out="$("${script}" 2>&1)"
  rc=$?
  case ${rc} in
    0)
      echo "${out}" | grep '^PASS' || echo "PASS ${name}"
      record "${name}" "${name}.sh" pass
      ;;
    77)
      echo "FAIL ${name}: exit 77 is forbidden for required scenarios"
      echo "${out}"
      record "${name}" "${name}.sh" skip
      failed=1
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

validate_results "${OUT_DIR}/RESULTS.json" || failed=1

if [ ${failed} -eq 0 ]; then
  echo "== dcontext UAT: ALL PASS =="
  exit 0
fi
echo "== dcontext UAT: FAILURES PRESENT =="
exit 1
