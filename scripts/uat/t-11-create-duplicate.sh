# t-11: create duplicate — hard error before any mutation, foreign resources
# untouched (A2/D-31, Pitfall 6 ownership). Each case uses a DIFFERENT env
# name so the pre-check under test is the one that fires (pre-checks run in
# order: env dir → container → context; an earlier hit short-circuits).
# (a) pre-created env dir + env.json → "already exists", dir untouched;
# (b) foreign container named dcontext-<name> WITHOUT env dir → error, the
#     FOREIGN container is left running (ownership: rollback removes only
#     observed IDs — the foreign one was never created by this run);
# (c) pre-created context → error.
# Scenario removes its own fixtures before exit (post-cleanup contract).
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-11-create-duplicate
need_daemon "${ID}"

# (a) env dir + env.json already present → hard error, dir untouched.
ENV=env-dupe
ENV_DIR="${HOME}/.dcontext/environments/${ENV}"
make_env "${ENV}" "29.7.2"
out="$(docker dcontext create "${ENV}" 2>&1)"
rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "create over existing env must fail"
assert_contains "${out}" "already exists" "${ID} (a) error message"
[ -f "${ENV_DIR}/env.json" ] || fail "${ID}" "(a) env.json must survive"
assert_eq "$(jq -r .status "${ENV_DIR}/env.json")" "stopped" "${ID} (a) env.json untouched"
rm -rf "${ENV_DIR}"

# (b) foreign container with the target name, NO env dir → error; foreign
# container must be left RUNNING (never removed: not observed by this run).
ENV2=env-dupe2
CN2="dcontext-${ENV2}"
# Registered before creation: a later assertion failure must not leak this
# daemon-side container onto the host (it would wedge every subsequent run).
register_owned_fixture container "${CN2}"
docker run -d --name "${CN2}" alpine sleep 300 >/dev/null 2>&1 || fail "${ID}" "(b) fixture setup"
out="$(docker dcontext create "${ENV2}" 2>&1)"
rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "create with existing container must fail"
assert_contains "${out}" "already exists" "${ID} (b) error message"
assert_eq "$(docker inspect "${CN2}" --format '{{.State.Running}}')" "true" "${ID} (b) foreign container untouched"
docker rm -f "${CN2}" >/dev/null 2>&1 || true

# (c) pre-created context → error (no env dir, no container for this name).
ENV3=env-dupe3
CN3="dcontext-${ENV3}"
docker context create "${CN3}" >/dev/null 2>&1 || fail "${ID}" "(c) fixture setup"
out="$(docker dcontext create "${ENV3}" 2>&1)"
rc=$?
[ "${rc}" -ne 0 ] || fail "${ID}" "create with existing context must fail"
assert_contains "${out}" "already exists" "${ID} (c) error message"
docker context rm "${CN3}" >/dev/null 2>&1 || true

pass "${ID}"
