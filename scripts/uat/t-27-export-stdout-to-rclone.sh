#!/usr/bin/env bash
# t-27: dockerized rclone stdin/stdout full round-trip UAT.
# Verifies: export --stdout | rclone rcat → rclone cat | import.
# Satisfies TST-01, TST-02, TST-03, TST-04.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-27-export-stdout-to-rclone
need_daemon "${ID}"
need_jq "${ID}"
need_cmd sha256sum "${ID}"
need_cmd zstd "${ID}"

ENV=uat-rclone-roundtrip
CN="dcontext-${ENV}"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"
DATA_DIR="${ENV_DIR}/data"

# rclone local remote setup (D-03: under WORK/rclone-data)
RCLONE_CONF="${WORK}/rclone.conf"
RCLONE_DATA="${WORK}/rclone-data"
ARCHIVE="${RCLONE_DATA}/backup.tar.zst"
mkdir -p "${RCLONE_DATA}"
cat >"${RCLONE_CONF}" <<'EOF'
[local]
type = local
EOF

# PRE: snapshot host-invariant (D-09, D-10)
pre_containers="$(docker_default ps -a --format '{{.Names}}' | grep '^dcontext-' | sort | wc -l)"
pre_contexts="$(docker_default context ls --format '{{.Name}}' | grep '^dcontext-' | sort | wc -l)"

# Fixture ownership registration (D-12)
register_owned_fixture container "${CN}" context "${CN}" root_data "${ENV_DIR}"

# Setup fixture
docker dcontext create "${ENV}" >/dev/null 2>&1 || fail "${ID}" "create fixture"
docker dcontext deactivate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "stop fixture"

# Fixture data via root helper (t-22 pattern)
docker_default run --rm -v "${DATA_DIR}:/data" alpine sh -c '
  chmod 0777 /data
  printf "rclone streaming fixture data\n" >/data/fixture.bin
  printf "second payload file\n" >/data/payload2.bin
  chmod 0644 /data/fixture.bin /data/payload2.bin
' >/dev/null 2>&1 || fail "${ID}" "fixture data setup"

# Snapshot expected values (D-07, D-08)
expected_digest="$(jq -r .digest "${ENV_DIR}/env.json")"
expected_fixture_sha="$(sha256sum "${DATA_DIR}/fixture.bin" | cut -d' ' -f1)"
expected_payload_sha="$(sha256sum "${DATA_DIR}/payload2.bin" | cut -d' ' -f1)"

# rclone sidecar run args (D-01: host docker socket + WORK mount)
RCLONE_RUN="docker run --rm -i \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v ${RCLONE_CONF}:/conf/rclone.conf:ro \
  -v ${RCLONE_DATA}:/data \
  -e RCLONE_CONFIG=/conf/rclone.conf \
  rclone/rclone"

# D-04: Export pipeline — docker dcontext export --stdout | rclone rcat
docker dcontext export --stdout "${ENV}" 2>/dev/null | \
  ${RCLONE_RUN} rcat local:/data/backup.tar.zst 2>/dev/null \
  || fail "${ID}" "export pipeline (dcontext export --stdout | rclone rcat)"

# Verify remote archive exists and is valid
[ -f "${ARCHIVE}" ] || fail "${ID}" "rclone remote archive missing"
# rclone container writes as root; fix perms for host-side verification
docker_default run --rm -v "${RCLONE_DATA}:/d" alpine chmod 0644 /d/backup.tar.zst >/dev/null 2>&1 || true
assert_work_only "${ARCHIVE}" "${ID}"
zstd -t "${ARCHIVE}" >/dev/null || fail "${ID}" "zstd integrity"

# D-05: Import pipeline — rclone cat | docker dcontext import
docker dcontext remove "${ENV}" --force >/dev/null 2>&1 || fail "${ID}" "remove original for re-import"

${RCLONE_RUN} cat local:/data/backup.tar.zst 2>/dev/null | \
  docker dcontext import 2>/dev/null \
  || fail "${ID}" "import pipeline (rclone cat | dcontext import)"

docker dcontext deactivate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "stop imported fixture"
docker_default run --rm -v "${ENV_DIR}:/env" alpine chmod -R 0777 /env/data >/dev/null 2>&1 \
  || fail "${ID}" "make imported fixture inspectable"

# D-07: env.json digest equality
assert_eq "$(jq -r .digest "${ENV_DIR}/env.json")" "${expected_digest}" "${ID} env.json digest mismatch (D-07)"

# D-08: data file sha256 equality
assert_eq "$(sha256sum "${DATA_DIR}/fixture.bin" | cut -d' ' -f1)" "${expected_fixture_sha}" "${ID} fixture.bin sha256 mismatch (D-08)"
assert_eq "$(sha256sum "${DATA_DIR}/payload2.bin" | cut -d' ' -f1)" "${expected_payload_sha}" "${ID} payload2.bin sha256 mismatch (D-08)"

# Remove imported fixture before host-invariant check; it is owned test state,
# not post-test residue.
docker dcontext remove "${ENV}" --force >/dev/null 2>&1 || fail "${ID}" "cleanup env"

# D-10: Host invariant — dcontext-* container/context count unchanged
post_containers="$(docker_default ps -a --format '{{.Names}}' | grep '^dcontext-' | sort | wc -l)"
post_contexts="$(docker_default context ls --format '{{.Name}}' | grep '^dcontext-' | sort | wc -l)"
assert_eq "${post_containers}" "${pre_containers}" "${ID} dcontext-* container count changed (D-10)"
assert_eq "${post_contexts}" "${pre_contexts}" "${ID} dcontext-* context count changed (D-10)"

# Cleanup
unregister_owned_fixture
rm -f "${ARCHIVE}" "${RCLONE_CONF}"
rm -rf "${RCLONE_DATA}"
assert_no_work_residue "${ID}" "${ENV_DIR}" "${ARCHIVE}"
pass "${ID}"
