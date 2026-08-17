# t-19: force removal reconstructs targets when env.json is corrupt.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-19-broken-state
need_daemon "${ID}"

ENV="${ID}"
CN="dcontext-${ENV}"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"
own_env "${ENV}"
docker dcontext create "${ENV}" >/dev/null 2>&1 || fail "${ID}" "create fixture"
printf '{broken' >"${ENV_DIR}/env.json"

docker dcontext remove --force "${ENV}" >/dev/null 2>&1 || fail "${ID}" "force remove"
docker --context default inspect "${CN}" >/dev/null 2>&1 && fail "${ID}" "container remains"
docker context ls --format '{{.Name}}' | grep -qx "${CN}" && fail "${ID}" "context remains"
[ ! -e "${ENV_DIR}" ] || fail "${ID}" "environment directory remains"
pass "${ID}"
