<!-- generated-by: gsd-doc-writer -->
# Development: dcontext

dcontext is a Docker CLI plugin (`docker dcontext`) written in Go that manages isolated, TLS-secured Docker-in-Docker environments. This document covers the local development workflow: building, testing, layout, and conventions. For runtime behavior and configuration see [ARCHITECTURE.md](ARCHITECTURE.md) and [CONFIGURATION.md](CONFIGURATION.md).

## Local setup

1. Clone the repository:

   ```bash
   git clone <remote-url> dcontext
   cd dcontext
   ```

2. Build the plugin binary:

   ```bash
   make build
   ```

   Produces `./docker-dcontext` (CGO disabled for a static binary, `-trimpath` for reproducible builds).

3. Install it as a Docker CLI plugin:

   ```bash
   make install
   ```

   Copies the binary to `$(HOME)/.docker/cli-plugins/docker-dcontext` with mode 0755.

> **After any code change**, re-run `make install` — the running plugin is the installed binary, not the build output. Updating the plugin is an in-place overwrite of that binary.

Go `1.27.1` is required (see `go.mod`).

## Build commands

All commands are defined in the `Makefile`.

| Command | Description |
|---------|-------------|
| `make build` | Compile the plugin binary to `./docker-dcontext` (`CGO_ENABLED=0 go build -trimpath -ldflags "-X main.version=$(VERSION)" ...`); `VERSION` defaults to `git describe --tags --always --dirty` and is what `docker info` reports as the plugin version |
| `make install` | Build, then install the binary into `~/.docker/cli-plugins/` with mode 0755 |
| `make test` | Run the Go unit test suite (`go test ./...`) |
| `make test-race` | Run the unit suite under the race detector (`go test -race -count=1 ./...`) |
| `make test-help` | Daemon-free command-surface tests: the help matrix, the hidden-helper exclusion, and the `--archive-helper` marker protocol (`go test ./cmd/dcontext -run 'TestHelp|TestHelper|TestArchiveHelper' -count=1`) |
| `make test-e2e` | Rebuild the plugin, then run the automated UAT suite (`bash scripts/uat/run.sh`) — every `scripts/uat/t-*.sh` scenario plus the host/work-root leak checks, no manual steps |
| `make test-all` | Full gate: unit tests + race detector + e2e UAT + `go vet ./...` |

The full gate (`make test-all`) is the command to run before considering work complete.

## Project layout

```
cmd/dcontext/          Cobra command tree and Docker CLI plugin wiring
  main.go              entry point
  root.go              root command (newRootCmd() cobra wiring); plugin metadata (metadata.Metadata{...}) lives in main.go
  activate.go          activate command
  create.go            create command
  deactivate.go        deactivate command
  export.go            export command
  import.go            import command
  list.go              list command
  remove.go            remove command
  mutation_lock.go     cross-command mutation serialization
internal/
  archive/             archive pack/extract engine (PAX tar + zstd, Linux-specific pax_linux.go)
  contextops/          Docker context-store operations (create/use/remove, re-exec based)
  create/              create pipeline: port allocation, image tag resolution, TLS bootstrap, daemon wait
  dockerops/           host daemon operations over the pinned socket (pull, dind start, stop, size, distribution, archive helper)
  lifecycle/           activate/deactivate/export/import/remove orchestration
  list/                list rendering (table/json/quiet, golden-test driven)
  logging/             slog-based structured logging: level config (--log-level / DCONTEXT_LOG_LEVEL), redaction contract, pretty-print writer
  registry/            per-environment state registry (~/.dcontext/environments) + lock
scripts/
  uat/                 automated UAT scenarios (t-*.sh), shared helpers (lib.sh), and the runner (run.sh)
```

`internal/` packages are self-contained; the command layer in `cmd/dcontext` delegates to them and holds no domain logic.

## Testing

### Unit tests (Go)

