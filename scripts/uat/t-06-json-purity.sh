# t-06: --format json — pure parseable JSON on stdout (jq), stable fields.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-06-json-purity
need_daemon "${ID}"
need_jq "${ID}"

CN="dcontext-${ID}"
# Pre-emptive rm heals a leftover from an aborted run; the registration that
# follows gives the EXIT trap ownership so an assertion failure below cannot
# leak this daemon-side container onto the host.
docker rm -f "${CN}" >/dev/null 2>&1 || true
register_owned_fixture container "${CN}"
docker run -d --name "${CN}" alpine sleep 300 >/dev/null 2>&1 || fail "${ID}" "cannot start helper"
sleep 1
make_env "${ID}" "29.7.2"

raw="$(docker dcontext list --format json 2>"${WORK}/stderr")"
assert_json "${raw}" "${ID}"
jq -e 'type == "array"' <<<"${raw}" >/dev/null 2>&1 || fail "${ID}" "not a JSON array"
row="$(jq -c '.[] | select(.name == "'${ID}'")' <<<"${raw}")"
[ -n "${row}" ] || fail "${ID}" "env row missing"
for f in name status active version image size created; do
  jq -e "has(\"${f}\")" <<<"${row}" >/dev/null 2>&1 || fail "${ID}" "field '${f}' missing"
done
jq -e '.[] | select(.name == "'${ID}'" and .status == "running")' <<<"${raw}" >/dev/null 2>&1 \
  || fail "${ID}" "status not reconciled in json"


docker rm -f "${CN}" >/dev/null 2>&1 || true
pass "${ID}"
