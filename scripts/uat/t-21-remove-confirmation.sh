# t-21: normal remove fails closed until explicit confirmation; force bypasses stdin.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-21-remove-confirmation
need_daemon "${ID}"
need_jq "${ID}"

ENV="${ID}"
CN="dcontext-${ENV}"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"
own_env "${ENV}"

docker dcontext create "${ENV}" >/dev/null 2>&1 || fail "${ID}" "create fixture"
docker dcontext deactivate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "stop fixture"

out="$(printf 'n\n' | docker dcontext remove "${ENV}" 2>&1)"
rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "negative confirmation must fail"
assert_contains "${out}" "Remove environment '${ENV}'? [y/N] " "${ID} negative prompt"
assert_contains "${out}" "remove cancelled: confirmation required; answer 'yes' or use --force" "${ID} negative cancellation"
assert_eq "$(docker --context default inspect "${CN}" --format '{{.State.Running}}')" "false" "${ID} negative container preserved"
docker context ls --format '{{.Name}}' | grep -qx "${CN}" || fail "${ID}" "negative context removed"
assert_eq "$(jq -r .status "${ENV_DIR}/env.json")" "stopped" "${ID} negative state preserved"
[ -d "${ENV_DIR}" ] || fail "${ID}" "negative environment directory removed"
assert_eq "$(docker context show)" "default" "${ID} negative current context"

out="$(docker dcontext remove "${ENV}" </dev/null 2>&1)"
rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "EOF confirmation must fail"
assert_contains "${out}" "remove cancelled: confirmation required; answer 'yes' or use --force" "${ID} EOF cancellation"
assert_eq "$(docker --context default inspect "${CN}" --format '{{.State.Running}}')" "false" "${ID} EOF container preserved"
docker context ls --format '{{.Name}}' | grep -qx "${CN}" || fail "${ID}" "EOF context removed"
assert_eq "$(jq -r .status "${ENV_DIR}/env.json")" "stopped" "${ID} EOF state preserved"
[ -d "${ENV_DIR}" ] || fail "${ID}" "EOF environment directory removed"

printf 'yes\n' | docker dcontext remove "${ENV}" >/dev/null 2>&1 || fail "${ID}" "confirmed removal"
docker --context default inspect "${CN}" >/dev/null 2>&1 && fail "${ID}" "confirmed container remains"
docker context ls --format '{{.Name}}' | grep -qx "${CN}" && fail "${ID}" "confirmed context remains"
[ ! -e "${ENV_DIR}" ] || fail "${ID}" "confirmed environment directory remains"
assert_eq "$(docker context show)" "default" "${ID} confirmed current context"

FORCE_ENV="${ID}-force"
FORCE_CN="dcontext-${FORCE_ENV}"
FORCE_DIR="${HOME}/.dcontext/environments/${FORCE_ENV}"
own_env "${FORCE_ENV}"
docker dcontext create "${FORCE_ENV}" >/dev/null 2>&1 || fail "${ID}" "create force fixture"
docker dcontext deactivate "${FORCE_ENV}" >/dev/null 2>&1 || fail "${ID}" "stop force fixture"
out="$(docker dcontext remove --force "${FORCE_ENV}" </dev/null 2>&1)"
rc=$?
assert_eq "${rc}" "0" "${ID} force exit code"
assert_not_contains "${out}" "Remove environment '${FORCE_ENV}'? [y/N] " "${ID} force prompt"
docker --context default inspect "${FORCE_CN}" >/dev/null 2>&1 && fail "${ID}" "force container remains"
docker context ls --format '{{.Name}}' | grep -qx "${FORCE_CN}" && fail "${ID}" "force context remains"
[ ! -e "${FORCE_DIR}" ] || fail "${ID}" "force environment directory remains"
assert_eq "$(docker context show)" "default" "${ID} force current context"
pass "${ID}"
