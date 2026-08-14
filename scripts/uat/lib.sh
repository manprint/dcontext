# dcontext UAT harness — shared helpers.
# Isolated HOME per run; no manual steps; idempotent; self-cleaning.
set -uo pipefail

HARNESS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "${HARNESS_DIR}/../.." && pwd)"
WORK="${UAT_WORK_DIR:-$(mktemp -d /tmp/dctx-uat.XXXXXX)}"

export HOME="${WORK}/home"
export DOCKER_CONFIG="${HOME}/.docker"
export TMPDIR="${WORK}/tmp"
mkdir -p "${DOCKER_CONFIG}/cli-plugins" "${HOME}/.dcontext/environments" "${TMPDIR}"

install -m 755 "${ROOT}/docker-dcontext" "${DOCKER_CONFIG}/cli-plugins/" \
  || { echo "FAIL: cannot install plugin binary (run: make build)"; exit 1; }

fail() { echo "FAIL ${1}: ${2}"; exit 1; }
pass() { echo "PASS ${1}"; }

assert_eq() { [ "${1}" = "${2}" ] || fail "${3}" "expected '${2}' got '${1}'"; }
assert_contains() { case "${1}" in *"${2}"*) ;; *) fail "${3}" "missing '${2}' in: ${1}";; esac; }
assert_not_contains() { case "${1}" in *"${2}"*) fail "${3}" "unexpected '${2}' in: ${1}";; *) ;; esac; }
assert_json() { printf '%s' "${1}" | jq -e . >/dev/null 2>&1 || fail "${3}" "invalid json: ${1}"; }

need_jq() { command -v jq >/dev/null 2>&1 || fail "${1}" "jq not installed"; }
need_curl() { command -v curl >/dev/null 2>&1 || fail "${1}" "curl not installed"; }

# Required scenarios fail explicitly when their host prerequisite is absent.
need_daemon() {
  docker --context default info >/dev/null 2>&1 || fail "${1}" "required host Docker daemon is unreachable"
}

need_cmd() {
  command -v "${1}" >/dev/null 2>&1 || fail "${2}" "required command '${1}' is unavailable"
}

docker_default() { docker --context default "$@"; }

# Every archive, fixture, helper, log, and temporary path must remain below the
# isolated WORK root. realpath also catches an existing symlink that escapes it.
assert_work_only() {
  local path="$1" id="$2" resolved work_root
  work_root="$(realpath -m -- "${WORK}")"
  resolved="$(realpath -m -- "${path}")"
  case "${resolved}" in
    "${work_root}"|"${work_root}"/*) ;;
    *) fail "${id}" "path escapes isolated WORK: ${path} -> ${resolved}" ;;
  esac
}

# Assert explicit scenario paths are gone and reject known archive/staging/
# helper residue anywhere under WORK. Harness HOME/plugin files are expected.
assert_no_work_residue() {
  local id="$1" path leftovers
  shift
  for path in "$@"; do
    [ ! -e "${path}" ] || fail "${id}" "unexpected WORK residue: ${path}"
  done
  leftovers="$(find "${WORK}" -mindepth 1 \( \
    -name '*.tar.zst' -o -name '*.tmp' -o -name '*.spool' -o \
    -name '.archive-*' -o -name '.dcontext-import-*' -o \
    -name '*import-stage*' -o -name '*import-backup*' -o \
    -name '*archive-helper*' -o -name '*port-holder*' -o -name '*lock-holder*' \
  \) -print 2>/dev/null)"
  [ -z "${leftovers}" ] || fail "${id}" "unexpected archive/stage/helper residue under WORK: ${leftovers}"
}

make_env() { # name version
  local dir="${HOME}/.dcontext/environments/${1}"
  mkdir -p "${dir}"
  cat >"${dir}/env.json" <<EOF
{
  "schemaVersion": "1",
  "name": "${1}",
  "version": "${2}",
  "createdAt": "2026-08-13T08:00:00Z",
  "status": "stopped",
  "previousContext": "default"
}
EOF
}

# root_clean removes root-owned paths (created by dind inside an env, Pitfall
# 7) via a root helper container — the suite's user cannot rm -rf them, and
# the run.sh host-clean contract requires no /tmp/dctx-uat.* leftovers.
# Only paths under ${WORK} are accepted; failures are ignored (best effort).
root_clean() {
  local p
  for p in "$@"; do
    assert_work_only "${p}" root-clean-path
    case "${p}" in
      "${WORK}"|"${WORK}"/*)
        docker_default run --rm -v "${WORK}:/work" alpine rm -rf "/work${p#"${WORK}"}" >/dev/null 2>&1 || true
        ;;
    esac
  done
}

# cleanup removes the whole WORK dir, INCLUDING root-owned content (dind
# writes) via the root helper — so even FAIL paths leave the host clean.
cleanup() {
  if [ "${UAT_KEEP_WORK:-0}" = "1" ]; then
    docker context use default >/dev/null 2>&1 || true
    return
  fi
  docker context use default >/dev/null 2>&1 || true
  docker_default run --rm -v "${WORK}:/work" alpine rm -rf /work >/dev/null 2>&1 || true
  rm -rf "${WORK}"
}
trap cleanup EXIT
