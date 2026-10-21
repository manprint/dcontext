# t-14: create vs a leftover bootstrap container — ownership proof (Pitfall 6).
# Pre-creates a FOREIGN container named dcontext-<name>-bootstrap (what an
# interrupted create leaves behind). The create pre-check (D-31) must refuse it
# BEFORE any mutation: no env dir, no context, no env container, the FOREIGN
# container untouched, and an actionable hint. Rollback ordering after a late
# failure is covered by the create unit tests (rollback journal).
# The foreign fixture + env dir are registered as OWNED, so the EXIT trap
# removes them on every path — a mid-scenario `fail` used to leak the
# bootstrap container, which then wedged every later run on a name collision.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-14-create-teardown
need_daemon "${ID}"
need_jq "${ID}"

ENV=env-teardown
CN="dcontext-${ENV}"
BOOT="dcontext-${ENV}-bootstrap"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"

# Foreign fixture: occupies the bootstrap name (collision → deterministic
# pre-check refusal, no timing races). Registered BEFORE creation so the
# EXIT trap owns it even if the scenario fails between here and the cleanup.
# The pre-emptive rm heals a leftover from a pre-fix run — registration refuses
# a name that already exists, which would otherwise wedge the scenario forever.
docker rm -f "${BOOT}" >/dev/null 2>&1 || true
register_owned_fixture container "${BOOT}" root_data "${ENV_DIR}"
docker run -d --name "${BOOT}" alpine sleep 300 >/dev/null 2>&1 || fail "${ID}" "fixture setup"

out="$(docker dcontext create "${ENV}" 2>&1)"
rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "create must fail on a leftover bootstrap container"
assert_contains "${out}" "container '${BOOT}' already exists" "${ID} failure point"
assert_contains "${out}" "docker dcontext remove --force ${ENV}" "${ID} cleanup hint"

# Pre-mutation refusal: nothing of the environment exists.
[ -e "${ENV_DIR}" ] && fail "${ID}" "env dir must not be created"
docker context ls --format '{{.Name}}' | grep -qx "${CN}" && fail "${ID}" "context ${CN} must not be created"
docker ps -a --filter name="^${CN}\$" --format '{{.Names}}' | grep -qx "${CN}" && fail "${ID}" "env container must not exist"

# Ownership: create never touches the foreign bootstrap container.
assert_eq "$(docker inspect "${BOOT}" --format '{{.State.Running}}')" "true" "${ID} foreign bootstrap untouched"

# Self-cleaning: foreign fixture + root-owned env dirs. Done explicitly on the
# success path, then unregistered so the trap has nothing left to do.
docker rm -f "${BOOT}" >/dev/null 2>&1 || true
root_clean "${ENV_DIR}"
unregister_owned_fixture
pass "${ID}"
