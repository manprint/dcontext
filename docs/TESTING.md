<!-- generated-by: gsd-doc-writer -->
# Testing

dcontext is tested at two levels: a Go unit test suite (no Docker daemon required) and an automated UAT scenario suite (`scripts/uat/`) that exercises the installed plugin against a real Docker daemon. A strict regression fixture guards the UAT runner's own result contract.

## Test framework and setup

- **Framework:** Go's standard `testing` package (module `dcontext`, `go 1.25.9`).
- **No external test dependencies** — the unit suite runs with `go test ./...` and never contacts a Docker daemon. Tests that need real flock contention or port binds use subprocess helpers (`exec.Command(os.Args[0], "-test.run=...")`) and `net.Listen` on loopback.
- **UAT suite** is plain bash (`set -uo pipefail`) with shared helpers in `scripts/uat/lib.sh`; it requires a host Docker daemon, `jq`, `curl`, and `python3`. Help acceptance is also runnable without Docker.

### Test file layout

| Location | Covers |
|---|---|
| `cmd/dcontext/*_test.go` | Cobra command wiring, guards, export/import command args, remove confirmation tokens |
| `internal/create/` | Create flow, name validation, port allocation, wait-for-ready, tagging |
| `internal/lifecycle/` | Activate/deactivate/remove/export/import orchestration, failure injection |
| `internal/archive/` | Tar/zstd pack/extract, symlink safety, metadata, space checks |
| `internal/registry/` | State scan, env.json read/write, mutation locks, port reservation |
| `internal/dockerops/` | Distribution error mapping, container stop, archive helper container config |
| `internal/contextops/` | Env-var guard, docker context resolution |
| `internal/list/` | Golden table/JSON/quiet output, hints, sorting |

## Running tests

| Command | Runs |
|---|---|
| `make test` | Unit suite: `go test ./...` |
| `make test-help` | Side-effect-free Cobra help and archive-helper isolation tests |
| `make test-e2e` | Automated UAT suite: `bash scripts/uat/run.sh` (unit suite + all `t-*.sh` scenarios + host-clean verification) |
| `make test-strict-regression` | Strict runner regression: `bash scripts/uat/run-strict-regression.sh` |
| `make test-all` | Full gate: strict regression + unit + e2e + `go vet ./...` |
| `go test ./internal/archive/...` | Unit tests for one package (standard Go test filtering applies, e.g. `-run TestRoundTrip`, `-count=1`) |

The UAT runner (`scripts/uat/run.sh`) is fully automated — no manual steps. It:

1. **Pre-flights:** aborts if `dcontext-*` containers, contexts, or `/tmp/dctx-uat.*` dirs already exist on the host (never touches pre-existing resources).
2. **Builds** the plugin via `make build` and runs the unit suite.
3. Runs the 26 required scenarios (`t-01-install-discovery` … `t-26-lock-busy`); exit code 77 (skip) is forbidden for required scenarios.
4. **Post-cleans:** verifies no `dcontext-*` resources or temp dirs remain, then validates the persisted `scripts/uat/results/RESULTS.json` against an exact-pass matrix.

Each scenario runs in an isolated `HOME`/`DOCKER_CONFIG`/`TMPDIR` under a fresh `/tmp/dctx-uat.XXXXXX` work dir, so it never touches the real Docker config. Exit-traps remove all owned fixtures (containers, contexts, root-owned dind data) via `register_owned_fixture`/`cleanup_owned_fixture` in `lib.sh`.

## UAT scenario coverage

The Go help tests cover the seven-command help matrix, hidden helper
exclusion, and help execution without logger initialization. Run them with
`make test-help` when Docker is unavailable.

The 26 required scenarios in `scripts/uat/` cover:

- **Install/discovery:** `t-01` metadata contract + plugin discovery.
- **List:** `t-02` zero-env (no daemon contact), `t-03` table reconcile (running vs stopped sizes), `t-04` ACTIVE marker, `t-05` missing state + hints, `t-06` pure JSON, `t-07` `-q` names, `t-08` corrupt env.json (no crash, no rewrite).
- **Create:** `t-09` happy path, `t-10` invalid name (mutation-free rejection), `t-11` duplicate (hard error before mutation), `t-12` concurrent creates (port uniqueness), `t-13` TLS negative (mTLS on end-to-end), `t-14` teardown with failure injection.
- **Lifecycle:** `t-15` activate, `t-16` deactivate, `t-17` remove `--force`, `t-18` env-var guard, `t-19` broken-state force removal, `t-20` current-context remove rules, `t-21` remove confirmation.
- **Export/import:** `t-22` golden export/import round trip, `t-23` hostile archive validation without mutation, `t-24` export preconditions, `t-25` force-import rollback.
- **Concurrency:** `t-26` real cross-process flock contention with global-lock availability.

