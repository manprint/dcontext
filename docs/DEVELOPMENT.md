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

## Build commands

All commands are defined in the `Makefile`.

| Command | Description |
|---------|-------------|
| `make build` | Compile the plugin binary to `./docker-dcontext` (`CGO_ENABLED=0 go build -trimpath -o docker-dcontext ./cmd/dcontext`) |
| `make install` | Build, then install the binary into `~/.docker/cli-plugins/` with mode 0755 |
| `make test` | Run the Go unit test suite (`go test ./...`) |
| `make test-e2e` | Rebuild the plugin, then run the automated UAT suite (`bash scripts/uat/run.sh`) — every `scripts/uat/t-*.sh` scenario plus the host/work-root leak checks, no manual steps |
| `make test-all` | Full gate: unit tests + e2e UAT + `go vet ./...` |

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
  dockerops/           host daemon operations over the pinned socket (pull, dind start, stop, size, distribution)
  lifecycle/           activate/deactivate/export/import/remove orchestration
  list/                list rendering (table/json/quiet, golden-test driven)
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
  - `cmd/dcontext/` — CLI-level tests including export/import and mutation-lock behavior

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

## Code style

- Go code is formatted with `gofmt` and checked with `go vet ./...` (part of `make test-all`). No third-party linter is configured.
- Diagnostics go to stderr; stdout stays pure for scriptable output (enforced by UAT scenario `t-06-json-purity`).
- No `.editorconfig`, ESLint/Prettier, or Biome configs exist — Go tooling is the standard.

## GSD-driven workflow

Development is driven by the GSD workflow tooling in `.opencode/gsd-core/` (version 1.10.0), with state under `.planning/`:

- Milestone v1.0 was executed as 4 phases (15 plans total):
  1. `01-scaffold-registry-list` (2 plans)
  2. `02-create-version-pairing` (3 plans)
  3. `03-activate-deactivate-remove` (3 plans)
  4. `04-export-import-locking` (7 plans)
- Phase plans, evidence, and summaries live under `.planning/`; archived v1.0 artifacts are in `.planning/milestones/v1.0-phases/`.
- Debug sessions are documented in `.planning/debug/` and resolved ones in `.planning/debug/resolved/` (e.g. `export-unsafe-link-target.md`, `activate-env-switch-fail.md`).

## Commit conventions

Conventional Commits style is used (see `git log`):

- `fix(scope): ...` — bugfixes, e.g. `fix(registry,lifecycle): enforce port uniqueness across envs; activate switches rivals`
- `feat(scope): ...` — features, e.g. `feat(04-07): harden t-22 mount and cleanup checks (823b624)`; the `feat(04-04)` commit is `add strict export import UAT`
- `docs(scope): ...` — documentation and phase evidence, e.g. `docs(debug): resolve activate-env-switch-fail session`
- `chore: ...` — maintenance, e.g. archiving milestone artifacts

Phase-scoped commits use the `NN-NN` phase prefix as scope (e.g. `docs(04-07): ...`).

## Branch conventions

No convention documented — no `CONTRIBUTING.md`, pull request template, or `.github/` directory exists in the repository.

## PR process

No PR process is documented in the repository (no `CONTRIBUTING.md`, no `.github/PULL_REQUEST_TEMPLATE.md`, no CI workflows). Recommended baseline for submissions:

- Run `make test-all` (strict runner regression + unit + e2e + vet) before submitting.
- Keep commits Conventional-Commit formatted per the conventions above.
- Include regression tests with bugfixes.