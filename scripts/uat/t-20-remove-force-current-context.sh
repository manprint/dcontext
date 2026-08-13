# t-20: non-force removal blocks current env; force switches away before rm.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-20-remove-force-current-context
need_daemon "${ID}"

ENV="${ID}"
CN="dcontext-${ENV}"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"
make_env "${ENV}" "29.7.2"
docker dcontext create "${ENV}" >/dev/null 2>&1 || fail "${ID}" "create fixture"
docker dcontext activate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "activate fixture"

out="$(docker dcontext remove "${ENV}" 2>&1)"
rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "remove without force must block"
assert_contains "${out}" "use --force" "${ID} block message"
docker dcontext remove -f "${ENV}" >/dev/null 2>&1 || fail "${ID}" "forced remove"
assert_eq "$(docker context show)" "default" "${ID} context reset"
[ ! -e "${ENV_DIR}" ] || fail "${ID}" "environment directory remains"
pass "${ID}"
