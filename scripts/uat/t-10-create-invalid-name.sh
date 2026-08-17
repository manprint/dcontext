# t-10: create invalid name — mutation-free rejection (D-31/D-32).
# Asserts: every bad name exits non-zero with a clear "invalid environment
# name" error, and NOTHING is created: no env dir, no env.json, no dcontext-*
# container, no context. The plugin never touches the daemon on this path.
#
# The "nothing was created" assertion is a BASELINE DIFF, not a host-global
# count: the suite shares one Docker daemon with the developer's machine, so an
# unrelated dcontext-* container or a real user environment must not fail this
# scenario. Only a change caused by the commands under test counts.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-10-create-invalid-name
need_daemon "${ID}"

dcontext_containers() { docker ps -a --filter name=dcontext- --format '{{.Names}}' | sort; }
dcontext_contexts() { docker context ls --format '{{.Name}}' | grep '^dcontext-' | sort || true; }

BASE_CONTAINERS="$(dcontext_containers)"
BASE_CONTEXTS="$(dcontext_contexts)"

# One name per rejection class in ValidateName: upper case, whitespace,
# over-length (64 > 63), reserved prefix, bare reserved prefix, path
# separator, colon, non-ASCII, empty. Names like "a-b", "a_b" and "a.b" are
# VALID per D-32 and deliberately absent.
BAD_NAMES=("UPPER" "with space" "$(printf 'x%.0s' {1..64})" "dcontext-x" "dcontext-" "sla/sh" "col:on" "naïve" "")
for bad in "${BAD_NAMES[@]}"; do
  out="$(docker dcontext create "${bad}" 2>&1)"
  rc=$?
  [ "${rc}" -ne 0 ] || fail "${ID}" "create '${bad}' must exit non-zero"
  assert_contains "${out}" "invalid environment name" "${ID} '${bad}' error message"

  # No env dir (hence no env.json) for the failed name. The empty name is
  # skipped here — its path is the registry root itself, which legitimately
  # exists; the registry-empty assertion below covers that case.
  if [ -n "${bad}" ]; then
    [ ! -e "${HOME}/.dcontext/environments/${bad}" ] || fail "${ID}" "env dir created for '${bad}'"
  fi

  # No dcontext-* container or context appeared or disappeared: the rejection
  # path never reaches the daemon.
  assert_eq "$(dcontext_containers)" "${BASE_CONTAINERS}" "${ID} '${bad}' container set unchanged"
  assert_eq "$(dcontext_contexts)" "${BASE_CONTEXTS}" "${ID} '${bad}' context set unchanged"
done

# The isolated HOME registry stays empty: not one entry was written.
entries="$(find "${HOME}/.dcontext/environments" -mindepth 1 -maxdepth 1 -print 2>/dev/null)"
[ -z "${entries}" ] || fail "${ID}" "registry not empty after rejections: ${entries}"

pass "${ID}"
