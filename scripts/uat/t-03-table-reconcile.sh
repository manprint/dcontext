# t-03: table reconcile — running (size-ok) vs stopped (SIZE "-").
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-03-table-reconcile
need_daemon "${ID}"

CN="dcontext-${ID}"
# Pre-emptive rm heals a leftover from an aborted run; the registration that
# follows gives the EXIT trap ownership so an assertion failure below cannot
# leak this daemon-side container onto the host.
docker rm -f "${CN}" >/dev/null 2>&1 || true
register_owned_fixture container "${CN}"
docker run -d --name "${CN}" alpine sleep 300 >/dev/null 2>&1 || fail "${ID}" "cannot start helper container"
sleep 1
docker exec "${CN}" mkdir -p /var/lib/docker || fail "${ID}" "mkdir failed"
docker exec "${CN}" dd if=/dev/zero of=/var/lib/docker/f bs=1M count=1 2>/dev/null || true

make_env "${ID}" "29.7.2"
out="$(docker dcontext list)"
assert_contains "${out}" "${ID}  running" "${ID} running row"
assert_contains "${out}" "29.7.2" "${ID} version"
row="$(printf '%s\n' "${out}" | grep "${ID}  running")"
printf '%s' "${row}" | grep -q " 1" || fail "${ID}" "SIZE column empty on running container (got: ${row})"

docker stop "${CN}" >/dev/null 2>&1 || true
out="$(docker dcontext list)"
row="$(printf '%s\n' "${out}" | grep "${ID}  stopped")"
printf '%s' "${row}" | grep -q "  -  " || fail "${ID}" "SIZE must be '-' when stopped (got: ${row})"

docker rm -f "${CN}" >/dev/null 2>&1 || true
pass "${ID}"
