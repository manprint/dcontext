# t-17: remove active environment with --force; no resources remain.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-17-remove
need_daemon "${ID}"

ENV="${ID}"
CN="dcontext-${ENV}"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"
own_env "${ENV}"
docker dcontext create "${ENV}" >/dev/null 2>&1 || fail "${ID}" "create fixture"
docker dcontext activate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "activate fixture"

docker dcontext remove "${ENV}" --force >/dev/null 2>&1 || fail "${ID}" "remove"
docker --context default inspect "${CN}" >/dev/null 2>&1 && fail "${ID}" "container remains"
docker context ls --format '{{.Name}}' | grep -qx "${CN}" && fail "${ID}" "context remains"
[ ! -e "${ENV_DIR}" ] || fail "${ID}" "environment directory remains"
assert_eq "$(docker context show)" "default" "${ID} context reset"
pass "${ID}"
