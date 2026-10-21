#!/usr/bin/env bash
# t-22: golden export/import round trip with archive and metadata fidelity.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-22-export-import-roundtrip
need_daemon "${ID}"
need_jq "${ID}"
need_cmd tar "${ID}"
need_cmd zstd "${ID}"
need_cmd getfattr "${ID}"
need_cmd setfattr "${ID}"
need_cmd getfacl "${ID}"
need_cmd setfacl "${ID}"

ENV=uat-roundtrip
CN="dcontext-${ENV}"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"
DATA_DIR="${ENV_DIR}/data"
ARCHIVE=""

register_owned_fixture container "${CN}" context "${CN}" root_data "${ENV_DIR}"

docker dcontext create "${ENV}" >/dev/null 2>&1 || fail "${ID}" "create fixture"
docker dcontext deactivate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "stop fixture"

# Root helper creates root-owned bytes and links. Metadata fixture is chowned
# back to the test user (whatever its uid — 1001 on GitHub runners) so user.*
# and POSIX ACL xattrs can be set without sudo.
docker_default run --rm -e HOST_UID="$(id -u)" -e HOST_GID="$(id -g)" -v "${DATA_DIR}:/data" alpine sh -c '
  printf "root-owned dcontext fixture\n" >/data/root-owned.bin
  ln /data/root-owned.bin /data/root-hardlink.bin
  ln -s root-owned.bin /data/root-symlink.bin
  chmod 0640 /data/root-owned.bin
  touch -d 2024-01-02T03:04:05Z /data/root-owned.bin
  printf "metadata fixture\n" >/data/metadata.bin
  chown "${HOST_UID}:${HOST_GID}" /data/metadata.bin
  chmod 0644 /data/metadata.bin
  chmod 0777 /data
  # dind creates backingFsBlockDev as a device node. Archive policy rejects
  # devices as hostile input, so remove this runtime-only node before the
  # deterministic user-data fidelity fixture is packed.
  find /data -xdev -type b -delete
' >/dev/null 2>&1 || fail "${ID}" "root-owned fixture setup"

setfattr -n user.dcontext.test -v roundtrip "${DATA_DIR}/metadata.bin" || fail "${ID}" "user xattr setup"
setfacl -m u:nobody:r-- "${DATA_DIR}/metadata.bin" || fail "${ID}" "POSIX ACL setup"

root_sha="$(docker_default run --rm -v "${DATA_DIR}:/data:ro" alpine sha256sum /data/root-owned.bin | cut -d' ' -f1)"
meta_sha="$(sha256sum "${DATA_DIR}/metadata.bin" | cut -d' ' -f1)"
root_stat="$(docker_default run --rm -v "${DATA_DIR}:/data:ro" alpine stat -c '%a %Y %u' /data/root-owned.bin)"
read -r root_mode root_mtime root_uid <<<"${root_stat}"
meta_xattr="$(getfattr --only-values -n user.dcontext.test "${DATA_DIR}/metadata.bin" 2>/dev/null)"
meta_acl="$(getfacl -p "${DATA_DIR}/metadata.bin" | grep -E '^user:nobody:' || true)"
image_digest="$(jq -r .digest "${ENV_DIR}/env.json")"
original_image_id="$(docker_default inspect "${CN}" --format '{{.Image}}')"
original_privileged="$(docker_default inspect "${CN}" --format '{{.HostConfig.Privileged}}')"
original_network="$(docker_default inspect "${CN}" --format '{{.HostConfig.NetworkMode}}')"
original_mounts="$(docker_default inspect "${CN}" --format '{{range .Mounts}}{{.Destination}}={{.Source}};{{end}}')"

mkdir -p "${WORK}/archives"
(cd "${WORK}" && docker --context default dcontext export "${ENV}") >/dev/null 2>"${WORK}/export.stderr" || fail "${ID}" "export"
ARCHIVE="$(find "${WORK}" -maxdepth 2 -type f -name "${ENV}-*.tar.zst" -print -quit)"
[ -n "${ARCHIVE}" ] || fail "${ID}" "export archive missing"
assert_work_only "${ARCHIVE}" "${ID}"
basename "${ARCHIVE}" | grep -Eq "^${ENV}-[0-9]{8}T[0-9]{6}Z\.tar\.zst$" || fail "${ID}" "archive UTC basename"
[ "$(find "${WORK}" -maxdepth 2 -type f -name '*.tmp' | wc -l)" -eq 0 ] || fail "${ID}" "atomic temp residue"
zstd -t "${ARCHIVE}" >/dev/null || fail "${ID}" "zstd integrity"
tar --use-compress-program=zstd -tf "${ARCHIVE}" >"${WORK}/archive.list" || fail "${ID}" "PAX archive listing"
grep -qx "${ENV}/" "${WORK}/archive.list" || fail "${ID}" "single archive root"
grep -qx "${ENV}/env.json" "${WORK}/archive.list" || fail "${ID}" "env.json missing"
grep -qx "${ENV}/data/root-owned.bin" "${WORK}/archive.list" || fail "${ID}" "root-owned bytes missing"

