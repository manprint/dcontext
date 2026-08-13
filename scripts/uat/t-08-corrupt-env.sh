# t-08: corrupt env.json — partial + hint, no crash, no rewrite (D-13).
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-08-corrupt-env

dir="${HOME}/.dcontext/environments/${ID}"
mkdir -p "${dir}"
printf '{ "not": valid json' >"${dir}/env.json"
before="$(md5sum "${dir}/env.json" | cut -d' ' -f1)"

out="$(docker dcontext list 2>"${WORK}/stderr")"
rc=$?
assert_eq "${rc}" "0" "${ID} exit code"
assert_contains "${out}" "${ID}  partial" "${ID} partial row"
grep -q "corrupt env.json" "${WORK}/stderr" || fail "${ID}" "no hint on stderr"

after="$(md5sum "${dir}/env.json" | cut -d' ' -f1)"
assert_eq "${after}" "${before}" "${ID} file rewritten"
pass "${ID}"
