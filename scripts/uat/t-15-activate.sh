# t-15: activate stopped environment — start, wait, switch context, persist state.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-15-activate
need_daemon "${ID}"
need_jq "${ID}"

ENV="${ID}"
CN="dcontext-${ENV}"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"
docker dcontext create "${ENV}" >/dev/null 2>&1 || fail "${ID}" "create fixture"

# create leaves the environment running; stop it so activate exercises the
# start + readiness path rather than the already-active no-op.
docker dcontext deactivate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "stop fixture"

out="$(docker dcontext activate "${ENV}" 2>&1)"
rc=$?
assert_eq "${rc}" "0" "${ID} activate exit code"
assert_eq "$(docker --context default inspect "${CN}" --format '{{.State.Running}}')" "true" "${ID} container running"
assert_eq "$(docker context show)" "${CN}" "${ID} current context"
assert_eq "$(jq -r .status "${ENV_DIR}/env.json")" "running" "${ID} state"
assert_contains "${out}" "activated" "${ID} success output"
docker context use default >/dev/null 2>&1 || true
docker --context default rm -f "${CN}" >/dev/null 2>&1 || true
docker context rm -f "${CN}" >/dev/null 2>&1 || true
pass "${ID}"
