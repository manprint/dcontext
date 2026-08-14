# t-12: create concurrent — the D-20/SEC-02 value proof.
# Two creates in parallel land on DISTINCT ascending-scanned loopback ports,
# both TLS-reachable and running. Per-environment locks serialize each state
# path while shared create acquisition and durable port flocks allow overlap.
# ~2-4 min (image cached after t-09). Self-cleaning.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-12-create-concurrent
need_daemon "${ID}"
need_jq "${ID}"

E1=env-c1
E2=env-c2
CN1="dcontext-${E1}"
CN2="dcontext-${E2}"
ENV_DIR1="${HOME}/.dcontext/environments/${E1}"
ENV_DIR2="${HOME}/.dcontext/environments/${E2}"
OUT1="${WORK}/${E1}.stdout"
ERR1="${WORK}/${E1}.stderr"
OUT2="${WORK}/${E2}.stdout"
ERR2="${WORK}/${E2}.stderr"

# Register exact absent resources before either process starts. The shared EXIT
# trap removes these fixtures if any assertion or child fails.
register_owned_fixture \
  container "${CN1}" context "${CN1}" root_data "${ENV_DIR1}" \
  container "${CN2}" context "${CN2}" root_data "${ENV_DIR2}"

docker_default dcontext create "${E1}" >"${OUT1}" 2>"${ERR1}" &
p1=$!
docker_default dcontext create "${E2}" >"${OUT2}" 2>"${ERR2}" &
p2=$!
wait "${p1}"; r1=$?
wait "${p2}"; r2=$?
assert_eq "${r1}" "0" "${ID} create ${E1} exit code"
assert_eq "${r2}" "0" "${ID} create ${E2} exit code"

for log in "${OUT1}" "${ERR1}" "${OUT2}" "${ERR2}"; do
  [ -f "${log}" ] || fail "${ID}" "missing child log: ${log}"
done
for log in "${OUT1}" "${ERR1}" "${OUT2}" "${ERR2}"; do
  content="$(cat "${log}")"
  assert_not_contains "${content}" "registry is busy" "${ID} registry lock diagnostic"
  assert_not_contains "${content}" "port probe" "${ID} port-bind diagnostic"
  assert_not_contains "${content}" "address already in use" "${ID} port-bind diagnostic"
  assert_not_contains "${content}" "EADDRINUSE" "${ID} port-bind diagnostic"
  assert_not_contains "${content}" "no free loopback port" "${ID} port exhaustion diagnostic"
  assert_not_contains "${content}" "env not ready after" "${ID} readiness diagnostic"
  assert_not_contains "${content}" "Cannot connect to the Docker daemon" "${ID} readiness diagnostic"
  assert_not_contains "${content}" "readiness" "${ID} readiness diagnostic"
  assert_not_contains "${content}" "wait-ready" "${ID} wait-ready diagnostic"
  assert_not_contains "${content}" "x509:" "${ID} TLS readiness diagnostic"
done

port1="$(jq -r .port "${HOME}/.dcontext/environments/${E1}/env.json")"
port2="$(jq -r .port "${HOME}/.dcontext/environments/${E2}/env.json")"
[ "${port1}" -ge 2375 ] || fail "${ID}" "${E1} port below scan floor: ${port1}"
[ "${port2}" -ge 2375 ] || fail "${ID}" "${E2} port below scan floor: ${port2}"
[ "${port1}" != "${port2}" ] || fail "${ID}" "ports must be distinct, both ${port1}"

# Both daemons up, TLS-reachable through their CLI contexts.
v1="$(docker --context "${CN1}" version --format '{{.Server.Version}}')"
v2="$(docker --context "${CN2}" version --format '{{.Server.Version}}')"
[ -n "${v1}" ] || fail "${ID}" "${CN1} not TLS-reachable"
[ -n "${v2}" ] || fail "${ID}" "${CN2} not TLS-reachable"
assert_eq "$(docker inspect "${CN1}" --format '{{.State.Running}}')" "true" "${ID} ${E1} running"
assert_eq "$(docker inspect "${CN2}" --format '{{.State.Running}}')" "true" "${ID} ${E2} running"

# State writes serialized: both env.json files parse (no interleaved writes).
assert_json "$(cat "${HOME}/.dcontext/environments/${E1}/env.json")" "${ID} ${E1} env.json intact"
assert_json "$(cat "${HOME}/.dcontext/environments/${E2}/env.json")" "${ID} ${E2} env.json intact"
assert_eq "$(jq -r .status "${HOME}/.dcontext/environments/${E1}/env.json")" "running" "${ID} ${E1} status"
assert_eq "$(jq -r .status "${HOME}/.dcontext/environments/${E2}/env.json")" "running" "${ID} ${E2} status"

# Self-cleaning: exact default-host containers, contexts, then root-owned env
# dirs. Unregister only after every explicit teardown and absence check passes;
# otherwise EXIT cleanup retains ownership and retries best-effort cleanup.
cleanup_rc=0
docker_default rm -f "${CN1}" "${CN2}" >/dev/null 2>"${WORK}/cleanup-containers.stderr" || cleanup_rc=1
docker_default context rm -f "${CN1}" "${CN2}" >/dev/null 2>"${WORK}/cleanup-contexts.stderr" || cleanup_rc=1
root_clean "${ENV_DIR1}" "${ENV_DIR2}"
for path in "${ENV_DIR1}" "${ENV_DIR2}"; do
  [ ! -e "${path}" ] || cleanup_rc=1
done
[ "${cleanup_rc}" -eq 0 ] || fail "${ID}" "explicit owned-resource teardown failed"
unregister_owned_fixture
printf 'PASS %s: ports=%s,%s versions=%s,%s\n' "${ID}" "${port1}" "${port2}" "${v1}" "${v2}"
