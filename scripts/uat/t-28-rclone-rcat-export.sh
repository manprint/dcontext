#!/usr/bin/env bash
# t-28: dcontext stdout export -> Dockerized rclone rcat -> stdin import.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-28-rclone-rcat-export
need_daemon "${ID}"
need_jq "${ID}"
need_cmd tar "${ID}"
need_cmd zstd "${ID}"

RCLONE_IMAGE='rclone/rclone@sha256:27ab8e572a2e048b68783ce1f27fec4a54a0c2175a3e7e54c33079c67d90fc88'
TOKEN="${ID//-}_$$_${RANDOM}"
ENV="uat-rclone-export-${TOKEN}"
IMPORTED_ENV="uat-rclone-exported-${TOKEN}"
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
ARCHIVE="${WORK}/${ENV}.tar.zst"
REMOTE_ARCHIVE="${RCLONE_DATA}/${ENV}.tar.zst"
READBACK="${WORK}/readback.tar.zst"
EXPORT_STDERR="${WORK}/export.stderr"
RCLONE_STDERR="${WORK}/rclone-rcat.stderr"
IMPORT_STDERR="${WORK}/import.stderr"

assert_work_only "${RCLONE_DIR}" "${ID} rclone directory"
assert_work_only "${ARCHIVE}" "${ID} archive"
assert_work_only "${READBACK}" "${ID} readback archive"
[ "${ENV}" != "${IMPORTED_ENV}" ] || fail "${ID}" "source/import names collided"
register_owned_fixture \
  container "${CN}" container "${IMPORTED_CN}" container "${RCLONE_CONTAINER}" \
  context "${CN}" context "${IMPORTED_CN}" \
  root_data "${ENV_DIR}" root_data "${IMPORTED_DIR}"

mkdir -p "${RCLONE_DATA}"
cat >"${RCLONE_CONF}" <<'EOF'
[local]
type = local
EOF

docker_default create --name "${RCLONE_CONTAINER}" \
  -v "${RCLONE_CONF}:/config/rclone/rclone.conf:ro" \
  -v "${RCLONE_DATA}:/remote" \
  "${RCLONE_IMAGE}" serve http /remote --addr 127.0.0.1:18080 \
  >/dev/null || fail "${ID}" "create rclone container"
docker_default start "${RCLONE_CONTAINER}" >/dev/null || fail "${ID}" "start rclone container"
docker_default exec "${RCLONE_CONTAINER}" rclone version >/dev/null || fail "${ID}" "verify pinned rclone startup"
rclone_exec() {
  docker_default exec "${RCLONE_CONTAINER}" rclone --config /config/rclone/rclone.conf "$@"
}

docker_default context use default >/dev/null || fail "${ID}" "restore default context before setup"
docker dcontext create "${ENV}" >/dev/null 2>&1 || fail "${ID}" "create source fixture"
docker dcontext deactivate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "deactivate source fixture"
docker_default run --rm -v "${DATA_DIR}:/data" alpine sh -c '
  printf "rclone stdout fixture bytes\n" >/data/fixture.txt
  printf "metadata-value=rclone-rcat\n" >/data/fixture.meta
  find /data -xdev -type b -delete
  chmod 0777 /data
' >/dev/null 2>&1 || fail "${ID}" "write deterministic fixture"

fixture_sha="$(docker_default run --rm -v "${DATA_DIR}:/data:ro" alpine sha256sum /data/fixture.txt | cut -d' ' -f1)"
meta_value="$(docker_default run --rm -v "${DATA_DIR}:/data:ro" alpine cat /data/fixture.meta)"
[ -n "${fixture_sha}" ] || fail "${ID}" "read fixture hash"
assert_eq "${meta_value}" "metadata-value=rclone-rcat" "${ID} fixture metadata"

set +e
set -o pipefail
docker --context default dcontext export --stdout "${ENV}" 2>"${EXPORT_STDERR}" |
  docker_default exec -i "${RCLONE_CONTAINER}" rclone --config /config/rclone/rclone.conf rcat "local:/remote/${ENV}.tar.zst" \
  2>"${RCLONE_STDERR}"
