# t-09: create basic — happy path end-to-end.
# Asserts: exit 0; env.json running+port+digest+version; env container
# running/privileged/host-network with data+certs bind mounts; context
# dcontext-<name> exists with TLS cert paths; TLS reachability via the CLI
# context equals the host version (pairing sanity, D-26) — or, while the
# host's exact dind tag is unpublished, the warned X.Y/X fallback with the
# actual version recorded; no vfs warning on an overlayfs host (D-26/D-27).
# Self-cleaning (removes its container + context).
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-09-create-basic
need_daemon "${ID}"
need_jq "${ID}"
need_curl "${ID}"

ENV=env-a
CN="dcontext-${ENV}"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"
own_env "${ENV}"

err_out="$(docker dcontext create "${ENV}" 2>&1)"
rc=$?
assert_eq "${rc}" "0" "${ID} create exit code"

ej="${ENV_DIR}/env.json"
[ -f "${ej}" ] || fail "${ID}" "env.json missing at ${ej}"
assert_eq "$(jq -r .status "${ej}")" "running" "${ID} env.json status"
jq -e '.port > 0' "${ej}" >/dev/null || fail "${ID}" "env.json port not positive: $(jq -r .port "${ej}")"
jq -e '.digest | startswith("sha256:")' "${ej}" >/dev/null || fail "${ID}" "env.json digest missing sha256 prefix"
[ -n "$(jq -r .version "${ej}")" ] || fail "${ID}" "env.json version empty"

# Container: running, privileged, host network, data+certs bind mounts.
assert_eq "$(docker inspect "${CN}" --format '{{.State.Running}}')" "true" "${ID} container running"
assert_eq "$(docker inspect "${CN}" --format '{{.HostConfig.Privileged}}')" "true" "${ID} container privileged"
assert_eq "$(docker inspect "${CN}" --format '{{.HostConfig.NetworkMode}}')" "host" "${ID} container host network"
docker inspect "${CN}" --format '{{json .Mounts}}' | jq -e --arg d "${ENV_DIR}/data" 'any(.[]; .Source==$d and .Destination=="/var/lib/docker")' >/dev/null \
  || fail "${ID}" "data bind mount missing: ${ENV_DIR}/data -> /var/lib/docker"
docker inspect "${CN}" --format '{{json .Mounts}}' | jq -e --arg c "${ENV_DIR}/certs" 'any(.[]; .Source==$c and .Destination=="/certs")' >/dev/null \
  || fail "${ID}" "certs bind mount missing: ${ENV_DIR}/certs -> /certs"

# Context exists and the CLI context reaches the env daemon (TLS, cert paths).
docker context ls --format '{{.Name}}' | grep -qx "${CN}" || fail "${ID}" "context ${CN} missing"
env_ver="$(docker --context "${CN}" version --format '{{.Server.Version}}')"
[ -n "${env_ver}" ] || fail "${ID}" "context ${CN} not TLS-reachable"
host_ver="$(docker version --format '{{.Server.Version}}')"
# env.json records the daemon version that actually runs (D-26).
assert_eq "$(jq -r .version "${ej}")" "${env_ver}" "${ID} recorded version"
if [ "${env_ver}" != "${host_ver}" ]; then
  # Only legitimate while docker:<host>-dind is unpublished: ResolveTag then
  # walks X.Y.Z → X.Y → X (never "latest"), and create must say so. An
  # unanswered probe proves nothing, so it fails rather than excusing a
  # pairing regression (never silently bypassed, D-60).
  upstream="$(dockerhub_tag_state library/docker "${host_ver}-dind")"
  case "${upstream}" in
    absent) ;;
    present) fail "${ID}" "docker:${host_ver}-dind is published but the env runs ${env_ver}" ;;
    *) fail "${ID}" "env runs ${env_ver} on host ${host_ver} and Docker Hub cannot verify whether docker:${host_ver}-dind exists" ;;
  esac
  assert_contains "${err_out}" "env daemon version ${env_ver} does not match host ${host_ver}" "${ID} pairing fallback warning"
  [ "${env_ver%%.*}" = "${host_ver%%.*}" ] || fail "${ID}" "pairing fallback left the host major line: ${env_ver} vs ${host_ver}"
fi

# Host is overlayfs → no vfs warning on the happy path (D-26/D-27).
assert_not_contains "${err_out}" "storage driver is vfs" "${ID} unexpected vfs warning"

# Self-cleaning: remove container + context, then root-owned env dirs (dind
# wrote as root, Pitfall 7) — the isolated-HOME trap removes the rest.
docker rm -f "${CN}" >/dev/null 2>&1 || true
docker context rm "${CN}" >/dev/null 2>&1 || true
root_clean "${ENV_DIR}"
pass "${ID}"
