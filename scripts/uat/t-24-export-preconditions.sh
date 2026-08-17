#!/usr/bin/env bash
# t-24: guard, schema/name, running/current, and valid stopped export rules.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-24-export-preconditions
need_daemon "${ID}"
need_jq "${ID}"

ENV=uat-export-preconditions
CN="dcontext-${ENV}"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"
run_export() { (cd "${WORK}" && docker --context default dcontext export "${ENV}"); }
assert_no_archive() { [ -z "$(find "${WORK}" -type f -name '*.tar.zst' -print -quit 2>/dev/null)" ] || fail "${ID}" "unexpected export output: $1"; }

own_env "${ENV}"
docker dcontext create "${ENV}" >/dev/null 2>&1 || fail "${ID}" "create fixture"

out="$(run_export 2>&1)"; rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "running export accepted"
assert_contains "${out}" "not stopped" "${ID} running rejection"
assert_eq "$(docker_default inspect "${CN}" --format '{{.State.Running}}')" "true" "${ID} running container unchanged"
assert_no_archive running

docker dcontext deactivate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "deactivate fixture"
docker dcontext activate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "activate current fixture"
[ "$(docker_default inspect "${CN}" --format '{{.State.Running}}')" = "true" ] || fail "${ID}" "current fixture is not running"
docker_default stop "${CN}" >/dev/null 2>&1 || fail "${ID}" "stop current fixture"
jq '.status = "stopped"' "${ENV_DIR}/env.json" >"${WORK}/env.json.tmp" && mv "${WORK}/env.json.tmp" "${ENV_DIR}/env.json"
out="$(run_export 2>&1)"; rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "current-context export accepted"
assert_contains "${out}" "context is current" "${ID} current rejection"
assert_no_archive current
docker context use default >/dev/null 2>&1 || fail "${ID}" "restore default context"

# Guard matrix must fail before state/output work and must not reveal values.
for var in DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH; do
  case "${var}" in
    DOCKER_HOST) value="unix:///secret/override.sock" ;;
    DOCKER_CONTEXT) value="secret-context" ;;
    DOCKER_TLS_VERIFY) value="secret-tls" ;;
    DOCKER_CERT_PATH) value="/secret/certs" ;;
  esac
  out="$(cd "${WORK}" && env "${var}=${value}" docker --context default dcontext export "${ENV}" 2>&1)"; rc=$?
  [ "${rc}" -ne 0 ] || fail "${ID}" "${var} export not guarded"
  assert_contains "${out}" "${var}" "${ID} ${var} diagnostic"
  assert_not_contains "${out}" "${value}" "${ID} ${var} value leaked"
  assert_no_archive "guard-${var}"
done

# Corrupt/schema/name identity failures happen before output creation.
docker dcontext remove "${ENV}" --force >/dev/null 2>&1 || fail "${ID}" "remove running fixture"
for mutation in schema name; do
  make_env "${ENV}" "29.7.2"
  if [ "${mutation}" = schema ]; then
    jq '.schemaVersion = "999"' "${ENV_DIR}/env.json" >"${WORK}/env.json.tmp" && mv "${WORK}/env.json.tmp" "${ENV_DIR}/env.json"
  else
    jq '.name = "different"' "${ENV_DIR}/env.json" >"${WORK}/env.json.tmp" && mv "${WORK}/env.json.tmp" "${ENV_DIR}/env.json"
  fi
  out="$(run_export 2>&1)"; rc=$?
  [ "${rc}" -ne 0 ] || fail "${ID}" "${mutation} env accepted"
  assert_no_archive "${mutation}"
  rm -rf "${ENV_DIR}"
done

# Valid stopped/non-current export is the positive precondition control.
docker dcontext create "${ENV}" >/dev/null 2>&1 || fail "${ID}" "recreate valid fixture"
docker dcontext deactivate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "stop valid fixture"
docker_default run --rm -v "${ENV_DIR}/data:/data" alpine find /data -xdev -type b -delete >/dev/null 2>&1 || fail "${ID}" "remove runtime device fixture"
(cd "${WORK}" && docker --context default dcontext export "${ENV}") >/dev/null 2>&1 || fail "${ID}" "valid stopped export"
archive="$(find "${WORK}" -type f -name "${ENV}-*.tar.zst" -print -quit)"
[ -n "${archive}" ] || fail "${ID}" "valid archive missing"
assert_work_only "${archive}" "${ID}"
rm -f "${archive}"
docker dcontext remove "${ENV}" --force >/dev/null 2>&1 || fail "${ID}" "cleanup valid fixture"
assert_no_work_residue "${ID}"
pass "${ID}"
