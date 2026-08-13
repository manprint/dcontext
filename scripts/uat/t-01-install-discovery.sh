# t-01: install & discovery (VER-02) — metadata contract + plugin discovery.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-01-install-discovery

[ -x "${DOCKER_CONFIG}/cli-plugins/docker-dcontext" ] || fail "${ID}" "binary missing"
need_jq "${ID}"

meta="$("${DOCKER_CONFIG}/cli-plugins/docker-dcontext" docker-cli-plugin-metadata)"
assert_json "${meta}" "${ID}"
assert_eq "$(printf '%s' "${meta}" | jq -r .SchemaVersion)" "0.1.0" "${ID}"
assert_eq "$(printf '%s' "${meta}" | jq -r .Vendor)" "dcontext" "${ID}"

docker help | grep -q "dcontext" || fail "${ID}" "docker help does not list dcontext"
pass "${ID}"
