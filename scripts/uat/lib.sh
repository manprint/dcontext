# dcontext UAT harness — shared helpers.
# Isolated HOME per run; no manual steps; idempotent; self-cleaning.
set -uo pipefail

HARNESS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "${HARNESS_DIR}/../.." && pwd)"
WORK="${UAT_WORK_DIR:-$(mktemp -d /tmp/dctx-uat.XXXXXX)}"

# Minimal trap, armed the instant WORK exists. The full cleanup_owned_fixture
# trap is installed at the end of this file, but everything between here and
# there can exit — the plugin-install check below does exactly that — and used
# to leak the WORK root. This early trap cannot reference the OWNED_FIXTURE_*
# arrays (not declared yet, and `set -u` would abort), so it only reclaims the
# directory; no fixtures exist yet for it to miss.
trap '[ "${UAT_KEEP_WORK:-0}" = "1" ] || rm -rf "${WORK}"' EXIT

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

# dockerhub_tag_state <repo> <tag> prints present, absent or unknown from an
# anonymous manifest HEAD on Docker Hub (no pull; HEADs are not rate-limited).
# For assertions that depend on what upstream publishes, e.g. whether the
# host's exact docker:<version>-dind tag exists yet.
dockerhub_tag_state() {
  local repo="$1" tag="$2" token code
  token="$(curl -fsS --max-time 10 "https://auth.docker.io/token?service=registry.docker.io&scope=repository:${repo}:pull" 2>/dev/null | jq -r .token 2>/dev/null)"
  if [ -z "${token}" ] || [ "${token}" = "null" ]; then
    echo unknown
    return
  fi
  code="$(curl -sS -o /dev/null -I --max-time 10 -w '%{http_code}' -H "Authorization: Bearer ${token}" \
    -H "Accept: application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json" \
    "https://registry-1.docker.io/v2/${repo}/manifests/${tag}" 2>/dev/null)"
  case "${code}" in
    200) echo present ;;
    404) echo absent ;;
    *) echo unknown ;;
  esac
}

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

# Registered fixture ownership is exact and opt-in. Registration refuses names
# that already exist and root paths outside WORK, so EXIT cleanup never broadens
# into a runner-wide Docker or filesystem deletion fallback.
OWNED_FIXTURE_CONTAINERS=()
OWNED_FIXTURE_CONTEXTS=()
OWNED_FIXTURE_ROOT_DATA=()

register_owned_fixture() {
  local kind name resolved work_root
  work_root="$(realpath -m -- "${WORK}")"
  local -a new_containers=() new_contexts=() new_root_data=()
  while [ "$#" -gt 0 ]; do
    [ "$#" -ge 2 ] || { echo "FAIL owned-fixture: incomplete registration" >&2; exit 1; }
    kind="$1"
    name="$2"
    shift 2
    case "${kind}" in
      container)
        docker_default inspect "${name}" >/dev/null 2>&1 && { echo "FAIL owned-fixture: container already exists: ${name}" >&2; exit 1; }
        new_containers+=("${name}")
        ;;
      context)
        docker_default context inspect "${name}" >/dev/null 2>&1 && { echo "FAIL owned-fixture: context already exists: ${name}" >&2; exit 1; }
        new_contexts+=("${name}")
        ;;
      root_data)
        resolved="$(realpath -m -- "${name}")"
        case "${resolved}" in
          "${work_root}"|"${work_root}"/*) ;;
          *) echo "FAIL owned-fixture: root path escapes WORK: ${name}" >&2; exit 1 ;;
        esac
        [ ! -e "${name}" ] && [ ! -L "${name}" ] || { echo "FAIL owned-fixture: root path already exists: ${name}" >&2; exit 1; }
        new_root_data+=("${name}")
        ;;
      *) echo "FAIL owned-fixture: unknown registration kind: ${kind}" >&2; exit 1 ;;
    esac
  done
  OWNED_FIXTURE_CONTAINERS+=("${new_containers[@]}")
  OWNED_FIXTURE_CONTEXTS+=("${new_contexts[@]}")
  OWNED_FIXTURE_ROOT_DATA+=("${new_root_data[@]}")
}

# own_env registers the three resources a real `dcontext create <name>` leaves
# behind — the dind container, the CLI context, the root-owned env dir — so the
# EXIT trap reclaims them even when the scenario dies at an assertion. Contexts
# and env dirs live under the isolated HOME and die with WORK, but the CONTAINER
# is daemon-side: without registration a mid-scenario failure leaks it onto the
# developer's host, where it wedges every later run on a name collision.
# Call it BEFORE the create, once per environment name.
own_env() {
  local name="$1"
  register_owned_fixture \
    container "dcontext-${name}" \
    context "dcontext-${name}" \
    root_data "${HOME}/.dcontext/environments/${name}"
}

unregister_owned_fixture() {
  OWNED_FIXTURE_CONTAINERS=()
  OWNED_FIXTURE_CONTEXTS=()
  OWNED_FIXTURE_ROOT_DATA=()
}

cleanup_marker() {
  [ -n "${UAT_CLEANUP_TRACE:-}" ] || return 0
  printf '%s\n' "$1" >>"${UAT_CLEANUP_TRACE}" 2>/dev/null || true
}

cleanup_owned_fixture() {
  local rc=$? name
  docker context use default >/dev/null 2>&1 || true

  for name in "${OWNED_FIXTURE_CONTAINERS[@]}"; do
    cleanup_marker container
    docker_default rm -f "${name}" >/dev/null 2>&1 || true
  done
  for name in "${OWNED_FIXTURE_CONTEXTS[@]}"; do
    cleanup_marker context
    docker_default context rm -f "${name}" >/dev/null 2>&1 || true
  done
  for name in "${OWNED_FIXTURE_ROOT_DATA[@]}"; do
    cleanup_marker root-data
    root_clean "${name}" >/dev/null 2>&1 || true
  done

  cleanup_marker generic-work
  # cleanup removes the whole WORK dir, INCLUDING root-owned content (dind
  # writes) via the root helper — so even FAIL paths leave the host clean.
  if [ "${UAT_KEEP_WORK:-0}" = "1" ]; then
    docker context use default >/dev/null 2>&1 || true
    exit "${rc}"
  fi
  docker context use default >/dev/null 2>&1 || true
  docker_default run --rm -v "${WORK}:/work" alpine rm -rf /work >/dev/null 2>&1 || true
  rm -rf "${WORK}"
  exit "${rc}"
}

trap cleanup_owned_fixture EXIT