- Standard `go test ./...`; test files live next to their sources: `cmd/dcontext/*_test.go`, `internal/**/*_test.go`.
- Notable suites:
  - `internal/create/` — port allocation, name validation, image tag pairing, daemon wait
  - `internal/lifecycle/` — activate/deactivate/export/import/remove orchestration
  - `internal/registry/` — state registry and lock behavior
  - `internal/list/` — golden-file driven rendering tests (`golden_test.go` + `testdata/`)
  - `internal/logging/` — slog level parsing, injected writers, disabled levels, concurrent isolation, pretty-print writer
  - `cmd/dcontext/` — CLI-level tests including export/import, export-to-stdout stream purity, mutation-lock behavior, help matrix, hidden-helper exclusion, archive-helper marker protocol, and instrumentation events

### UAT scenarios (shell)

- Scenario scripts live in `scripts/uat/`, named `t-<NN>-<slug>.sh` (e.g. `t-09-create-basic.sh`, `t-22-export-import-roundtrip.sh`).
- Each script sources `scripts/uat/lib.sh` for shared helpers, declares `ID=<name>`, and must `pass`/`fail` explicitly.
- `scripts/uat/run.sh` runs every `t-*.sh` it finds by glob (no id list to maintain) and writes results to `scripts/uat/results/RESULTS.json`. The Go unit suite is a separate `make test`.
- The runner enforces a host-clean contract by diff, not by veto: it snapshots the host `dcontext-*` container set up front (warning if non-empty, never deleting), and afterwards records `host-container-leak` and `work-root-leak` as pass/fail entries of their own. A leaked container or a surviving `/tmp/dctx-uat.*` root fails the run even if all scenarios passed.
- Register fixtures **before** creating them — `own_env <name>` for a `dcontext create` product, `register_owned_fixture container <name>` for a raw helper container — so the scenario's EXIT trap reclaims them when an assertion fails mid-scenario.
- UAT requires a Docker host; scenarios exercise the real plugin binary installed in `$DOCKER_CONFIG/cli-plugins`.

### Regression convention

Bugfixes are expected to ship with a regression test. Established examples:

