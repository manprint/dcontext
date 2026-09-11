# t-29: logging contract end-to-end (LOG-04/LOG-05, DOC-01).
# The observable contract, black-box, with stdout and stderr captured
# SEPARATELY — the whole point of the design is that log records never reach
# stdout, which is reserved for list rendering and export archives:
#   * default level is info → one JSON "command event" record per invocation;
#   * precedence is --log-level > DCONTEXT_LOG_LEVEL > info;
#   * warn/error suppress the ok event, debug keeps it;
#   * an invalid level is a hard error from either tier;
#   * failures log result=error with an error_class;
#   * --help logs nothing (no logger is built on the help path).
# This scenario exists because CONFIGURATION.md documented a different variable
# name and a different default than the code implements; the doc claim is now
# pinned by an executable check.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-29-logging-contract
need_daemon "${ID}"
need_jq "${ID}"

OUT="${WORK}/stdout"
ERR="${WORK}/stderr"

# run <env-assignments...> -- <args...>  → stdout in ${OUT}, stderr in ${ERR}
run() {
  local -a envs=()
  while [ "$1" != "--" ]; do envs+=("$1"); shift; done
  shift
  env "${envs[@]}" docker dcontext "$@" >"${OUT}" 2>"${ERR}"
}

# Structured records are pretty-printed (2-space indent, one blank line after
# each record — internal/logging/pretty.go), so a record spans many lines and
# a single-line grep for compact JSON can never match it. Reassemble whole
# objects instead: the pretty writer indents every field, so an object opens
# with "{" and closes with "}" at column 0, which brackets a record exactly
# even when plain stderr diagnostics sit next to it. jq then re-emits each
# record compacted, one per line, for the field assertions below.
records() {
  awk '/^\{$/ { buf = $0 "\n"; inrec = 1; next }
       inrec    { buf = buf $0 "\n" }
       /^\}$/   { if (inrec) { printf "%s", buf; inrec = 0 } }' "${ERR}" \
    | jq -c 'select(.msg == "command event")'
}
# Number of "command event" records on stderr.
events() { records | grep -c . || true; }
# The single event record, for field assertions.
event() { records | tail -1; }

# --- default level: info, one record, stdout untouched -----------------------
run -- list
assert_eq "$(events)" "1" "${ID} default emits one command event"
assert_json "$(event)" "" "${ID} default record is JSON"
assert_eq "$(event | jq -r .level)" "INFO" "${ID} default record level"
assert_eq "$(event | jq -r .command)" "list" "${ID} default record command"
assert_eq "$(event | jq -r .operation)" "list" "${ID} default record operation"
assert_eq "$(event | jq -r .result)" "ok" "${ID} default record result"
[ "$(event | jq -r '.duration_ms | type')" = "number" ] || fail "${ID}" "duration_ms is not a number: $(event)"

# stdout purity with logging ON: the zero-environment table must not carry a
# single log record.
assert_not_contains "$(cat "${OUT}")" "command event" "${ID} log record leaked into table stdout"
run -- list --format json
assert_not_contains "$(cat "${OUT}")" "command event" "${ID} log record leaked into json stdout"
assert_json "$(cat "${OUT}")" "" "${ID} json stdout stays parseable with logging on"

# --- environment tier --------------------------------------------------------
run "DCONTEXT_LOG_LEVEL=error" -- list
assert_eq "$(events)" "0" "${ID} env error level suppresses the ok event"
run "DCONTEXT_LOG_LEVEL=warn" -- list
assert_eq "$(events)" "0" "${ID} env warn level suppresses the ok event"
run "DCONTEXT_LOG_LEVEL=debug" -- list
assert_eq "$(events)" "1" "${ID} env debug level keeps the ok event"

# The documented variable name is the ONLY one honored: a plausible-looking
# alternative must have no effect (the ok event still appears at info).
run "DCTX_LOG_LEVEL=error" -- list
assert_eq "$(events)" "1" "${ID} DCTX_LOG_LEVEL is not a configuration variable"

# --- flag beats environment (LOG-05 precedence) ------------------------------
run "DCONTEXT_LOG_LEVEL=error" -- --log-level info list
assert_eq "$(events)" "1" "${ID} flag overrides env upward"
run "DCONTEXT_LOG_LEVEL=debug" -- --log-level error list
assert_eq "$(events)" "0" "${ID} flag overrides env downward"

# --- invalid level is a hard error from either tier --------------------------
run -- --log-level shout list
rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "invalid --log-level must exit non-zero"
assert_contains "$(cat "${ERR}")" "invalid log level" "${ID} invalid flag diagnostic"
run "DCONTEXT_LOG_LEVEL=shout" -- list
rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "invalid DCONTEXT_LOG_LEVEL must exit non-zero"
assert_contains "$(cat "${ERR}")" "invalid log level" "${ID} invalid env diagnostic"

# --- failure path: result=error, error_class, environment --------------------
run -- activate no-such-environment
rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "activate of a missing environment must fail"
assert_eq "$(events)" "1" "${ID} failure emits one command event"
assert_eq "$(event | jq -r .level)" "ERROR" "${ID} failure record level"
assert_eq "$(event | jq -r .result)" "error" "${ID} failure record result"
assert_eq "$(event | jq -r .environment)" "no-such-environment" "${ID} failure record environment"
[ -n "$(event | jq -r '.error_class // empty')" ] || fail "${ID}" "failure record has no error_class: $(event)"

# --- help logs nothing ------------------------------------------------------
run -- --help
assert_eq "$(events)" "0" "${ID} --help emits no log record"
run -- list --help
assert_eq "$(events)" "0" "${ID} command --help emits no log record"

pass "${ID}"
