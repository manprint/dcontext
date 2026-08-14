#!/usr/bin/env bash
# t-28: dockerized rclone stdin import UAT.
# Verifies: rclone cat | docker dcontext import.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-28-import-rclone-to-stdin
need_daemon "${ID}"
need_jq "${ID}"
need_cmd sha256sum "${ID}"

ENV=uat-rclone-import
CN="dcontext-${ENV}"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"
DATA_DIR="${ENV_DIR}/data"
RCLONE_CONF="${WORK}/rclone.conf"
RCLONE_DATA="${WORK}/rclone-data"
ARCHIVE="${RCLONE_DATA}/backup.tar.zst"
mkdir -p "${RCLONE_DATA}"
cat >"${RCLONE_CONF}" <<'EOF'
[local]
type = local
EOF

pre_containers="$(docker_default ps -a --format '{{.Names}}' | grep '^dcontext-' | sort | wc -l)"
pre_contexts="$(docker_default context ls --format '{{.Name}}' | grep '^dcontext-' | sort | wc -l)"
register_owned_fixture container "${CN}" context "${CN}" root_data "${ENV_DIR}"

docker dcontext create "${ENV}" >/dev/null 2>&1 || fail "${ID}" "create fixture"
docker dcontext deactivate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "stop fixture"
docker_default run --rm -v "${DATA_DIR}:/data" alpine sh -c '
  chmod 0777 /data
  printf "rclone import streaming fixture data\n" >/data/fixture.bin
  chmod 0644 /data/fixture.bin
' >/dev/null 2>&1 || fail "${ID}" "fixture data setup"

expected_digest="$(jq -r .digest "${ENV_DIR}/env.json")"
expected_sha="$(sha256sum "${DATA_DIR}/fixture.bin" | cut -d' ' -f1)"

(cd "${WORK}" && docker dcontext export "${ENV}") >/dev/null 2>"${WORK}/export.stderr" \
  || fail "${ID}" "file export setup"
FILE_ARCHIVE="$(find "${WORK}" -maxdepth 1 -type f -name "${ENV}-*.tar.zst" -print -quit)"
[ -n "${FILE_ARCHIVE}" ] || fail "${ID}" "file export archive missing"
assert_work_only "${FILE_ARCHIVE}" "${ID}"
cp "${FILE_ARCHIVE}" "${ARCHIVE}" || fail "${ID}" "copy archive to rclone remote"

docker dcontext remove "${ENV}" --force >/dev/null 2>&1 || fail "${ID}" "remove original"

docker run --rm -i \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v "${RCLONE_CONF}:/conf/rclone.conf:ro" \
  -v "${RCLONE_DATA}:/data" \
  -e RCLONE_CONFIG=/conf/rclone.conf \
  rclone/rclone cat local:/data/backup.tar.zst 2>/dev/null | \
  docker dcontext import 2>/dev/null \
  || fail "${ID}" "import pipeline (rclone cat | dcontext import)"

docker dcontext deactivate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "stop imported fixture"
docker_default run --rm -v "${ENV_DIR}:/env" alpine chmod -R 0777 /env/data >/dev/null 2>&1 \
  || fail "${ID}" "make imported fixture inspectable"
assert_eq "$(jq -r .digest "${ENV_DIR}/env.json")" "${expected_digest}" "${ID} digest mismatch"
assert_eq "$(sha256sum "${DATA_DIR}/fixture.bin" | cut -d' ' -f1)" "${expected_sha}" "${ID} data sha mismatch"

docker dcontext remove "${ENV}" --force >/dev/null 2>&1 || fail "${ID}" "cleanup env"
post_containers="$(docker_default ps -a --format '{{.Names}}' | grep '^dcontext-' | sort | wc -l)"
post_contexts="$(docker_default context ls --format '{{.Name}}' | grep '^dcontext-' | sort | wc -l)"
assert_eq "${post_containers}" "${pre_containers}" "${ID} container count changed"
assert_eq "${post_contexts}" "${pre_contexts}" "${ID} context count changed"

unregister_owned_fixture
rm -f "${ARCHIVE}" "${FILE_ARCHIVE}" "${RCLONE_CONF}" "${WORK}/export.stderr"
rm -rf "${RCLONE_DATA}"
assert_no_work_residue "${ID}" "${ENV_DIR}" "${ARCHIVE}" "${FILE_ARCHIVE}"
pass "${ID}"