Additional fixtures: `test-owned-fixture-cleanup.sh`, `test-t12-repeated.sh`, `test-t22-owned-fixture-cleanup.sh` exercise the harness's owned-fixture cleanup contract.

## Regression tests

Recent bugfixes carry dedicated regression tests:

- **Archive export (`internal/archive/archive_test.go`):**
  - `TestRoundTripPreservesAbsoluteSymlinkTarget` — rootfs-anchored absolute symlink (`/bin/busybox`) survives pack → inspect → extract.
  - `TestPackSkipsSpecialFilesInSourceTree` — FIFOs and unix sockets in the source tree are skipped, not archived.
  - `TestRoundTripPreservesSetgidStickyDirMode` — setgid+sticky dir modes (e.g. postgres `drwxrwsr-t`) survive the round trip.
  - `TestRoundTripPreservesEnvironmentContentAndMetadata` — content, modes, xattrs, symlinks, hard links.
  - Symlink safety: `TestInspectRejectsUnsafeSymlinkTargets`, `TestInspectAcceptsRootfsAnchoredAbsoluteSymlinkTargets`, `TestPackRejectsRelativeEscapingSymlinkTarget`, `TestValidateLinkRejectsMalformedTargets`.
  - `TestPackRejectsChangedSourceIdentityBeforeOutput` — no archive bytes written when the source changes mid-pack.
- **Port uniqueness (`internal/registry/lock_test.go`):**
  - `TestReservePortUsesDistinctLocksAndReleases`, `TestReservePortAcrossProcesses` — cross-process reservation.
  - `TestReservePortSkipsEnvClaimedPorts`, `TestReservePortSkipsAllEnvClaimedPorts` — reservation skips ports already claimed by other environments.
- **Activate stops rival port holders (`internal/lifecycle/activate_test.go`):**
  - `TestActivateStopsConflictingPortEnv` — a conflicting environment is stopped before activation.
  - `TestActivateLeavesDifferentPortEnvRunning`, `TestActivateStopConflictFailurePreservesTargetState`.
- **Mutation locks (`cmd/dcontext/mutation_lock_test.go`, `internal/registry/lock_test.go`):** busy-environment fail-fast before host construction, global-vs-environment lock ordering, subprocess lock contention.

## Coverage requirements

No coverage threshold is configured. There is no `coverageThreshold` in any test config, and no coverage tooling (`.nycrc`, c8) is present. Run `go test -cover ./...` manually if coverage reporting is needed.

## CI integration

No CI pipeline is configured — there is no `.github/workflows/` directory and no other CI configuration in the repository. The `make test-all` target is the local full gate: strict runner regression, unit suite, UAT e2e, and `go vet`.

## Known environmental caveats

- **`TestAllocatePortAscending`** (`internal/create/port_test.go`) binds `127.0.0.1:2375` as its fixture. If the host already holds port 2375, the test's bind fails and the test errors. This is a pre-existing environmental limitation, not a product regression.

## Writing new tests

- **Unit tests:** name files `*_test.go` alongside the package (e.g. `internal/lifecycle/activate_test.go`); test functions named `TestXxx(t *testing.T)`. Use `t.TempDir()` for state roots, `t.Setenv` for HOME/DOCKER_HOST isolation, and `clearMutationEnv(t)` (in `cmd/dcontext/mutation_lock_test.go`) to blank Docker override vars. For cross-process behavior (flock, lock contention), follow the subprocess-helper pattern: the helper test reads a trigger env var and exits early when unset.
- **UAT scenarios:** add `scripts/uat/t-<n>-<name>.sh`, source `lib.sh`, set `ID=<same-name>`, and register the scenario id in the `EXPECTED_IDS` array in `scripts/uat/run.sh` (and in the fixtures in `run-strict-regression.sh`). Required scenarios must exit 0 on pass and use `fail "${ID}" "..."` for failures — exit 77 (skip) is rejected by the strict validator. Scenarios must stay inside the isolated `WORK` dir (see `assert_work_only`) and register every fixture they create via `register_owned_fixture`.
- **Fixture cleanup:** the harness rejects residue (`*.tar.zst`, `*.tmp`, spool/import-stage/backup/helper files) under `WORK` via `assert_no_work_residue`; the suite runner additionally requires the host to be left with no `dcontext-*` resources.