- `fix(archive)` — rootfs-anchored absolute symlinks, special-file skipping, setgid/sticky mode encoding → covered by archive pack/extract tests and hardened UAT scenarios (`t-22`, `t-23`).
- `fix(registry,lifecycle)` — port uniqueness across environments; activating an environment stops rivals on the same port → covered by unit tests and the `t-12-create-concurrent` / `t-26-lock-busy` scenarios.
- Logging/stream regressions — log records must never reach stdout (reserved for list rendering and export archives) → pinned by `internal/logging/` unit tests and UAT scenarios `t-29-logging-contract` and `t-27`/`t-28` (export stdout / import stdin purity).
- `fix(cmd,lifecycle)` — `import --name` locked the archive's root name instead of the environment it writes → pinned by `cmd/dcontext/import_lock_test.go` (both directions) and `TestTargetNameIsTheLockedEnvironment`.
- `fix(dockerops)` — the archive helper's stream demux could outlive a cancelled call and keep writing into the caller's archive writer → pinned by `TestHelperTimeoutStopsWritingToCallerArchiveWriter` and `TestHaltableWriterDropsWritesAndNeverBlocksHalt`.
- `fix(archive)` — xattr buffer growth never triggered because the kernel signals an undersized buffer with `ERANGE`, not a short read → pinned by `internal/archive/xattr_linux_test.go`.
- `fix(archive,dockerops)` — overlay whiteouts were dropped on export and `trusted.overlay.*` xattrs were silently invisible to the unprivileged helper, so a restored container layer resurrected deleted files → pinned by `TestRoundTripPreservesOverlayWhiteouts`, `TestInspectAdmitsOnlyWhiteoutDeviceNodes` and the helper `CapAdd` assertion in `archive_helper_test.go`.
- `fix(dockerops)` — `list` SIZE was 1024× too small (busybox `du -s` reports KiB) → pinned by `TestHumanizeDuKiBScalesBlocksToBytes`.
- `fix(cmd)` — the root `PersistentPreRunE` shadowed the plugin framework's (no `--config`, no cancellation) and Ctrl-C killed commands mid-way without rollback → pinned by `TestInterruptContextCancelsFirstAndExitsOnThird` and `TestReexecPinsChildToPluginConfigDir`.
- `fix(lifecycle)` — a failed activate left the container running beside a `stopped` env.json; force import with `--name` persisted the archive's name; rollback ran under the cancelled command context; an archived port claimed by another environment was reused → pinned by `TestActivate_FailAt`, `TestForceImportWithNameOverridePersistsOverriddenName`, `TestImportRollbackUntagsPulledImageUnderLiveContext`, `TestImportReassignsPortClaimedByAnotherEnvironment`.
- `fix(create)` — names `.`/`..` passed validation (path components under the registry root) → pinned by `TestValidateNameInvalid`.
- `fix(lifecycle)` — `export --stdout` reported success over an archive truncated by a closed pipe → pinned by `TestExportToStdoutBrokenPipeWarnsInsteadOfClaimingSuccess` and the `brokenPipe` cases of `TestPackWithSIGPIPEClassificationAndCleanup`.
- `fix(lifecycle)` — import failed with "digest mismatch" once the archived tag moved, though the build is still addressable by digest → pinned by `TestImportPullsArchivedDigestWhenTagMoved`, `TestImportDigestPinReleasesOwnedTagAndFailsClosed`, `TestVerifyImageStateDigestReferenceSkipsTagCheck`.
- `fix(lifecycle)` — a failed activate left rivals stopped, the context switched, and (on an env.json write failure) the container running → pinned by `TestActivateFailureRestartsStoppedRivalAndRestoresContext` and the `context-use`/`write-env` cases of `TestActivate_FailAt`.
- `fix(cmd,lifecycle)` — the import spool lived in `$TMPDIR` (RAM on a tmpfs `/tmp`, and bind-mounted by the helper from a path the daemon may not see); it now lives in `~/.dcontext/tmp`, and a hard-killed import's orphan is swept by the next one (flock-guarded) → pinned by `TestSpoolFromReaderBuffersToTempAndReturnsEmptySourcePath` and `TestCreateSpoolSweepsOnlyOrphanedSpools`.
- `fix(archive)` end-to-end — `t-34-whiteout-roundtrip` deletes a file and replaces a directory inside a container in the env, and requires an identical `docker diff` after export → import.
- `fix(uat)` — `t-09`/`t-22` failed whenever the host's exact `docker:<version>-dind` was unpublished (the documented X.Y fallback) → `t-09` now asserts the warned fallback only when Docker Hub lacks that tag (`dockerhub_tag_state`), `t-22` compares image IDs plus the reference env.json implies.
- `fix(uat)` — the ghcr pre-flight kept the `:tag` in the token scope and manifest path (403/404), so `t-31`/`t-33` were skipped on every host; once running, `t-31` exposed host-side `docker inspect`/`rm` following the context `activate` had selected → both fixed in `scripts/uat/run.sh` and `t-31`.

A regression test has to fail against the old code. Verify that explicitly:
revert the fix locally, confirm the new test fails for the stated reason, then
restore it. A test that passes either way documents behavior but pins nothing.
The unit-test entries from `fix(archive,dockerops)` (whiteouts) onward were
checked this way — one mutation per fix, each test re-run against it and seen
failing, tree restored byte-for-byte — and `t-34` against a binary with
whiteout packing disabled. The older entries and the UAT-only fixes
(`t-09`/`t-22`, the ghcr probe) have not been mutation-checked.

## Dependencies and toolchain

The module targets Go `1.27.1` and pins `toolchain go1.27.3` (`go.mod`), the
first release with the crypto/x509 fix GO-2026-6809; `GOTOOLCHAIN=auto` (the
default) downloads it automatically for developers on an older toolchain. The build is
`CGO_ENABLED=0` and static, so the same binary is what gets bind-mounted into
the archive helper container.