PIPE_RC=("${PIPESTATUS[@]}")
set +o pipefail
set -e
if [ "${PIPE_RC[0]}" -ne 0 ] || [ "${PIPE_RC[1]}" -ne 0 ]; then
  printf 'dcontext stderr:\n'; sed -n '1,120p' "${EXPORT_STDERR}" >&2
  printf 'rclone stderr:\n'; sed -n '1,120p' "${RCLONE_STDERR}" >&2
  fail "${ID}" "stdout export to rclone rcat"
fi

rclone_exec cat "local:/remote/${ENV}.tar.zst" >"${READBACK}" 2>"${RCLONE_STDERR}" || fail "${ID}" "read back rclone archive"
zstd -t "${READBACK}" >/dev/null || fail "${ID}" "readback zstd integrity"
tar --use-compress-program=zstd -tf "${READBACK}" >"${WORK}/archive.list" || fail "${ID}" "readback tar integrity"
grep -qx "${ENV}/" "${WORK}/archive.list" || fail "${ID}" "archive root"
grep -qx "${ENV}/env.json" "${WORK}/archive.list" || fail "${ID}" "archive metadata"
grep -qx "${ENV}/data/fixture.txt" "${WORK}/archive.list" || fail "${ID}" "archive fixture"

docker dcontext remove "${ENV}" --force >/dev/null 2>&1 || fail "${ID}" "remove source fixture"
set +e
set -o pipefail
docker_default exec "${RCLONE_CONTAINER}" rclone --config /config/rclone/rclone.conf cat "local:/remote/${ENV}.tar.zst" 2>"${RCLONE_STDERR}" |
  docker dcontext import --name "${IMPORTED_ENV}" >"${WORK}/import.stdout" 2>"${IMPORT_STDERR}"
PIPE_RC=("${PIPESTATUS[@]}")
set +o pipefail
set -e
[ "${PIPE_RC[0]}" -eq 0 ] && [ "${PIPE_RC[1]}" -eq 0 ] || fail "${ID}" "rclone readback to stdin import"

docker dcontext deactivate "${IMPORTED_ENV}" >/dev/null 2>&1 || fail "${ID}" "deactivate imported fixture"
assert_eq "$(jq -r .name "${IMPORTED_DIR}/env.json")" "${IMPORTED_ENV}" "${ID} imported name"
imported_sha="$(docker_default run --rm -v "${IMPORTED_DATA_DIR}:/data:ro" alpine sha256sum /data/fixture.txt | cut -d' ' -f1)"
imported_meta="$(docker_default run --rm -v "${IMPORTED_DATA_DIR}:/data:ro" alpine cat /data/fixture.meta)"
assert_eq "${imported_sha}" "${fixture_sha}" "${ID} fixture bytes"
assert_eq "${imported_meta}" "${meta_value}" "${ID} metadata bytes"

docker dcontext remove "${IMPORTED_ENV}" --force >/dev/null 2>&1 || fail "${ID}" "remove imported fixture"
docker context use default >/dev/null || fail "${ID}" "restore default context"
docker_default rm -f "${RCLONE_CONTAINER}" >/dev/null 2>&1 || fail "${ID}" "remove rclone container"
unregister_owned_fixture
rm -f "${RCLONE_CONF}" "${ARCHIVE}" "${READBACK}" "${WORK}/archive.list" "${EXPORT_STDERR}" "${RCLONE_STDERR}" "${IMPORT_STDERR}" "${WORK}/import.stdout"
rmdir "${RCLONE_DATA}" "${RCLONE_DIR}" 2>/dev/null || true
root_clean "${RCLONE_DIR}"
assert_no_work_residue "${ID}" "${ENV_DIR}" "${IMPORTED_DIR}" "${ARCHIVE}" "${READBACK}" "${RCLONE_DIR}"
pass "${ID}"
