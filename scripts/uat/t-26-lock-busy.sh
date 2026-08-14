#!/usr/bin/env bash
# t-26: real cross-process per-environment flock contention with global lock
# availability and absent-root safety.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-26-lock-busy
need_daemon "${ID}"
need_cmd python3 "${ID}"

ENV=lock-busy
LOCK_DIR="${HOME}/.dcontext/locks"
LOCK_PATH="${LOCK_DIR}/${ENV}.lock"
READY="${WORK}/lock-holder.ready"
ARCHIVE="${WORK}/lock-busy.tar.zst"
mkdir -p "${LOCK_DIR}"

# Absent-root path may create state/lock parents, but never environments.
rm -rf "${HOME}/.dcontext/environments"
set +e
timeout 5s docker_default dcontext remove "absent-root" --force >"${WORK}/absent.stdout" 2>&1
absent_rc=$?
set -e
[ "${absent_rc}" -ne 0 ] || fail "${ID}" "remove absent root unexpectedly succeeded"
[ ! -e "${HOME}/.dcontext/environments" ] || fail "${ID}" "lock setup created environments root"
[ -d "${HOME}/.dcontext/locks" ] || fail "${ID}" "lock parent missing"
rm -rf "${HOME}/.dcontext"

mkdir -p "${LOCK_DIR}"
python3 -u - "${LOCK_PATH}" "${READY}" <<'PY' &
import fcntl, sys, time
path, marker = sys.argv[1:]
f = open(path, "a+")
fcntl.flock(f, fcntl.LOCK_EX)
open(marker, "w").close()
try:
    time.sleep(30)
finally:
    fcntl.flock(f, fcntl.LOCK_UN); f.close()
PY
holder_pid=$!
for _ in $(seq 1 50); do [ -f "${READY}" ] && break; sleep 0.1; done
[ -f "${READY}" ] || fail "${ID}" "lock holder did not start"

# Per-environment holder does not retain global reservation.
python3 - "${HOME}/.dcontext/.lock" <<'PY' || fail "${ID}" "global reservation unavailable while per-env lock held"
import fcntl, sys
f = open(sys.argv[1], "a+")
fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB)
PY

make_archive() {
  python3 - "${ARCHIVE}.tar" <<'PY'
import io, json, os, sys, tarfile
out = sys.argv[1]
env = {"schemaVersion":"1", "name":"lock-busy", "version":"29.7.2", "createdAt":"2026-08-13T08:00:00Z", "status":"stopped", "digest":"sha256:" + "0"*64}
def add(tf, name, typ, data=b""):
    t = tarfile.TarInfo(name); t.type = typ; t.mode = 0o644; t.uid = os.getuid(); t.gid = os.getgid(); t.size = len(data) if typ == tarfile.REGTYPE else 0
    tf.addfile(t, io.BytesIO(data) if data else None)
with tarfile.open(out, "w", format=tarfile.PAX_FORMAT) as tf:
    add(tf, "lock-busy/", tarfile.DIRTYPE); add(tf, "lock-busy/env.json", tarfile.REGTYPE, json.dumps(env).encode())
PY
  zstd -q -f "${ARCHIVE}.tar" -o "${ARCHIVE}"; rm -f "${ARCHIVE}.tar"
}
make_archive

for command in create activate deactivate remove export import; do
  case "${command}" in
    create) args=(create "${ENV}") ;;
    activate) args=(activate "${ENV}") ;;
    deactivate) args=(deactivate "${ENV}") ;;
    remove) args=(remove "${ENV}" --force) ;;
    export) args=(export "${ENV}") ;;
    import) args=(import "${ARCHIVE}") ;;
  esac
  set +e
  if [ "${command}" = export ]; then
    out="$(timeout 5s bash -c 'cd "$1" && docker --context default dcontext export "$2"' _ "${WORK}" "${ENV}" 2>&1)"
  else
    out="$(timeout 5s docker --context default dcontext "${args[@]}" 2>&1)"
  fi
  rc=$?
  set -e
  [ "${rc}" -ne 0 ] || fail "${ID}" "${command} succeeded while lock held"
  assert_contains "${out}" "environment '${ENV}' is busy" "${ID} ${command} busy text"
  assert_not_contains "${out}" "secret" "${ID} ${command} secret leakage"
done

kill "${holder_pid}" 2>/dev/null || true
wait "${holder_pid}" 2>/dev/null || true
rm -f "${ARCHIVE}" "${READY}" "${WORK}/absent.stdout"
rm -rf "${HOME}/.dcontext"
assert_no_work_residue "${ID}"
pass "${ID}"
