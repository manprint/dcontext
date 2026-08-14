#!/usr/bin/env bash
# t-27: Dockerized rclone cat -> dcontext stdin import.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-27-rclone-cat-import
need_daemon "${ID}"
need_jq "${ID}"
need_cmd tar "${ID}"
need_cmd zstd "${ID}"

RCLONE_IMAGE='rclone/rclone@sha256:27ab8e572a2e048b68783ce1f27fec4a54a0c2175a3e7e54c33079c67d90fc88'
TOKEN="${ID//-}_$$_${RANDOM}"
ENV="uat-rclone-${TOKEN}"
IMPORTED_ENV="uat-rclone-imported-${TOKEN}"
CN="dcontext-${ENV}"
IMPORTED_CN="dcontext-${IMPORTED_ENV}"
RCLONE_CONTAINER="dcontext-rclone-${TOKEN}"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"
IMPORTED_DIR="${HOME}/.dcontext/environments/${IMPORTED_ENV}"
DATA_DIR="${ENV_DIR}/data"
IMPORTED_DATA_DIR="${IMPORTED_DIR}/data"
RCLONE_DIR="${WORK}/rclone"
RCLONE_CONF="${RCLONE_DIR}/rclone.conf"
RCLONE_DATA="${RCLONE_DIR}/data"
ARCHIVE="${WORK}/${ENV}-archive.tar.zst"
REMOTE_ARCHIVE="${RCLONE_DATA}/${ENV}.tar.zst"

assert_work_only "${RCLONE_DIR}" "${ID} rclone directory"
assert_work_only "${ARCHIVE}" "${ID} archive"
[ "${ENV}" != "${IMPORTED_ENV}" ] || fail "${ID}" "source/import names collided"
register_owned_fixture \
  container "${CN}" \
  container "${IMPORTED_CN}" \
  container "${RCLONE_CONTAINER}" \
  context "${CN}" \
  context "${IMPORTED_CN}" \
  root_data "${ENV_DIR}" \
  root_data "${IMPORTED_DIR}"

mkdir -p "${RCLONE_DATA}"
cat >"${RCLONE_CONF}" <<'EOF'
[local]
type = local
EOF

# Resolve and start only the pinned image. Startup/version check happens before
# any archive assertions, so an unavailable or unexpected image fails clearly.
docker_default create --name "${RCLONE_CONTAINER}" \
  -v "${RCLONE_CONF}:/config/rclone/rclone.conf:ro" \
  -v "${RCLONE_DATA}:/remote" \
  "${RCLONE_IMAGE}" serve http /remote --addr 127.0.0.1:18080 \
  >/dev/null || fail "${ID}" "create rclone container"
docker_default start "${RCLONE_CONTAINER}" >/dev/null || fail "${ID}" "start rclone container"
docker_default exec "${RCLONE_CONTAINER}" rclone version >/dev/null || fail "${ID}" "verify pinned rclone startup"
rclone_image_id="$(docker_default inspect "${RCLONE_CONTAINER}" --format '{{.Image}}')"
[ -n "${rclone_image_id}" ] || fail "${ID}" "rclone image identity missing"
rclone_exec() {
  docker_default exec "${RCLONE_CONTAINER}" rclone --config /config/rclone/rclone.conf "$@"
}

docker_default context use default >/dev/null || fail "${ID}" "restore default context before setup"
docker dcontext create "${ENV}" >/dev/null 2>&1 || fail "${ID}" "create source fixture"
docker dcontext deactivate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "deactivate source fixture"

docker_default run --rm -v "${DATA_DIR}:/data" alpine sh -c '
  printf "rclone stdin fixture bytes\n" >/data/fixture.txt
  printf "metadata-value=rclone-cat\n" >/data/fixture.meta
  find /data -xdev -type b -delete
  chmod 0777 /data
' >/dev/null 2>&1 || fail "${ID}" "write deterministic fixture"

