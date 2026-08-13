# t-10: create invalid name — mutation-free rejection (D-31/D-32).
# Asserts: every bad name exits non-zero with a clear "invalid environment
# name" error, and NOTHING is created: no env dir, no env.json, no dcontext-*
# container, no context. The plugin never touches the daemon on this path.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-10-create-invalid-name
need_daemon "${ID}"

BAD_NAMES=("UPPER" "with space" "$(printf 'x%.0s' {1..64})" "dcontext-x")
for bad in "${BAD_NAMES[@]}"; do
  out="$(docker dcontext create "${bad}" 2>&1)"
  rc=$?
  [ "${rc}" -ne 0 ] || fail "${ID}" "create '${bad}' must exit non-zero"
  assert_contains "${out}" "invalid environment name" "${ID} '${bad}' error message"

  # No env dir (hence no env.json) for the failed name.
  [ ! -e "${HOME}/.dcontext/environments/${bad}" ] || fail "${ID}" "env dir created for '${bad}'"

  # No dcontext-* containers at all, and no contexts at all (host clean).
  cnt="$(docker ps -a --filter name=dcontext- --format '{{.Names}}' | wc -l)"
  assert_eq "${cnt}" "0" "${ID} no containers created"
  ctxs="$(docker context ls --format '{{.Name}}' | grep -c '^dcontext-' || true)"
  assert_eq "${ctxs}" "0" "${ID} no contexts created"
done

pass "${ID}"
