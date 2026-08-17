#!/usr/bin/env bash
# t-32: help matrix — no-daemon help + unknown-name validation surface (CIM-18, HLP-06).
# Asserts: `docker dcontext create --help` exits 0 and lists `--custom-image`
# AND the exact joined curated names "dind-official-full, dind-official-full-minimal"
# (IN-03 anti-substring, help_test.go:60-79 contract — same ", " join as the
# help source, NOT the error's " " join); `--custom-image bogus` fails non-zero
# with the custom.go:51 error listing BOTH names; both-invalid
# (`--custom-image bogus UPPER_invalid`) surfaces the custom-image error
# (D-57, mutation_lock_test.go:285-299); every failed create is mutation-free —
# container set, context set, and the isolated-HOME env dir are unchanged
# (t-10:14-18,40-41 baseline-diff pattern).
# Network-free (HLP-06): t-32 sources lib.sh only — no daemon guard, no
# ghcr-reachability gate (Pitfall 3); it must always run, even on daemon-less
# hosts. Only `--help` and invalid-name invocations; never a valid create
# (that would need a daemon).
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-32-help-matrix

# Baseline diff, not host-global count (t-10:6-9): only a change caused by the
# commands under test counts. Read-only docker queries — no daemon contact for
# help/validation.
dcontext_containers() { docker ps -a --filter name=dcontext- --format '{{.Names}}' | sort; }
dcontext_contexts() { docker context ls --format '{{.Name}}' | grep '^dcontext-' | sort || true; }

BASE_CONTAINERS="$(dcontext_containers)"
BASE_CONTEXTS="$(dcontext_contexts)"

# Help contract (help_test.go:60-79): exit 0, flag listed, exact ", "-joined names.
out="$(docker dcontext create --help 2>&1)"
rc=$?
assert_eq "${rc}" "0" "${ID} help exit code"
assert_contains "${out}" "--custom-image" "${ID} help lists flag"
assert_contains "${out}" "dind-official-full, dind-official-full-minimal" "${ID} help lists exact joined names"

# Unknown-name error (custom.go:51): non-zero + "invalid custom image" + both names.
out="$(docker dcontext create --custom-image bogus demo 2>&1)"
rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "unknown custom image must exit non-zero"
assert_contains "${out}" "invalid custom image" "${ID} unknown name error"
assert_contains "${out}" "dind-official-full" "${ID} error lists name 1"
assert_contains "${out}" "dind-official-full-minimal" "${ID} error lists name 2"
[ ! -e "${HOME}/.dcontext/environments/demo" ] || fail "${ID}" "env dir created for unknown image"
assert_eq "$(dcontext_containers)" "${BASE_CONTAINERS}" "${ID} container set unchanged"
assert_eq "$(dcontext_contexts)" "${BASE_CONTEXTS}" "${ID} context set unchanged"

# Both-invalid ordering (D-57, mutation_lock_test.go:285-299): custom-image error wins.
out="$(docker dcontext create --custom-image bogus UPPER_invalid 2>&1)"
rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "both-invalid must exit non-zero"
assert_contains "${out}" "invalid custom image" "${ID} custom-image error wins over name error"
[ ! -e "${HOME}/.dcontext/environments/UPPER_invalid" ] || fail "${ID}" "env dir created for both-invalid"
assert_eq "$(dcontext_containers)" "${BASE_CONTAINERS}" "${ID} container set unchanged (both-invalid)"
assert_eq "$(dcontext_contexts)" "${BASE_CONTEXTS}" "${ID} context set unchanged (both-invalid)"

pass "${ID}"