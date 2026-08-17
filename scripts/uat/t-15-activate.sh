# t-15: activate stopped environment — start, wait, switch context, persist state.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-15-activate
need_daemon "${ID}"
need_jq "${ID}"

ENV="${ID}"
CN="dcontext-${ENV}"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"
own_env "${ENV}"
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

# Two-env switch: activating a second environment must auto-deactivate the
# first (rival port holder) and take over the context (activate bugfix:
# port uniqueness + rival auto-stop).
ENV2="${ID}-b"
CN2="dcontext-${ENV2}"
ENV2_DIR="${HOME}/.dcontext/environments/${ENV2}"
PORT1="$(jq -r .port "${ENV_DIR}/env.json")"

own_env "${ENV2}"
docker dcontext create "${ENV2}" >/dev/null 2>&1 || fail "${ID}" "create second fixture"
PORT2="$(jq -r .port "${ENV2_DIR}/env.json")"
[ "${PORT1}" != "${PORT2}" ] || fail "${ID}" "switch: second env claimed the first env's port (${PORT1})"
out2="$(docker dcontext activate "${ENV2}" 2>&1)"
rc2=$?
assert_eq "${rc2}" "0" "${ID} switch: second activate exit code"
assert_eq "$(docker --context default inspect "${CN2}" --format '{{.State.Running}}')" "true" "${ID} switch: second container running"
assert_eq "$(docker --context default inspect "${CN}" --format '{{.State.Running}}')" "false" "${ID} switch: first env auto-deactivated"
assert_eq "$(docker context show)" "${CN2}" "${ID} switch: context moved to second env"
assert_eq "$(jq -r .status "${ENV2_DIR}/env.json")" "running" "${ID} switch: second state"
assert_eq "$(jq -r .status "${ENV_DIR}/env.json")" "stopped" "${ID} switch: first state"

docker context use default >/dev/null 2>&1 || true
docker --context default rm -f "${CN}" >/dev/null 2>&1 || true
docker --context default rm -f "${CN2}" >/dev/null 2>&1 || true
docker context rm -f "${CN}" >/dev/null 2>&1 || true
docker context rm -f "${CN2}" >/dev/null 2>&1 || true
pass "${ID}"
