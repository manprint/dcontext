#!/usr/bin/env bash
# Regression fixture for the exact-pass runner contract.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=run-strict-regression
RUN="${HARNESS_DIR}/run.sh"
need_cmd python3 "${ID}"

python3 - "${WORK}/strict-fixture.json" <<'PY'
import json, sys
ids = [
    "t-01-install-discovery", "t-02-zero-env-list", "t-03-table-reconcile",
    "t-04-active-marker", "t-05-missing", "t-06-json-purity", "t-07-quiet-list",
    "t-08-corrupt-env", "t-09-create-basic", "t-10-create-invalid-name",
    "t-11-create-duplicate", "t-12-create-concurrent", "t-13-create-tls-negative",
    "t-14-create-teardown", "t-15-activate", "t-16-deactivate", "t-17-remove",
    "t-18-env-var-guard", "t-19-broken-state", "t-20-remove-force-current-context",
    "t-21-remove-confirmation", "t-22-export-import-roundtrip",
    "t-23-archive-validation-no-mutation", "t-24-export-preconditions",
    "t-25-import-force-rollback", "t-26-lock-busy",
]
def rows(statuses=None):
    statuses = statuses or {}
    return [{"id": i, "script": f"{i}.sh", "status": statuses.get(i, "pass")} for i in ids]
json.dump(rows({"t-26-lock-busy":"skip"}), open(sys.argv[1], "w"), indent=2)
PY
if "${RUN}" --validate-results "${WORK}/strict-fixture.json" >"${WORK}/strict.skip.out" 2>&1; then
  fail "${ID}" "mixed pass/skip fixture was accepted"
fi
grep -q "t-26-lock-busy: status='skip'" "${WORK}/strict.skip.out" || fail "${ID}" "skip rejection diagnostic missing"

python3 - "${WORK}/strict-fixture.json" <<'PY'
import json, sys
p=sys.argv[1]; rows=json.load(open(p)); json.dump(rows[:-1], open(p, "w"))
PY
if "${RUN}" --validate-results "${WORK}/strict-fixture.json" >/dev/null 2>&1; then
  fail "${ID}" "missing scenario fixture was accepted"
fi

python3 - "${WORK}/strict-fixture.json" <<'PY'
import json, sys
p=sys.argv[1]; rows=json.load(open(p)); rows.append(rows[0]); json.dump(rows, open(p, "w"))
PY
if "${RUN}" --validate-results "${WORK}/strict-fixture.json" >/dev/null 2>&1; then
  fail "${ID}" "duplicate scenario fixture was accepted"
fi

python3 - "${WORK}/strict-fixture.json" <<'PY'
import json, sys
p=sys.argv[1]; rows=json.load(open(p)); rows[-1]["id"]="t-26-lock-busy"; rows[-1]["script"]="t-26-lock-busy.sh"; rows[-1]["status"]="fail"; json.dump(rows, open(p, "w"))
PY
if "${RUN}" --validate-results "${WORK}/strict-fixture.json" >/dev/null 2>&1; then
  fail "${ID}" "failed scenario fixture was accepted"
fi

rm -f "${WORK}/strict-fixture.json" "${WORK}/strict.skip.out"
assert_no_work_residue "${ID}"
pass "${ID}"
