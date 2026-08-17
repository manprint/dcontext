# t-18: EVERY mutating command blocks EVERY Docker override variable (D-37);
# read-only list remains available.
#
# The guard is the first statement in each command's RunE, so it fires before
# argument resolution, file access, or any state work — which is why the
# scenario can point create/export/import at names and paths that do not exist.
# Two invariants beyond "it exits non-zero":
#   * the diagnostic NAMES the offending variable but never echoes its VALUE
#     (DOCKER_HOST / DOCKER_CERT_PATH leak endpoints and paths);
#   * create is mutation-free on this path — no env dir is written.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-18-env-var-guard
need_daemon "${ID}"

# Distinctive values: a generic "1" or "default" could appear in unrelated
# output and make the no-leak assertion pass by accident.
GUARD_ENV="${ID}-guarded"
GUARD_DIR="${HOME}/.dcontext/environments/${GUARD_ENV}"

for var in DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH; do
  case "${var}" in
    DOCKER_HOST) value="unix:///secret-uat/override.sock" ;;
    DOCKER_CONTEXT) value="secret-uat-context" ;;
    DOCKER_TLS_VERIFY) value="secret-uat-tls" ;;
    DOCKER_CERT_PATH) value="/secret-uat/certs" ;;
  esac

  # All six mutating commands. Arguments are deliberately unsatisfiable where
  # possible: reaching them would mean the guard ran too late.
  for command in create activate deactivate remove export import; do
    case "${command}" in
      create) args=(create "${GUARD_ENV}") ;;
      remove) args=(remove "${ID}" --force) ;;
      export) args=(export "${ID}") ;;
      import) args=(import "${WORK}/no-such-archive.tar.zst") ;;
      *) args=("${command}" "${ID}") ;;
    esac
    out="$(env "${var}=${value}" docker dcontext "${args[@]}" 2>&1)"
    rc=$?
    [ "${rc}" -ne 0 ] || fail "${ID}" "${var} ${command} was not blocked"
    assert_contains "${out}" "${var}" "${ID} ${var} ${command} error names variable"
    assert_not_contains "${out}" "${value}" "${ID} ${var} ${command} leaked value"
  done

  # create rejected before any state mutation.
  [ ! -e "${GUARD_DIR}" ] || fail "${ID}" "${var} create mutated state: ${GUARD_DIR}"
done

# import from stdin (no file argument) is guarded too — the guard precedes the
# TTY check and the spool.
out="$(DOCKER_HOST=unix:///secret-uat/override.sock docker dcontext import </dev/null 2>&1)"
rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "stdin import was not blocked"
assert_contains "${out}" "DOCKER_HOST" "${ID} stdin import error names variable"
assert_not_contains "${out}" "/secret-uat/override.sock" "${ID} stdin import leaked value"

# Read-only list is unaffected: overrides cannot mislead a command that never
# mutates context.
out="$(DOCKER_HOST=unix:///secret-uat/override.sock docker dcontext list 2>&1)"
rc=$?
assert_eq "${rc}" "0" "${ID} read-only list allowed"
assert_not_contains "${out}" "docker context guard" "${ID} read-only guard"

pass "${ID}"
