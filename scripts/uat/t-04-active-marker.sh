# t-04: ACTIVE marker — "*" on the row whose docker context is current.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-04-active-marker
need_daemon "${ID}"
need_jq "${ID}"

CTX="dcontext-${ID}"
make_env "${ID}" "29.7.2"
docker context create "${CTX}" --docker host=unix:///var/run/docker.sock >/dev/null 2>&1 \
  || fail "${ID}" "context create failed"

docker context use "${CTX}" >/dev/null 2>&1 || fail "${ID}" "context use failed"
out="$(docker dcontext list)"
assert_contains "${out}" "*" "${ID} active marker"
row="$(printf '%s\n' "${out}" | grep "${ID}")"
printf '%s' "${row}" | grep -q "\*" || fail "${ID}" "star not on ${ID} row (got: ${row})"

docker context use default >/dev/null 2>&1 || true
docker context rm -f "${CTX}" >/dev/null 2>&1 || true
pass "${ID}"
