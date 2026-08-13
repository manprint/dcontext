# t-14: create teardown — deterministic failure injection, ownership proof
# (Pitfall 6). Pre-creates a FOREIGN container named dcontext-<name>-bootstrap
# → the bootstrap step fails on the name collision AFTER env.json(creating)
# and AFTER the context was created → assert: context rolled back (removed);
# env.json still "creating" with the state hint; data dir exists; the FOREIGN
# bootstrap container is UNTOUCHED; no real env container was ever created.
# Scenario removes its foreign fixture before exit.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-14-create-teardown
need_daemon "${ID}"
need_jq "${ID}"

ENV=env-teardown
CN="dcontext-${ENV}"
BOOT="dcontext-${ENV}-bootstrap"
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"

# Foreign fixture: occupies the bootstrap name (collision → deterministic fail
# at the bootstrap step, no timing races).
docker run -d --name "${BOOT}" alpine sleep 300 >/dev/null 2>&1 || fail "${ID}" "fixture setup"

out="$(docker dcontext create "${ENV}" 2>&1)"
rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "create must fail on bootstrap name collision"
assert_contains "${out}" "start bootstrap container" "${ID} failure point"
assert_contains "${out}" "left in state 'creating'" "${ID} state hint"

# Context was created (step 7) → must be rolled back.
docker context ls --format '{{.Name}}' | grep -qx "${CN}" && fail "${ID}" "context ${CN} must be rolled back"

# env.json exists, status "creating"; env dir kept (D-29 one-way: the dir is
# NEVER deleted; docker creates bind sources only at container START, and the
# bootstrap failed at CREATE, so data/ never materializes — the preserved
# env dir + creating env.json are the invariants).
[ -f "${ENV_DIR}/env.json" ] || fail "${ID}" "env.json missing"
assert_eq "$(jq -r .status "${ENV_DIR}/env.json")" "creating" "${ID} env.json status"
[ -d "${ENV_DIR}" ] || fail "${ID}" "env dir missing"

# Ownership: the foreign bootstrap container is untouched, and the REAL env
# container was never created (it would have collided too — absent).
assert_eq "$(docker inspect "${BOOT}" --format '{{.State.Running}}')" "true" "${ID} foreign bootstrap untouched"
docker ps -a --filter name="^${CN}\$" --format '{{.Names}}' | grep -qx "${CN}" && fail "${ID}" "env container must not exist"

# Self-cleaning: foreign fixture + root-owned env dirs.
docker rm -f "${BOOT}" >/dev/null 2>&1 || true
root_clean "${ENV_DIR}"
pass "${ID}"
