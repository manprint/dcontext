# t-12: create concurrent — the D-20/SEC-02 value proof.
# Two creates in parallel land on DISTINCT ascending-scanned loopback ports,
# both TLS-reachable and running; the global flock (D-05) serializes state
# writes (env.json files remain jq-parseable). ~2-4 min (image cached after
# t-09). Self-cleaning.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-12-create-concurrent
need_daemon "${ID}"
need_jq "${ID}"

E1=env-c1
E2=env-c2
CN1="dcontext-${E1}"
CN2="dcontext-${E2}"

docker dcontext create "${E1}" >/dev/null 2>&1 &
p1=$!
docker dcontext create "${E2}" >/dev/null 2>&1 &
p2=$!
wait "${p1}"; r1=$?
wait "${p2}"; r2=$?
assert_eq "${r1}" "0" "${ID} create ${E1} exit code"
assert_eq "${r2}" "0" "${ID} create ${E2} exit code"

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

# Self-cleaning: containers, contexts, then root-owned env dirs.
docker rm -f "${CN1}" "${CN2}" >/dev/null 2>&1 || true
docker context rm "${CN1}" "${CN2}" >/dev/null 2>&1 || true
root_clean "${HOME}/.dcontext/environments/${E1}" "${HOME}/.dcontext/environments/${E2}"
pass "${ID}"
