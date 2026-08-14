#!/usr/bin/env bash
# t-25: force import current-context switch-away and rollback after readiness
# failure caused by a WORK-owned loopback port holder.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ID=t-25-import-force-rollback
need_daemon "${ID}"
need_jq "${ID}"
need_cmd python3 "${ID}"

ENV=uat-force-rollback
CN="dcontext-${ENV}"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"
ARCHIVE=""
FAULT_ARCHIVE=""

register_owned_fixture container "${CN}" context "${CN}" root_data "${ENV_DIR}"

docker dcontext create "${ENV}" >/dev/null 2>&1 || fail "${ID}" "create old fixture"
docker dcontext deactivate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "stop old fixture"
docker_default run --rm -v "${ENV_DIR}/data:/data" alpine find /data -xdev -type b -delete >/dev/null 2>&1 || fail "${ID}" "remove runtime device fixture"
(cd "${WORK}" && docker --context default dcontext export "${ENV}") >/dev/null 2>&1 || fail "${ID}" "export old fixture"
ARCHIVE="$(find "${WORK}" -type f -name "${ENV}-*.tar.zst" -print -quit)"
[ -n "${ARCHIVE}" ] || fail "${ID}" "old archive missing"
assert_work_only "${ARCHIVE}" "${ID}"

# Build a valid sibling archive with the recorded image/filesystem identity but
# a deliberately invalid server certificate. This deterministic readiness fault
# avoids depending on Docker's host-network bind error wording while the holder
# below still reserves the old recorded loopback port in WORK.
FAULT_ARCHIVE="${WORK}/${ENV}-fault.tar.zst"
python3 - "${ARCHIVE}" "${FAULT_ARCHIVE}" <<'PY' || fail "${ID}" "fault archive construction"
import io, json, subprocess, sys, tarfile
source, target = sys.argv[1:]
reader = subprocess.Popen(["zstd", "-q", "-dc", source], stdout=subprocess.PIPE)
writer = subprocess.Popen(["zstd", "-q", "-o", target], stdin=subprocess.PIPE)
try:
    with tarfile.open(fileobj=reader.stdout, mode="r|") as src, tarfile.open(fileobj=writer.stdin, mode="w|", format=tarfile.PAX_FORMAT) as dst:
        for member in src:
            data = None
            if member.isfile():
                data = src.extractfile(member).read()
            if member.name == "uat-force-rollback/certs/server/cert.pem":
                data = b"invalid-server-certificate\n"
                member.size = len(data)
            dst.addfile(member, io.BytesIO(data) if data is not None else None)
finally:
    reader.stdout.close()
    reader.wait()
    writer.stdin.close()
    writer.wait()
if reader.returncode or writer.returncode:
    raise SystemExit(1)
PY
assert_work_only "${FAULT_ARCHIVE}" "${ID}"

docker dcontext activate "${ENV}" >/dev/null 2>&1 || fail "${ID}" "activate current target"
port="$(jq -r .port "${ENV_DIR}/env.json")"
old_image="$(docker_default inspect "${CN}" --format '{{.Config.Image}}')"
old_privileged="$(docker_default inspect "${CN}" --format '{{.HostConfig.Privileged}}')"
old_network="$(docker_default inspect "${CN}" --format '{{.HostConfig.NetworkMode}}')"
old_mounts="$(docker_default inspect "${CN}" --format '{{range .Mounts}}{{.Destination}}={{.Source}};{{end}}')"
docker --context default stop "${CN}" >/dev/null 2>&1 || fail "${ID}" "stop old target while retaining current context"
jq '.status = "stopped"' "${ENV_DIR}/env.json" >"${WORK}/env.json.tmp" && mv "${WORK}/env.json.tmp" "${ENV_DIR}/env.json"
old_env_state="$(sha256sum "${ENV_DIR}/env.json" | cut -d' ' -f1)"

holder_ready="${WORK}/port-holder.ready"
python3 -u - "${port}" "${holder_ready}" <<'PY' &
import socket, sys
port, marker = int(sys.argv[1]), sys.argv[2]
s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind(("127.0.0.1", port)); s.listen(1)
open(marker, "w").close()
s.settimeout(20)
try:
    conn, _ = s.accept()
    conn.close()
except socket.timeout:
    pass
s.close()
PY
holder_pid=$!
for _ in $(seq 1 50); do [ -f "${holder_ready}" ] && break; sleep 0.1; done
[ -f "${holder_ready}" ] || fail "${ID}" "port holder did not start"

set +e
timeout 90s docker --context default dcontext import --force "${FAULT_ARCHIVE}" >"${WORK}/force.stdout" 2>"${WORK}/force.stderr"
rc=$?
set -e
[ "${rc}" -ne 0 ] || fail "${ID}" "forced import unexpectedly succeeded"
wait "${holder_pid}" 2>/dev/null || true

# Rollback must restore original filesystem, running container/config, context,
# and current context after the target context was switched away.
after_env_state="$(sha256sum "${ENV_DIR}/env.json" | cut -d' ' -f1)"
assert_eq "${after_env_state}" "${old_env_state}" "${ID} old env.json rollback"
assert_eq "$(docker context show)" "${CN}" "${ID} current context rollback"
assert_eq "$(docker_default inspect "${CN}" --format '{{.State.Running}}')" "false" "${ID} old container stopped rollback"
assert_eq "$(docker_default inspect "${CN}" --format '{{.Config.Image}}')" "${old_image}" "${ID} container rollback image"
assert_eq "$(docker_default inspect "${CN}" --format '{{.HostConfig.Privileged}}')" "${old_privileged}" "${ID} container rollback privileged"
assert_eq "$(docker_default inspect "${CN}" --format '{{.HostConfig.NetworkMode}}')" "${old_network}" "${ID} container rollback network"
after_mounts="$(docker_default inspect "${CN}" --format '{{range .Mounts}}{{.Destination}}={{.Source}};{{end}}')"
if ! python3 "${SCRIPT_DIR}/t25_mount_comparator.py" "${old_mounts}" "${after_mounts}"; then
  fail "${ID}" "container rollback mount source/destination pairs"
fi
assert_eq "$(jq -r .status "${ENV_DIR}/env.json")" "stopped" "${ID} env state rollback"
docker_default context ls --format '{{.Name}}' | grep -qx "${CN}" || fail "${ID}" "old context missing after rollback"

grep -Eiq 'wait|ready|port|rollback' "${WORK}/force.stderr" || fail "${ID}" "forced failure diagnostic missing"
find "${WORK}" -maxdepth 1 -type f -name '*import*' -o -name '*backup*' | grep -q . && fail "${ID}" "stage/backup residue"
docker_default ps -a --filter name=dcontext- --format '{{.Names}}' | grep -q '^dcontext-.*helper' && fail "${ID}" "helper container residue"

docker dcontext remove "${ENV}" --force >/dev/null 2>&1 || fail "${ID}" "cleanup rollback fixture"
unregister_owned_fixture
rm -f "${ARCHIVE}" "${FAULT_ARCHIVE}" "${holder_ready}" "${WORK}/force.stdout" "${WORK}/force.stderr"
assert_no_work_residue "${ID}"
pass "${ID}"
