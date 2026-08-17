# t-16: deactivate restores previous context and stops container.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-16-deactivate
need_daemon "${ID}"
need_jq "${ID}"

ENV="${ID}"
CN="dcontext-${ENV}"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"
own_env "${ENV}"
docker dcontext create "${ENV}" >/dev/null 2>&1 || fail "${ID}" "create fixture"
docker dcontext deactivate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "stop fixture"
docker dcontext activate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "activate"

out="$(docker dcontext deactivate "${ENV}" 2>&1)"
rc=$?
assert_eq "${rc}" "0" "${ID} deactivate exit code"
assert_eq "$(docker context show)" "default" "${ID} restored context"
assert_eq "$(docker --context default inspect "${CN}" --format '{{.State.Running}}')" "false" "${ID} stopped container"
assert_eq "$(jq -r .status "${ENV_DIR}/env.json")" "stopped" "${ID} state"
assert_contains "${out}" "deactivated" "${ID} success output"
docker --context default rm -f "${CN}" >/dev/null 2>&1 || true
docker context rm -f "${CN}" >/dev/null 2>&1 || true
pass "${ID}"
