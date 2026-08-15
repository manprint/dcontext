# Technology Stack

**Project:** dcontext — production-grade structured logging milestone
**Researched:** 2026-08-15
**Confidence:** HIGH

## Existing Baseline

- Go module targets **Go 1.25.9**.
- CLI uses **Cobra v1.10.2** and Docker's official plugin framework.
- Direct dependencies already cover Docker API, zstd, file locks, and CLI plumbing.
- `github.com/sirupsen/logrus v1.9.3` exists only as an indirect dependency of the Docker dependency graph. Do not promote it or add another logging framework.
- Commands currently use injected Cobra output/error streams in most paths; `main.go` has explicit `os.Stderr` diagnostics for the archive helper. Stdout is a data/serialization channel and must remain clean.
- Runtime has no dcontext configuration file. Configuration surface is currently CLI flags plus standard Docker environment/config behavior.

## Recommended Stack

### Core Framework

| Technology | Version | Purpose | Why |
|---|---:|---|---|
| Go `log/slog` | Go 1.25.9 stdlib | Structured log records, levels, attributes, JSON/text handlers | Idiomatic modern Go; zero dependency; stable API; supports `slog.Level`, `slog.HandlerOptions`, `With`, groups, and test handlers |
| `io.Writer` | stdlib | Injectable log destination | Keeps command tests deterministic and avoids global output coupling |
| Cobra output streams | v1.10.2 | Command-aware stderr/stdout routing | `cmd.ErrOrStderr()` is correct diagnostic destination; `cmd.OutOrStdout()` remains reserved for command data |

### Database

None. Logging must not introduce persistent storage. Runtime state remains `~/.dcontext`; logs are emitted to the process stream.

### Infrastructure

| Technology | Version | Purpose | Why |
|---|---:|---|---|
| stderr | OS stream | Human diagnostics and structured log records | Existing Docker plugin contract and script safety require stdout purity |
| JSON handler | `log/slog` stdlib | Machine-readable production output | Works with journald, containers, CI, and log collectors |
| Text handler | `log/slog` stdlib | Developer-readable opt-in output | Useful locally without a second library; keep format explicit/configured |

### Supporting Libraries

| Library | Version | Purpose | When to Use |
|---|---:|---|---|
| `testing` | stdlib | Logger behavior tests | Capture `bytes.Buffer` or use a small recording `slog.Handler`; test fields, levels, and destination |
| `errors` | stdlib | Error identity and wrapping | Log stable error classification while preserving returned errors via `%w`/`errors.Is` |
| `context` | stdlib | Request/lifecycle correlation | Pass context through operations; use `slog.Logger.InfoContext`/`ErrorContext` where operation context exists |

## Configuration Recommendation

Add one explicit logging policy seam at command startup, not scattered environment reads:

1. Build logger from command options and an injected stderr writer.
2. Default to JSON on stderr at `INFO` (or the project’s chosen quiet default).
3. Support `--log-level` with a small validated set: `debug`, `info`, `warn`, `error`.
4. Support `--log-format` only if human text output is required; otherwise keep JSON as sole production format to avoid configuration complexity.
5. If environment configuration is needed for automation, use a narrowly scoped `DCTX_LOG_LEVEL`/`DCTX_LOG_FORMAT`; define precedence as flag > environment > default. Do not add a config file for this milestone.
6. Never log archive bytes, credentials, TLS key material, Docker socket paths when avoidable, or raw guarded environment-variable values.

Use `slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: level}))`. Avoid `slog.SetDefault` in library/internal packages; pass `*slog.Logger` or a small logger dependency through command/lifecycle boundaries. This prevents global state leaks across tests and keeps internal packages framework-free.

## stdout/stderr Separation

Hard contract:

- **stdout:** list table/JSON/quiet output, archive bytes for `export --stdout`, Docker plugin metadata output.
- **stderr:** logs, progress, warnings, errors, helper status lines.

Never construct a logger against `os.Stdout`. Prefer `cmd.ErrOrStderr()` at command boundary, then inject that writer into logger setup. For lifecycle/internal code, pass logger separately from archive/output writers. Tests must assert that serialized stdout remains byte-for-byte parseable when logging is enabled.

## Alternatives Considered

| Category | Recommended | Alternative | Why Not |
|---|---|---|---|
| Structured logger | `log/slog` | `zap` | Excellent performance, but external dependency and unnecessary API surface for CLI workload |
| Structured logger | `log/slog` | `zerolog` | Compact/high performance, but external dependency and less idiomatic standard integration |
| Legacy logger | `log/slog` | `logrus` | Existing only indirectly; maintenance/legacy compatibility does not justify adopting it |
| Basic diagnostics | `log/slog` | `log.Printf` | No typed attributes or consistent JSON schema; default destination risks stdout pollution |
| Configuration | Explicit root flags + injected options | New config file | Project intentionally has no dcontext config file; adds precedence and migration burden |
| Context correlation | `slog` attributes/context | OpenTelemetry logging stack | Existing OTel modules are transitive only; full telemetry is overbuilt for this milestone |

## Testing Guidance

- Unit-test logger construction for default level, format, and writer destination.
- Use a recording handler or buffer; assert JSON fields (`level`, `msg`, stable event/action keys), not timestamp text.
- Test disabled-level behavior with `logger.Enabled`/handler options.
- Test command execution with separate stdout/stderr buffers; parse stdout as JSON or zstd archive while asserting logs occur only in stderr.
- Test error paths retain returned error identity and emit useful structured attributes.
- Add UAT coverage for `list --format json` and `export --stdout` with logging enabled; archive/data streams must remain unmodified.
- Run existing gates: `make test`, `make test-e2e`, `go vet ./...`, or `make test-all`.

## Installation

```bash
# No new production dependency.
# Use Go standard library log/slog.
go test ./...
go vet ./...
```

## Sources

- Repository `go.mod` — Go 1.25.9, Cobra 1.10.2, existing dependency graph; Logrus is indirect.
- `cmd/dcontext/main.go` — plugin framework and stderr-only helper diagnostics.
- `docs/CONFIGURATION.md` — no dcontext config file; current flags/environment policy.
- `docs/TESTING.md` — standard `testing`, isolated stdout/stderr-sensitive UAT contract.
- `.planning/research/PITFALLS.md` and `ARCHITECTURE.md` — stdout reserved for data; diagnostics must use stderr.
- Go standard library `log/slog` package documentation — structured records, JSON/text handlers, levels, context-aware logging.
- Cobra `Command.ErrOrStderr` / `OutOrStdout` API documentation — injectable command streams.
