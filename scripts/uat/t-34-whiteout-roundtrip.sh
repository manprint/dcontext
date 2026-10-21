#!/usr/bin/env bash
# t-34: overlay whiteouts survive export/import. A container inside the env
# deletes a file and replaces a directory of its image; the dind overlay
# upperdir records those as a 0:0 character device (whiteout) and a
# trusted.overlay.opaque xattr. Export used to drop both — the device as
# "hostile", the xattr as invisible without CAP_SYS_ADMIN — so the imported
# container resurrected every deleted file. The container's view must be
# identical before export and after import.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-34-whiteout-roundtrip
need_daemon "${ID}"
need_jq "${ID}"
need_cmd tar "${ID}"

ENV=uat-whiteout
CN="dcontext-${ENV}"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"
ARCHIVE=""
own_env "${ENV}"

docker dcontext create "${ENV}" >/dev/null 2>&1 || fail "${ID}" "create fixture"
docker --context "${CN}" run --name wt alpine:3 sh -c 'rm /etc/motd && rm -rf /etc/apk && mkdir /etc/apk && touch /etc/apk/new' \
  >/dev/null 2>&1 || fail "${ID}" "inner workload"

apk_view() { docker --context "${CN}" cp wt:/etc/apk - 2>/dev/null | tar -t 2>/dev/null | sort | tr '\n' ' '; }
diff_before="$(docker --context "${CN}" diff wt | sort)"
assert_contains "${diff_before}" "D /etc/motd" "${ID} fixture deletion"
apk_before="$(apk_view)"
assert_eq "${apk_before}" "apk/ apk/new " "${ID} fixture opaque directory"

docker dcontext deactivate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "stop fixture"
(cd "${WORK}" && docker --context default dcontext export "${ENV}") >/dev/null 2>"${WORK}/export.stderr" \
  || { cat "${WORK}/export.stderr" >&2; fail "${ID}" "export"; }
ARCHIVE="$(find "${WORK}" -maxdepth 2 -type f -name "${ENV}-*.tar.zst" -print -quit)"
[ -n "${ARCHIVE}" ] || fail "${ID}" "export archive missing"
assert_work_only "${ARCHIVE}" "${ID}"

docker dcontext remove "${ENV}" --force >/dev/null 2>&1 || fail "${ID}" "remove original"
docker --context default dcontext import "${ARCHIVE}" >/dev/null 2>"${WORK}/import.stderr" \
  || { cat "${WORK}/import.stderr" >&2; fail "${ID}" "import archive"; }

assert_eq "$(docker --context "${CN}" diff wt | sort)" "${diff_before}" "${ID} container diff after round trip"
docker --context "${CN}" cp wt:/etc/motd - >/dev/null 2>&1 && fail "${ID}" "deleted file resurrected: /etc/motd"
assert_eq "$(apk_view)" "${apk_before}" "${ID} opaque directory after round trip"

docker dcontext remove "${ENV}" --force >/dev/null 2>&1 || fail "${ID}" "cleanup imported fixture"
unregister_owned_fixture
rm -f "${ARCHIVE}" "${WORK}/export.stderr" "${WORK}/import.stderr"
assert_no_work_residue "${ID}" "${ENV_DIR}" "${ARCHIVE}"
pass "${ID}"
