# t-18: all mutating lifecycle commands block each Docker override variable;
# read-only list remains available.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-18-env-var-guard
need_daemon "${ID}"
for var in DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH; do
  case "${var}" in
    DOCKER_HOST) value="unix:///tmp/override.sock" ;;
    DOCKER_CONTEXT) value="default" ;;
    DOCKER_TLS_VERIFY) value="1" ;;
    DOCKER_CERT_PATH) value="/tmp/certs" ;;
  esac
  for command in activate deactivate remove; do
    args=("${command}" "${ID}")
    [ "${command}" = remove ] && args+=(--force)
    out="$(env "${var}=${value}" docker dcontext "${args[@]}" 2>&1)"
    rc=$?
    [ "${rc}" -ne 0 ] || fail "${ID}" "${var} ${command} was not blocked"
    assert_contains "${out}" "${var}" "${ID} ${var} ${command} error"
  done
done

out="$(DOCKER_HOST=unix:///tmp/override.sock docker dcontext list 2>&1)"
rc=$?
assert_eq "${rc}" "0" "${ID} read-only list allowed"
assert_not_contains "${out}" "docker context guard" "${ID} read-only guard"
pass "${ID}"
