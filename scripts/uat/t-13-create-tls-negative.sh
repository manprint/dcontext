# t-13: create TLS negative — mTLS is ON end-to-end (SEC-02).
# After a successful create: (a) TLS WITHOUT client cert → rejected (server
# requires --tlsverify client certs); (b) plaintext → rejected (TLS-only
# listener); (c) positive control: the CLI context (with certs) still works.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-13-create-tls-negative
need_daemon "${ID}"
need_jq "${ID}"
need_curl "${ID}"

ENV=env-tls
CN="dcontext-${ENV}"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"
own_env "${ENV}"

out="$(docker dcontext create "${ENV}" 2>&1)"
rc=$?
assert_eq "${rc}" "0" "${ID} create exit code"
port="$(jq -r .port "${ENV_DIR}/env.json")"

# (a) TLS handshake WITHOUT a client cert must fail (mTLS: server demands one).
if curl -sS --max-time 10 --cacert "${ENV_DIR}/certs/client/ca.pem" "https://127.0.0.1:${port}/_ping" >/dev/null 2>&1; then
  fail "${ID}" "TLS without client cert must be rejected"
fi

# (b) Plaintext must NOT reach the API. NOTE: dockerd's TLS listener answers
# plaintext HTTP/1.1 with "400 Bad Request: malformed HTTP request" (legacy
# fallback), so curl exits 0 with a 400 — the invariant is that the _ping API
# never answers "OK" (docker's _ping body) over plaintext.
pt="$(curl -sS --max-time 10 "http://127.0.0.1:${port}/_ping" 2>&1 || true)"
case "${pt}" in
  *OK*) fail "${ID}" "plaintext must be rejected, got API response: ${pt}" ;;
esac

# (c) Positive control: CLI context with certs still reaches the daemon.
ver="$(docker --context "${CN}" version --format '{{.Server.Version}}')"
[ -n "${ver}" ] || fail "${ID}" "control: context ${CN} not TLS-reachable"

docker rm -f "${CN}" >/dev/null 2>&1 || true
docker context rm "${CN}" >/dev/null 2>&1 || true
root_clean "${ENV_DIR}"
pass "${ID}"
