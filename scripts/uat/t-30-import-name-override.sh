#!/usr/bin/env bash
# t-30: `import --name <other>` end-to-end (cmd/dcontext/import.go).
# The override was only ever exercised by unit fakes (import_test.go sets
# source.OverrideName directly) and a flag-registration assertion; nothing
# proved that the real CLI renames the environment consistently across all four
# places a name appears — env dir, env.json, container, context — nor that an
# invalid override is rejected before touching state. Asserts:
#   * imported under the new name, data bytes intact;
#   * the archive's original name exists nowhere afterwards;
#   * an invalid override fails with the create-time validator's message and
#     leaves the registry untouched (guard/validate precede extraction);
#   * overriding onto an occupied name is refused without --force.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-30-import-name-override
need_daemon "${ID}"
need_jq "${ID}"

SRC=uat-name-origin
DST=uat-name-target
SRC_CN="dcontext-${SRC}"
DST_CN="dcontext-${DST}"
SRC_DIR="${HOME}/.dcontext/environments/${SRC}"
DST_DIR="${HOME}/.dcontext/environments/${DST}"

register_owned_fixture \
  container "${SRC_CN}" context "${SRC_CN}" root_data "${SRC_DIR}" \
  container "${DST_CN}" context "${DST_CN}" root_data "${DST_DIR}"

docker dcontext create "${SRC}" >/dev/null 2>&1 || fail "${ID}" "create fixture"
docker dcontext deactivate "${SRC}" >/dev/null 2>&1 || fail "${ID}" "stop fixture"

# Marker bytes prove the payload followed the rename. The device node dind
# leaves behind is runtime-only and rejected by archive policy, so drop it.
docker_default run --rm -v "${SRC_DIR}/data:/data" alpine sh -c '
  printf "name-override payload\n" >/data/marker.bin
  find /data -xdev -type b -delete
' >/dev/null 2>&1 || fail "${ID}" "payload fixture setup"
marker_sha="$(docker_default run --rm -v "${SRC_DIR}/data:/data:ro" alpine sha256sum /data/marker.bin | cut -d' ' -f1)"

(cd "${WORK}" && docker --context default dcontext export "${SRC}") >/dev/null 2>&1 || fail "${ID}" "export"
ARCHIVE="$(find "${WORK}" -maxdepth 1 -type f -name "${SRC}-*.tar.zst" -print -quit)"
[ -n "${ARCHIVE}" ] || fail "${ID}" "export archive missing"
assert_work_only "${ARCHIVE}" "${ID}"
archive_sha_before="$(sha256sum "${ARCHIVE}" | cut -d' ' -f1)"

docker dcontext remove "${SRC}" --force >/dev/null 2>&1 || fail "${ID}" "remove original"

# --- invalid override: rejected by the create-time validator, no mutation ----
out="$(docker --context default dcontext import --name UPPER "${ARCHIVE}" 2>&1)"
rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "invalid --name must exit non-zero"
assert_contains "${out}" "invalid environment name" "${ID} invalid --name message"
[ ! -e "${DST_DIR}" ] || fail "${ID}" "invalid --name created ${DST_DIR}"
[ ! -e "${SRC_DIR}" ] || fail "${ID}" "invalid --name created ${SRC_DIR}"
assert_eq "$(sha256sum "${ARCHIVE}" | cut -d' ' -f1)" "${archive_sha_before}" "${ID} invalid --name mutated the archive"

# --- valid override: renamed consistently across all four surfaces -----------
docker --context default dcontext import --name "${DST}" "${ARCHIVE}" >/dev/null 2>&1 \
  || fail "${ID}" "import with --name"

[ -f "${DST_DIR}/env.json" ] || fail "${ID}" "renamed env.json missing at ${DST_DIR}"
assert_eq "$(jq -r .name "${DST_DIR}/env.json")" "${DST}" "${ID} env.json name"
docker_default inspect "${DST_CN}" >/dev/null 2>&1 || fail "${ID}" "renamed container ${DST_CN} missing"
docker context ls --format '{{.Name}}' | grep -qx "${DST_CN}" || fail "${ID}" "renamed context ${DST_CN} missing"

# The archive's original name must survive nowhere.
[ ! -e "${SRC_DIR}" ] || fail "${ID}" "original env dir ${SRC_DIR} resurrected"
docker_default inspect "${SRC_CN}" >/dev/null 2>&1 && fail "${ID}" "original container ${SRC_CN} resurrected"
docker context ls --format '{{.Name}}' | grep -qx "${SRC_CN}" && fail "${ID}" "original context ${SRC_CN} resurrected"

# Payload followed the rename byte for byte.
docker_default run --rm -v "${DST_DIR}/data:/data" alpine chmod 0777 /data >/dev/null 2>&1 \
  || fail "${ID}" "make imported data inspectable"
assert_eq "$(docker_default run --rm -v "${DST_DIR}/data:/data:ro" alpine sha256sum /data/marker.bin | cut -d' ' -f1)" \
  "${marker_sha}" "${ID} payload bytes after rename"

# The renamed environment is a first-class registry entry.
assert_contains "$(docker dcontext list -q)" "${DST}" "${ID} renamed env is listed"

# --- override onto an occupied name is refused without --force ---------------
out="$(docker --context default dcontext import --name "${DST}" "${ARCHIVE}" 2>&1)"
rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "override onto an existing environment must be refused"
assert_contains "${out}" "already exists" "${ID} occupied-name message"
assert_eq "$(jq -r .name "${DST_DIR}/env.json")" "${DST}" "${ID} refused import left env.json intact"

docker dcontext remove "${DST}" --force >/dev/null 2>&1 || fail "${ID}" "cleanup renamed fixture"
unregister_owned_fixture
rm -f "${ARCHIVE}"
assert_no_work_residue "${ID}" "${SRC_DIR}" "${DST_DIR}" "${ARCHIVE}"
pass "${ID}"
