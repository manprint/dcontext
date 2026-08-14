#!/usr/bin/env bash
# Regression probe for t-22 ownership-scoped EXIT cleanup. Not part of t-01..t-26.
set -uo pipefail

source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"

ID=test-t22-owned-fixture-cleanup
OWNED_CONTAINER=dcontext-uat-t22-owned-cleanup
OWNED_CONTEXT=dcontext-uat-t22-owned-cleanup
UNRELATED_CONTAINER=dcontext-uat-t22-unrelated-cleanup
UNRELATED_CONTEXT=dcontext-uat-t22-unrelated-cleanup
OWNED_ROOT="${WORK}/t22-owned-root-data"
TRACE="${UAT_CLEANUP_TRACE:-/tmp/dctx-t22-cleanup-probe.$$.trace}"

if [ "${UAT_CLEANUP_PROBE_CHILD:-0}" = "1" ]; then
  set -e
  register_owned_fixture container "${OWNED_CONTAINER}" context "${OWNED_CONTEXT}" root_data "${OWNED_ROOT}"
  docker_default create --name "${OWNED_CONTAINER}" alpine true >/dev/null
  docker_default context create "${OWNED_CONTEXT}" --docker "host=unix:///var/run/docker.sock" >/dev/null
  docker_default run --rm --user 0:0 -v "${WORK}:/work" alpine sh -c \
    'mkdir -p /work/t22-owned-root-data; printf owned > /work/t22-owned-root-data/root-owned; chown -R 0:0 /work/t22-owned-root-data' >/dev/null
  fail "${ID}" "deliberate assertion failure"
fi

set -e
need_daemon "${ID}"

if docker_default inspect "${UNRELATED_CONTAINER}" >/dev/null 2>&1; then
  fail "${ID}" "unrelated container already exists"
fi
if docker_default context inspect "${UNRELATED_CONTEXT}" >/dev/null 2>&1; then
  fail "${ID}" "unrelated context already exists"
fi
[ ! -e "${OWNED_ROOT}" ] && [ ! -L "${OWNED_ROOT}" ] || fail "${ID}" "owned root path already exists"

docker_default create --name "${UNRELATED_CONTAINER}" alpine true >/dev/null
docker_default context create "${UNRELATED_CONTEXT}" --docker "host=unix:///var/run/docker.sock" >/dev/null

set +e
UAT_CLEANUP_PROBE_CHILD=1 UAT_KEEP_WORK=1 UAT_CLEANUP_TRACE="${TRACE}" UAT_WORK_DIR="${WORK}" \
  bash "${BASH_SOURCE[0]}" child >/dev/null 2>&1
child_rc=$?
set -e
assert_eq "${child_rc}" "1" "${ID} child preserves assertion status"

if docker_default inspect "${OWNED_CONTAINER}" >/dev/null 2>&1; then
  fail "${ID}" "owned container survived cleanup"
fi
if docker_default context inspect "${OWNED_CONTEXT}" >/dev/null 2>&1; then
  fail "${ID}" "owned context survived cleanup"
fi
[ ! -e "${OWNED_ROOT}" ] && [ ! -L "${OWNED_ROOT}" ] || fail "${ID}" "owned root data survived cleanup"

[ -f "${TRACE}" ] || fail "${ID}" "cleanup trace missing"
mapfile -t markers <"${TRACE}"
assert_eq "${#markers[@]}" "4" "${ID} cleanup marker count"
assert_eq "${markers[0]}" "container" "${ID} container cleanup order"
assert_eq "${markers[1]}" "context" "${ID} context cleanup order"
assert_eq "${markers[2]}" "root-data" "${ID} root-data cleanup order"
assert_eq "${markers[3]}" "generic-work" "${ID} generic cleanup order"

docker_default inspect "${UNRELATED_CONTAINER}" >/dev/null 2>&1 || fail "${ID}" "unrelated container was broadened"
docker_default context inspect "${UNRELATED_CONTEXT}" >/dev/null 2>&1 || fail "${ID} unrelated context was broadened"

docker_default rm -f "${UNRELATED_CONTAINER}" >/dev/null
docker_default context rm -f "${UNRELATED_CONTEXT}" >/dev/null
rm -f "${TRACE}"
assert_no_work_residue "${ID}"
pass "${ID}"
