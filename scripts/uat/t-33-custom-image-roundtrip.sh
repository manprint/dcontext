#!/usr/bin/env bash
# t-33: custom-image export/import roundtrip — identity + digest delta
# (CIM-18 roundtrip coverage; CIM-13 import-by-recorded-ref certified).
# SLIM t-22: asserts env.json .image/.digest equality across export→import
# and container Config.Image == the ghcr pinned ref (import's imageReference
# honors env.Image verbatim, import.go:641-646). DROPS t-22's root-owned /
# xattr / ACL / hardlink / symlink / mount-comparator fixtures — that
# metadata fidelity coverage belongs to t-22 (Pitfall 9). Skips (exit 77)
# when the run.sh PRE-FLIGHT found ghcr unreachable (D-60).
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-33-custom-image-roundtrip
need_daemon "${ID}"
need_jq "${ID}"
need_cmd tar "${ID}"
need_cmd zstd "${ID}"

# D-60 gate: ghcr-gated scenario — skip (exit 77) when the run.sh PRE-FLIGHT
# probe found ghcr unreachable. Exits BEFORE any fixture work; rc propagates
# through the lib.sh cleanup_owned_fixture EXIT trap (lib.sh:197,202) so
# run.sh records the skip.
[ "${UAT_GHCR_REACHABLE:-0}" = "1" ] || exit 77

ENV=uat-cim-roundtrip
CN="dcontext-${ENV}"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"
ARCHIVE=""

# Register BEFORE create (Pitfall 6): a mid-scenario assertion failure must
# not leak the daemon-side container onto the host.
own_env "${ENV}"

docker dcontext create --custom-image dind-official-full "${ENV}" >/dev/null 2>&1 || fail "${ID}" "create fixture"
ej="${ENV_DIR}/env.json"
image_ref="$(jq -r .image "${ej}")"
image_digest="$(jq -r .digest "${ej}")"
assert_eq "${image_ref}" "ghcr.io/manprint/dind-official-full:1.2.2" "${ID} env.json image"
jq -e '.digest | startswith("sha256:")' "${ej}" >/dev/null || fail "${ID}" "env.json digest missing sha256 prefix"
docker dcontext deactivate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "stop fixture"

mkdir -p "${WORK}/archives"
(cd "${WORK}" && docker --context default dcontext export "${ENV}") >/dev/null 2>"${WORK}/export.stderr" || fail "${ID}" "export"
ARCHIVE="$(find "${WORK}" -maxdepth 2 -type f -name "${ENV}-*.tar.zst" -print -quit)"
[ -n "${ARCHIVE}" ] || fail "${ID}" "export archive missing"
assert_work_only "${ARCHIVE}" "${ID}"
zstd -t "${ARCHIVE}" >/dev/null || fail "${ID}" "zstd integrity"
tar --use-compress-program=zstd -tf "${ARCHIVE}" | grep -qx "${ENV}/env.json" || fail "${ID}" "env.json missing in archive"

# Archive env.json identity+digest equality with the live env (t-22:71-72
# pattern extended with the custom delta).
archive_env_image="$(tar --use-compress-program=zstd -xOf "${ARCHIVE}" "${ENV}/env.json" | jq -r .image)"
archive_env_digest="$(tar --use-compress-program=zstd -xOf "${ARCHIVE}" "${ENV}/env.json" | jq -r .digest)"
assert_eq "${archive_env_image}" "${image_ref}" "${ID} archive env.json image"
assert_eq "${archive_env_digest}" "${image_digest}" "${ID} archive env.json digest"

docker dcontext remove "${ENV}" --force >/dev/null 2>&1 || fail "${ID}" "remove original"
docker --context default dcontext import "${ARCHIVE}" >/dev/null 2>"${WORK}/import.stderr" || { cat "${WORK}/import.stderr" >&2; fail "${ID}" "import archive"; }

# Post-import identity asserts (t-22:96,100,106 pattern + NEW image): import
# re-verifies the digest against RepoDigests (import.go:620-636) — pinned tag
# ⇒ same manifest ⇒ deterministic.
assert_eq "$(jq -r .image "${ej}")" "${image_ref}" "${ID} imported env.json image"
assert_eq "$(jq -r .digest "${ej}")" "${image_digest}" "${ID} imported env.json digest"
imported_image="$(docker_default inspect "${CN}" --format '{{.Config.Image}}')"
assert_eq "${imported_image}" "${image_ref}" "${ID} container Config.Image"

docker dcontext remove "${ENV}" --force >/dev/null 2>&1 || fail "${ID}" "cleanup imported fixture"
unregister_owned_fixture
rm -f "${ARCHIVE}" "${WORK}/export.stderr" "${WORK}/import.stderr"
assert_no_work_residue "${ID}" "${ENV_DIR}" "${ARCHIVE}"
pass "${ID}"