fixture_sha="$(docker_default run --rm -v "${DATA_DIR}:/data:ro" alpine sha256sum /data/fixture.txt | cut -d' ' -f1)"
meta_value="$(docker_default run --rm -v "${DATA_DIR}:/data:ro" alpine cat /data/fixture.meta)"
[ -n "${fixture_sha}" ] || fail "${ID}" "read fixture hash"
assert_eq "${meta_value}" "metadata-value=rclone-cat" "${ID} fixture metadata"

(cd "${WORK}" && docker --context default dcontext export "${ENV}" >/dev/null) \
  || fail "${ID}" "export source archive"
exported="$(find "${WORK}" -maxdepth 1 -type f -name "${ENV}-*.tar.zst" -print -quit)"
[ -n "${exported}" ] || fail "${ID}" "export archive missing"
mv "${exported}" "${ARCHIVE}" || fail "${ID}" "stage archive"
cp "${ARCHIVE}" "${REMOTE_ARCHIVE}" || fail "${ID}" "copy archive to local remote"
assert_work_only "${REMOTE_ARCHIVE}" "${ID} remote archive"
rclone_exec lsf "local:/remote" >/dev/null || fail "${ID}" "verify local remote"

IMPORT_STDOUT="${WORK}/import.stdout"
IMPORT_STDERR="${WORK}/import.stderr"
RCLONE_STDERR="${WORK}/rclone-cat.stderr"
set +e
set -o pipefail
rclone_exec cat "local:/remote/${ENV}.tar.zst" 2>"${RCLONE_STDERR}" |
  docker --context default dcontext import --name "${IMPORTED_ENV}" \
    >"${IMPORT_STDOUT}" 2>"${IMPORT_STDERR}"
PIPE_RC=("${PIPESTATUS[@]}")
set +o pipefail
set -e
[ "${PIPE_RC[0]}" -eq 0 ] && [ "${PIPE_RC[1]}" -eq 0 ] || {
  printf 'rclone stderr:\n' >&2; sed -n '1,120p' "${RCLONE_STDERR}" >&2
  printf 'dcontext stderr:\n' >&2; sed -n '1,120p' "${IMPORT_STDERR}" >&2
  fail "${ID}" "rclone cat to stdin import"
}

docker dcontext deactivate "${IMPORTED_ENV}" >/dev/null 2>&1 || fail "${ID}" "deactivate imported fixture"
imported_name="$(jq -r .name "${IMPORTED_DIR}/env.json")"
assert_eq "${imported_name}" "${IMPORTED_ENV}" "${ID} imported environment name"
imported_sha="$(docker_default run --rm -v "${IMPORTED_DATA_DIR}:/data:ro" alpine sha256sum /data/fixture.txt | cut -d' ' -f1)"
imported_meta="$(docker_default run --rm -v "${IMPORTED_DATA_DIR}:/data:ro" alpine cat /data/fixture.meta)"
assert_eq "${imported_sha}" "${fixture_sha}" "${ID} fixture bytes"
assert_eq "${imported_meta}" "${meta_value}" "${ID} metadata bytes"

docker dcontext remove "${ENV}" --force >/dev/null 2>&1 || fail "${ID}" "remove source fixture"
docker dcontext remove "${IMPORTED_ENV}" --force >/dev/null 2>&1 || fail "${ID}" "remove imported fixture"
docker context use default >/dev/null || fail "${ID}" "restore default context"
docker_default inspect "${RCLONE_CONTAINER}" >/dev/null 2>&1 || fail "${ID}" "rclone container ownership"
docker_default rm -f "${RCLONE_CONTAINER}" >/dev/null 2>&1 || fail "${ID}" "remove rclone container"
unregister_owned_fixture
rm -f "${RCLONE_CONF}" "${ARCHIVE}" "${REMOTE_ARCHIVE}" "${IMPORT_STDOUT}" "${IMPORT_STDERR}" "${RCLONE_STDERR}"
rmdir "${RCLONE_DATA}" "${RCLONE_DIR}" 2>/dev/null || true
assert_no_work_residue "${ID}" "${ENV_DIR}" "${IMPORTED_DIR}" "${ARCHIVE}" "${REMOTE_ARCHIVE}" "${RCLONE_DIR}"
pass "${ID}"
