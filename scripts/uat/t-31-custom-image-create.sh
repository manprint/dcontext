#!/usr/bin/env bash
# t-31: custom-image create — both curated names end-to-end (CIM-18).
# Asserts: `docker dcontext create --custom-image <V>` exits 0 for BOTH
# curated names (compile-time map constants, custom.go:17-20); env.json
# {status:running, image==exact pinned ref (1.2.2 tag, never the floating
# tag — Pitfall 4), digest|startswith("sha256:"), version non-empty AND ==
# the env daemon's actual version (CIM-06 — no host pairing assert, D-51)};
# container running/privileged/host-network; deactivate→activate stop→start
# lifecycle.
# Warning contract (D-59): create stderr is captured but its presence is
# NEVER asserted — warning presence depends on host-vs-custom version match
# (D-51), unknowable against a live daemon; determinism lives in the Phase 12
# unit tests (create_test.go:339,356,515). Skips (exit 77) when the run.sh
# PRE-FLIGHT found ghcr unreachable (D-60). Self-cleaning per variant.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-31-custom-image-create
need_daemon "${ID}"
need_jq "${ID}"

# D-60 gate: ghcr-gated scenario — skip (exit 77) when the run.sh PRE-FLIGHT
# probe found ghcr unreachable. Exits BEFORE any fixture work; rc propagates
# through the lib.sh cleanup_owned_fixture EXIT trap (lib.sh:197,202) so
# run.sh records the skip.
[ "${UAT_GHCR_REACHABLE:-0}" = "1" ] || exit 77

for V in dind-official-full dind-official-full-minimal; do
  ENV="uat-cim-${V}"
  CN="dcontext-uat-cim-${V}"
  ENV_DIR="${HOME}/.dcontext/environments/uat-cim-${V}"
  # Register BEFORE create (Pitfall 6): a mid-scenario assertion failure must
  # not leak the daemon-side container onto the host.
  own_env "uat-cim-${V}"

  err_out="$(docker dcontext create --custom-image "${V}" "uat-cim-${V}" 2>&1)"
  rc=$?
  assert_eq "${rc}" "0" "${ID} ${V} create exit code"

  ej="${ENV_DIR}/env.json"
  [ -f "${ej}" ] || fail "${ID}" "${V} env.json missing at ${ej}"
  assert_eq "$(jq -r .status "${ej}")" "running" "${ID} ${V} env.json status"
  assert_eq "$(jq -r .image "${ej}")" "ghcr.io/manprint/${V}:1.2.2" "${ID} ${V} env.json image"
  jq -e '.digest | startswith("sha256:")' "${ej}" >/dev/null || fail "${ID}" "${V} env.json digest missing sha256 prefix"
  [ -n "$(jq -r .version "${ej}")" ] || fail "${ID}" "${V} env.json version empty"

  # .version must equal the env daemon's ACTUAL version (CIM-06 records
  # envVersion from post-boot verify on the custom path). No host-version
  # pairing assert (D-51 — host-vs-custom match unknowable on the custom path).
  env_ver="$(docker --context "${CN}" version --format '{{.Server.Version}}')"
  [ -n "${env_ver}" ] || fail "${ID}" "${V} context ${CN} not TLS-reachable"
  assert_eq "$(jq -r .version "${ej}")" "${env_ver}" "${ID} ${V} env version == env daemon version"

  # Container: running, privileged, host network (t-09:29-31 pattern). Host
  # queries pin the default context: the previous variant's activate made its
  # own env daemon the current context.
  assert_eq "$(docker_default inspect "${CN}" --format '{{.State.Running}}')" "true" "${ID} ${V} container running"
  assert_eq "$(docker_default inspect "${CN}" --format '{{.HostConfig.Privileged}}')" "true" "${ID} ${V} container privileged"
  assert_eq "$(docker_default inspect "${CN}" --format '{{.HostConfig.NetworkMode}}')" "host" "${ID} ${V} container host network"

  # Stop→start lifecycle: deactivate → stopped; activate → running
  # (deactivate precedent t-22:23).
  docker dcontext deactivate "uat-cim-${V}" >/dev/null 2>&1 || fail "${ID}" "${V} deactivate"
  assert_eq "$(jq -r .status "${ej}")" "stopped" "${ID} ${V} env.json stopped after deactivate"
  docker dcontext activate "uat-cim-${V}" >/dev/null 2>&1 || fail "${ID}" "${V} activate"
  assert_eq "$(jq -r .status "${ej}")" "running" "${ID} ${V} env.json running after activate"

  # Self-clean per variant: container + context, then root-owned env dirs (dind
  # wrote as root, Pitfall 7); the isolated-HOME EXIT trap removes the rest.
  # activate selected this env's context: leave it first, so the container
  # removal targets the host daemon and the context is not current.
  docker context use default >/dev/null 2>&1 || true
  docker_default rm -f "${CN}" >/dev/null 2>&1 || true
  docker context rm "${CN}" >/dev/null 2>&1 || true
  root_clean "${ENV_DIR}"
done

pass "${ID}"