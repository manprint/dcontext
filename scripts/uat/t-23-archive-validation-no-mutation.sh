#!/usr/bin/env bash
# t-23: hostile/corrupt archive validation fails before any mutation.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-23-archive-validation-no-mutation
need_daemon "${ID}"
need_jq "${ID}"
need_cmd zstd "${ID}"
need_cmd python3 "${ID}"

CASE_DIR="${WORK}/cases"
mkdir -p "${CASE_DIR}"

make_archive() {
  local out="$1" kind="$2"
  python3 - "${out}" "${kind}" <<'PY'
import io, json, os, stat, sys, tarfile
out, kind = sys.argv[1:]

root = "archive-case"
env = {"schemaVersion":"1", "name":root, "version":"29.7.2", "createdAt":"2026-08-13T08:00:00Z", "status":"stopped", "digest":"sha256:" + "0"*64}

def info(name, mode=0o644, typ=tarfile.REGTYPE, data=b"", link=""):
    t = tarfile.TarInfo(name)
    t.mode = mode
    t.uid = os.getuid()
    t.gid = os.getgid()
    t.type = typ
    t.linkname = link
    t.size = len(data) if typ == tarfile.REGTYPE else 0
    return t, data

entries = [info(root + "/", typ=tarfile.DIRTYPE), info(root + "/env.json", data=json.dumps(env).encode())]
if kind == "traversal": entries.append(info(root + "/../outside", data=b"x"))
elif kind == "absolute": entries.append(info("/absolute", data=b"x"))
elif kind == "symlink": entries.append(info(root + "/escape", typ=tarfile.SYMTYPE, link="../../outside"))
elif kind == "future-hardlink": entries.append(info(root + "/later-link", typ=tarfile.LNKTYPE, link=root + "/later"))
elif kind == "device":
    # 1:3 is a real device (/dev/null); a 0:0 char device is an overlay
    # whiteout, which archives legitimately carry.
    dev, data = info(root + "/device", typ=tarfile.CHRTYPE)
    dev.devmajor, dev.devminor = 1, 3
    entries.append((dev, data))
elif kind == "fifo": entries.append(info(root + "/fifo", typ=tarfile.FIFOTYPE))
elif kind == "duplicate-root": entries.append(info(root + "/", typ=tarfile.DIRTYPE))
elif kind == "multiple-root": entries.append(info("other/", typ=tarfile.DIRTYPE))
elif kind == "env-schema": env["schemaVersion"] = "999"; entries[1] = info(root + "/env.json", data=json.dumps(env).encode())
elif kind == "env-name": env["name"] = "different"; entries[1] = info(root + "/env.json", data=json.dumps(env).encode())
elif kind == "socket": entries.append(info(root + "/socket", typ=b"6"))

raw = io.BytesIO()
with tarfile.open(fileobj=raw, mode="w", format=tarfile.PAX_FORMAT) as tf:
    for t, data in entries:
        tf.addfile(t, io.BytesIO(data) if data else None)
open(out + ".tar", "wb").write(raw.getvalue())
PY
  [ "$?" -eq 0 ] || fail "${ID}" "cannot create ${kind} hostile archive"
  if [ "${kind}" = corrupt-zstd ]; then
    printf 'not-zstd' >"${out}"
  elif [ "${kind}" = truncated ]; then
    zstd -q -f "${out}.tar" -o "${out}" || fail "${ID}" "cannot compress ${kind} archive"
    truncate -s -12 "${out}"
  else
    zstd -q -f "${out}.tar" -o "${out}" || fail "${ID}" "cannot compress ${kind} archive"
  fi
  rm -f "${out}.tar"
  assert_work_only "${out}" "${ID}"
}

snapshot() {
  local label="$1"
  # The import spool directory (~/.dcontext/tmp) is scratch infrastructure an
  # import creates before it can validate anything, like locks/ and ports/.
  # Only the directory entry itself is exempt: a spool left inside it is
  # still a mutation.
  find "${HOME}/.dcontext" -mindepth 1 ! -path "${HOME}/.dcontext/tmp" -printf '%P %y %s %m\n' 2>/dev/null | sort | sha256sum >"${WORK}/${label}.env"
  docker_default ps -a --filter name=dcontext- --format '{{.Names}} {{.State}}' | sort >"${WORK}/${label}.containers"
  docker_default context ls --format '{{.Name}}' | grep '^dcontext-' | sort >"${WORK}/${label}.contexts" || true
}

assert_unchanged() {
  local label="$1"
  snapshot "${label}.after"
  cmp -s "${WORK}/${label}.env" "${WORK}/${label}.after.env" || fail "${ID}" "env state mutated for ${label}"
  cmp -s "${WORK}/${label}.containers" "${WORK}/${label}.after.containers" || fail "${ID}" "containers mutated for ${label}"
  cmp -s "${WORK}/${label}.contexts" "${WORK}/${label}.after.contexts" || fail "${ID}" "contexts mutated for ${label}"
}

run_rejected() {
  local kind="$1" archive="${CASE_DIR}/${kind}.tar.zst" label="case-${kind}"
  make_archive "${archive}" "${kind}"
  snapshot "${label}"
  out="$(docker_default dcontext import "${archive}" 2>&1)"
  rc=$?
  [ "${rc}" -ne 0 ] || fail "${ID}" "${kind} archive unexpectedly accepted"
  [ -n "${out}" ] || fail "${ID}" "${kind} diagnostic missing"
  assert_unchanged "${label}"
  rm -f "${archive}" "${WORK}/${label}.env" "${WORK}/${label}.after.env" "${WORK}/${label}.containers" "${WORK}/${label}.after.containers" "${WORK}/${label}.contexts" "${WORK}/${label}.after.contexts"
  assert_no_work_residue "${ID}" "${archive}"
}

for kind in traversal absolute symlink future-hardlink device fifo socket duplicate-root multiple-root env-schema env-name corrupt-zstd truncated; do
  run_rejected "${kind}"
done

# Source replacement and deterministic low-space branches are exercised by the
# immutable-spool and injected-space unit tests; the CLI hostile cases above
# prove the external no-mutation boundary.
go test ./internal/lifecycle -run '^TestSourcePathReplacementDoesNotChangeSpoolBytes$' -count=1 >/dev/null || fail "${ID}" "immutable source replacement unit gate"
go test ./internal/archive -run '^TestSpaceCheckerUsesCheckedArithmeticAndTargetFilesystem$' -count=1 >/dev/null || fail "${ID}" "low-space unit gate"
assert_no_work_residue "${ID}"
pass "${ID}"
