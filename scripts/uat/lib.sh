# dcontext UAT harness — shared helpers.
# Isolated HOME per run; no manual steps; idempotent; self-cleaning.
set -uo pipefail

HARNESS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "${HARNESS_DIR}/../.." && pwd)"
WORK="${UAT_WORK_DIR:-$(mktemp -d /tmp/dctx-uat.XXXXXX)}"

export HOME="${WORK}/home"
export DOCKER_CONFIG="${HOME}/.docker"
mkdir -p "${DOCKER_CONFIG}/cli-plugins" "${HOME}/.dcontext/environments"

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

# Exit 77 = skipped (runner records status: unknown; never auto-passes).
need_daemon() {
  docker info >/dev/null 2>&1 || { echo "SKIP ${1}: host daemon unreachable"; exit 77; }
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
    case "${p}" in
      "${WORK}"*)
        docker --context default run --rm -v "${WORK}:/work" alpine rm -rf "/work${p#"${WORK}"}" >/dev/null 2>&1 || true
        ;;
    esac
  done
}

# cleanup removes the whole WORK dir, INCLUDING root-owned content (dind
# writes) via the root helper — so even FAIL paths leave the host clean for
# run.sh's post-cleanup contract, not just pass paths.
cleanup() { docker context use default >/dev/null 2>&1 || true; root_clean "${WORK}"; rm -rf "${WORK}"; }
trap cleanup EXIT