Direct dependencies are the Docker CLI plugin framework and context store
(`github.com/docker/cli`), the moby API and client (`github.com/moby/moby/api`,
`github.com/moby/moby/client`), Cobra, `gofrs/flock`, `klauspost/compress`
(zstd), `golang.org/x/sys` (xattr/statfs syscalls), and the OCI/distribution
reference and digest packages.

To refresh them:

```bash
go get -u <direct module>...   # direct dependencies
go get -u=patch ./...          # patch-level updates for the transitive graph
go mod tidy
make test-all
```

`github.com/docker/cli` drives most of the transitive graph and occasionally
requires a matching bump of an indirect module it newly depends on (for
example `github.com/fvbommel/sortorder`); a build failure inside a vendored
docker/cli package is the signal to upgrade that indirect module rather than
to pin the CLI back.

## Code style

- Go code is formatted with `gofmt` and checked with `go vet ./...` (part of `make test-all`). No third-party linter is configured; `staticcheck ./...` is clean and worth running before a release.
- Diagnostics go to stderr; stdout stays pure for scriptable output (enforced by UAT scenario `t-06-json-purity` and the logging-contract scenario `t-29`).
- No `.editorconfig`, ESLint/Prettier, or Biome configs exist — Go tooling is the standard.

## GSD-driven workflow

Development is driven by the GSD workflow tooling in `.opencode/gsd-core/` (version 1.10.0), with state under `.planning/`:

- **v1.0 Core dind Environments** (shipped 2026-08-14) — 4 phases, 15 plans:
  1. `01-scaffold-registry-list` (2 plans)
  2. `02-create-version-pairing` (3 plans)
  3. `03-activate-deactivate-remove` (3 plans)
  4. `04-export-import-locking` (7 plans)
- **v1.1 Import/Export Streaming** (shipped 2026-08-15) — 3 phases, 4 plans:
  5. `05-import-streaming`
  6. `06-stdout-export`
  7. `07-dockerized-rclone-stdin-stdout-uat`
- **v1.2 Logging and Quality Gates** (shipped 2026-08-15) — 3 phases, 3 plans:
  8. `08-logging-contract-and-configuration`
  9. `09-application-instrumentation`
  10. `10-cobra-help-quality-gates`

- Phase plans, evidence, and summaries live under `.planning/`; shipped milestone artifacts are archived in `.planning/milestones/v<X.Y>-phases/` (v1.0, v1.1, v1.2).
- Debug sessions are documented in `.planning/debug/` (e.g. `create-concurrent-regression.md`, `t25-mount-order-cleanup.md`) and resolved ones in `.planning/debug/resolved/` (e.g. `export-unsafe-link-target.md`, `activate-env-switch-fail.md`).

## Commit conventions

Conventional Commits style is used (see `git log`):

- `fix(scope): ...` — bugfixes, e.g. `fix(registry,lifecycle): enforce port uniqueness across envs; activate switches rivals`
- `feat(scope): ...` — features. Two scope styles are in use:
  - milestone phase scope, e.g. `feat(08): add logging contract configuration`, `feat(10): complete help and quality gates` (single-phase scope in current milestones; v1.0-era commits used the `NN-NN` plan prefix, e.g. `feat(04-04): add strict export import UAT`)
  - quick-task scope, e.g. `feat(quick-260817-ouf): pretty-print slog JSON logs with trailing blank line`
- `docs(scope): ...` — documentation and phase evidence, e.g. `docs(quick): plan pretty-print slog JSON logs on stderr`
- `chore: ...` — maintenance, e.g. `chore: archive v1.2 milestone`

## Branch conventions

No convention documented — no `CONTRIBUTING.md`, pull request template, or `.github/` directory exists in the repository.

## PR process

No PR process is documented in the repository (no `CONTRIBUTING.md`, no `.github/PULL_REQUEST_TEMPLATE.md`, no CI workflows). Recommended baseline for submissions:

- Run `make test-all` (unit + race + e2e + vet) before submitting.
- Keep commits Conventional-Commit formatted per the conventions above.
- Include regression tests with bugfixes.
