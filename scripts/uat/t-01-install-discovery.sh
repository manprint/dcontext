# t-01: install & discovery (VER-02) — metadata contract + plugin discovery.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-01-install-discovery

[ -x "${DOCKER_CONFIG}/cli-plugins/docker-dcontext" ] || fail "${ID}" "binary missing"
need_jq "${ID}"

meta="$("${DOCKER_CONFIG}/cli-plugins/docker-dcontext" docker-cli-plugin-metadata)"
assert_json "${meta}" "${ID}"
assert_eq "$(printf '%s' "${meta}" | jq -r .SchemaVersion)" "0.1.0" "${ID}"
assert_eq "$(printf '%s' "${meta}" | jq -r .Vendor)" "dcontext" "${ID}"
# The reported version is the checkout's, as `make build` injects it — never
# a hardcoded constant that goes stale at the first tag.
expected_version="$(git -C "${ROOT}" describe --tags --always --dirty 2>/dev/null || echo dev)"
assert_eq "$(printf '%s' "${meta}" | jq -r .Version)" "${expected_version}" "${ID} plugin version"

docker help | grep -q "dcontext" || fail "${ID}" "docker help does not list dcontext"
pass "${ID}"
