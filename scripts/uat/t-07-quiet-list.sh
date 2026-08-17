# t-07: -q — names only, one per line; -q wins over --format (A7).
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-07-quiet-list
need_daemon "${ID}"

CN="dcontext-${ID}"
# Pre-emptive rm heals a leftover from an aborted run; the registration that
# follows gives the EXIT trap ownership so an assertion failure below cannot
# leak this daemon-side container onto the host.
docker rm -f "${CN}" >/dev/null 2>&1 || true
register_owned_fixture container "${CN}"
docker run -d --name "${CN}" alpine sleep 300 >/dev/null 2>&1 || fail "${ID}" "cannot start helper"
make_env "${ID}" "29.7.2"

out="$(docker dcontext list -q)"
assert_eq "${out}" "${ID}" "${ID} quiet"
out2="$(docker dcontext list -q --format json)"
assert_eq "${out2}" "${ID}" "${ID} quiet over format"

docker rm -f "${CN}" >/dev/null 2>&1 || true
pass "${ID}"