archive_env_digest="$(tar --use-compress-program=zstd -xOf "${ARCHIVE}" "${ENV}/env.json" | jq -r .digest)"
assert_eq "${archive_env_digest}" "${image_digest}" "${ID} image digest metadata"

docker dcontext remove "${ENV}" --force >/dev/null 2>&1 || fail "${ID}" "remove original"
docker --context default dcontext import "${ARCHIVE}" >/dev/null 2>"${WORK}/import.stderr" || { cat "${WORK}/import.stderr" >&2; fail "${ID}" "import archive"; }
docker dcontext deactivate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "stop imported fixture"
# Root-owned dind data keeps restrictive directory modes. Widen only this
# fixture's top-level data directory so unprivileged assertions can inspect
# the recorded regular files and xattrs; imported metadata itself is unchanged.
docker_default run --rm -v "${DATA_DIR}:/data" alpine chmod 0777 /data >/dev/null 2>&1 || fail "${ID}" "make imported fixture inspectable"

[ "$(docker_default run --rm -v "${DATA_DIR}:/data:ro" alpine sha256sum /data/root-owned.bin | cut -d' ' -f1)" = "${root_sha}" ] || fail "${ID}" "root-owned bytes mismatch"
meta_after_sha="$(docker_default run --rm -v "${DATA_DIR}:/data:ro" alpine sha256sum /data/metadata.bin | cut -d' ' -f1)"
[ "${meta_after_sha}" = "${meta_sha}" ] || fail "${ID}" "metadata bytes mismatch"
imported_root_stat="$(docker_default run --rm -v "${DATA_DIR}:/data:ro" alpine stat -c '%a %Y %u' /data/root-owned.bin)"
read -r imported_mode imported_mtime imported_uid <<<"${imported_root_stat}"
assert_eq "${imported_mode}" "${root_mode}" "${ID} mode"
assert_eq "${imported_mtime}" "${root_mtime}" "${ID} timestamp"
assert_eq "${imported_uid}" "${root_uid}" "${ID} ownership"
assert_eq "$(getfattr --only-values -n user.dcontext.test "${DATA_DIR}/metadata.bin" 2>/dev/null)" "${meta_xattr}" "${ID} xattr"
assert_eq "$(getfacl -p "${DATA_DIR}/metadata.bin" 2>/dev/null | grep -E '^user:nobody:' || true)" "${meta_acl}" "${ID} ACL"
[ -f "${DATA_DIR}/root-hardlink.bin" ] || fail "${ID}" "hardlink missing"
[ "$(stat -c '%d:%i' "${DATA_DIR}/root-owned.bin")" = "$(stat -c '%d:%i' "${DATA_DIR}/root-hardlink.bin")" ] || fail "${ID}" "hardlink identity"
assert_eq "$(readlink "${DATA_DIR}/root-symlink.bin")" "root-owned.bin" "${ID} symlink"

imported_image="$(docker_default inspect "${CN}" --format '{{.Config.Image}}')"
imported_image_id="$(docker_default inspect "${CN}" --format '{{.Image}}')"
imported_privileged="$(docker_default inspect "${CN}" --format '{{.HostConfig.Privileged}}')"
imported_network="$(docker_default inspect "${CN}" --format '{{.HostConfig.NetworkMode}}')"
imported_mounts="$(docker_default inspect "${CN}" --format '{{range .Mounts}}{{.Destination}}={{.Source}};{{end}}')"
# One build, possibly two names: create runs the tag it resolved (e.g.
# docker:29.9-dind while the host's exact tag is unpublished) and records the
# actual version, which import runs (docker:29.9.1-dind). The image ID is the
# identity; the reference must be the one env.json implies.
assert_eq "${imported_image_id}" "${original_image_id}" "${ID} container image identity"
assert_eq "${imported_image}" "docker:$(jq -r .version "${ENV_DIR}/env.json")-dind" "${ID} container image reference"
assert_eq "${imported_privileged}" "${original_privileged}" "${ID} container privileged"
assert_eq "${imported_network}" "${original_network}" "${ID} container network mode"
if ! python3 "$(dirname "${BASH_SOURCE[0]}")/t25_mount_comparator.py" "${original_mounts}" "${imported_mounts}"; then
  fail "${ID}" "container mount source/destination pairs"
fi
assert_eq "$(jq -r .digest "${ENV_DIR}/env.json")" "${image_digest}" "${ID} imported image digest"

docker dcontext remove "${ENV}" --force >/dev/null 2>&1 || fail "${ID}" "cleanup imported fixture"
unregister_owned_fixture
rm -f "${ARCHIVE}" "${WORK}/archive.list" "${WORK}/export.stderr" "${WORK}/import.stderr"
assert_no_work_residue "${ID}" "${ENV_DIR}" "${ARCHIVE}"
pass "${ID}"
