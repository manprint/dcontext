# t-05: missing state + hint on stderr, stdout pure table.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-05-missing
need_daemon "${ID}"

CN="dcontext-${ID}"
docker rm -f "${CN}" >/dev/null 2>&1 || true

make_env "${ID}" "29.7.2"
out="$(docker dcontext list 2>"${WORK}/stderr")"
assert_contains "${out}" "${ID}  missing" "${ID} missing row"
assert_not_contains "${out}" "clean up" "${ID} hint leaked to stdout"
assert_not_contains "${out}" "environment" "${ID} hint leaked to stdout"
grep -q "container missing" "${WORK}/stderr" || fail "${ID}" "no hint on stderr"

docker rm -f "${CN}" >/dev/null 2>&1 || true
pass "${ID}"
