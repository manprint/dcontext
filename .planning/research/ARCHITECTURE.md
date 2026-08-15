# Architecture Research: Structured Logging and CLI Help

**Domain:** Go Docker CLI plugin; additive observability and help UX
**Researched:** 2026-08-15
**Confidence:** HIGH

## Current System Overview

dcontext has strict command/output boundaries already suitable for additive logging:

```text
docker CLI/plugin.Run
        |
cmd/dcontext (Cobra command tree; only SDK boundary)
        |-- cmd.OutOrStdout(): table/JSON/quiet/archive bytes
        |-- cmd.ErrOrStderr(): hints, prompts, status diagnostics
        |-- returned error: Cobra/plugin framework renders failure on stderr
        |
internal orchestration
  lifecycle / create / list
        |
infrastructure seams
  dockerops (pinned host socket)
  contextops (Docker CLI re-exec)
  registry (atomic env state + locks)
  archive (PAX/zstd validation and streaming)
```

`main.go` has a separate hidden `--archive-helper` protocol. Archive bytes use
stdout; helper markers and errors use stderr. This path must never receive normal
logs.

## Existing Boundaries Relevant to Integration

| Boundary | Current contract | Safe integration point |
|---|---|---|
| Plugin entry | `plugin.Run` creates Cobra root and metadata | Initialize per-invocation logger before root execution; do not log to stdout |
| Root command | `newRootCmd()` owns command tree; bare root calls `cmd.Help()` | Configure persistent help metadata/flags here; preserve Cobra help output and exit behavior |
| Command output | Renderers write only `cmd.OutOrStdout()` | Keep structured logs on `cmd.ErrOrStderr()` or a dedicated stderr logger |
| Orchestration | Framework-free packages return errors and accept consumer-side seams | Add logger through options/context only where event detail is needed; avoid package-global logger |
| Docker host | `dockerops.NewHost()` pins `/var/run/docker.sock` | Log operation boundaries and timings at command/orchestration edge, not SDK internals |
| Context store | `contextops` re-execs Docker CLI | Log command intent/result, never credentials, cert contents, or full inherited environment |
| Archive helper | raw archive stdout protocol plus marker stderr | Disable structured logging in helper mode, or route only protocol diagnostics to existing stderr |

## Recommended Architecture

Use one invocation-scoped, stderr-only structured logger wired in `cmd/dcontext`
and passed downward explicitly where useful. Keep user-facing status lines and
rendered data unchanged. Default logger should be disabled or human-readable
unless an explicit diagnostic format/level is requested; this prevents existing
scripts from seeing new noise on stderr and preserves semantic behavior.

```text
main
  ├─ helper mode: protocol-only stderr/stdout (logging disabled)
  └─ plugin.Run
       └─ invocation logger (stderr, command fields, redaction)
            └─ root Cobra command
                 ├─ help metadata / command-specific examples
                 ├─ existing render output → stdout
                 └─ status + structured diagnostics → stderr
```

Logger fields should be stable and low-cardinality: `command`, `operation`,
`environment`, `result`, `duration_ms`, and error classification. Never log
archive paths blindly, environment variables, Docker auth data, TLS material,
archive contents, or raw command arguments when they may contain secrets.

CLI help belongs entirely in the Cobra layer. Add descriptions, examples,
argument/flag annotations, and persistent help/version behavior in `root.go` and
individual command constructors. Do not make help depend on Docker daemon,
registry scans, locks, or current context. `docker dcontext --help` must remain
zero-mutation and work with no daemon.

## Data and Error Flow

Normal command:

```text
argv → Cobra parse/help/validation
     → command preconditions and dependency construction
     → internal operation returns value/error
     → structured event (stderr) + existing status (stderr)
     → renderer/archive bytes (stdout)
     → returned error → plugin/Cobra stderr + non-zero exit
```

For `list --format json`, stdout must remain parseable JSON. For `list -q`, stdout
must remain one environment name per line. For `export --stdout`, stdout is an
archive stream and must contain zero log/status bytes. For import from stdin,
stdin is input-only; diagnostics remain stderr.

Error ownership should stay unchanged: internal packages return wrapped errors;
commands return them; top-level framework prints them. Logging an error must not
replace, unwrap, duplicate, or alter returned error text. Emit one event at the
boundary that knows operation context, preferably command layer, and avoid
logging the same error in every lower layer.

## Patterns to Follow

### Pattern 1: Invocation-scoped logger

Create logger from command flags/config once per invocation. Pass logger via a
small command runtime/options object or context. Avoid package globals: tests
run commands concurrently and internal packages are intentionally framework-free.

### Pattern 2: Separate data plane from diagnostic plane

`cmd.OutOrStdout()` remains data plane. `cmd.ErrOrStderr()` remains diagnostic
plane. Structured logging must use diagnostic plane, with an explicit opt-in if
machine consumers require silent stderr.

### Pattern 3: Help is static and local

Each command declares `Use`, `Short`, `Long`, `Example`, args, and flags beside
its constructor. Root owns persistent help conventions. Help path must not
construct `dockerops.Host`, acquire locks, read env state, or re-exec Docker.

### Pattern 4: Event lifecycle at orchestration boundaries

Emit `start`/`complete` or one completion event around create, activate,
deactivate, remove, export, import, and list reconciliation. Include duration
and classified failure. Do not instrument every filesystem/Docker call by
default; that creates noisy, unstable output and risks semantic drift.

## Anti-Patterns to Avoid

### Logging through stdout

Corrupts JSON, quiet output, and tar.zst streams. Existing UAT explicitly checks
JSON purity and quiet output; streaming UAT depends on byte-clean stdout.

### Global logger in internal packages

Creates test races, hidden dependencies, and accidental output from library code.
Use injected interface/options or context-bound logger.

### Logging inside helper mode

Breaks marker-framed helper protocol or archive stream assumptions. Detect helper
mode before normal plugin initialization and keep protocol output unchanged.

### Help implemented as runtime probing

Makes `--help` fail when Docker is unavailable and can mutate/read state. Keep
help metadata declarative.

### Changing Cobra error/help settings casually

`SilenceUsage`, `SilenceErrors`, custom error handlers, or altered output writers
can change exit text and duplicate/suppress existing errors. Lock behavior with
tests before changing any of these settings.

## Component Change Map (future implementation)

| Component | Recommended change | Semantic risk |
|---|---|---|
| `cmd/dcontext/main.go` | logger setup after helper dispatch; preserve plugin metadata | medium |
| `cmd/dcontext/root.go` | persistent diagnostic flags/config; richer help metadata | medium |
| command files | emit boundary events; improve examples/flag docs | medium |
| `internal/lifecycle`, `internal/create` | optional injected logger in run options only if detail needed | high; preserve interfaces/defaults |
| `internal/list` | no logging; retain pure composition/rendering | low |
| `internal/archive` | no normal logs; preserve io streams | high |
| UAT/unit tests | assert stdout byte purity, help no-daemon path, log schema/redaction | low |

## Verification Strategy

Existing unit tests cover Cobra argument/flag behavior, stable errors, render
goldens, lifecycle seams, locks, and archive safety. Existing UAT covers install,
list JSON/quiet purity, lifecycle, locking, archive roundtrip, stdin/stdout, and
cleanup.

Add automated checks before implementation closes:

| Check | Expected invariant |
|---|---|
| `docker dcontext --help` with no daemon | help succeeds, no state mutation, no Docker contact |
| every command `--help` | stable usage/examples/flags; no operation execution |
| `list --format json` with logging enabled | stdout parses as exact JSON; logs only stderr |
| `list -q` | names unchanged; no log bytes on stdout |
| `export --stdout` | stdout remains valid archive; logs/status only stderr |
| helper pack/extract | marker protocol and archive bytes unchanged; no structured events |
| failing command | same non-zero exit and core error text; one structured failure event |
| redaction | no env vars, credentials, cert paths/content, or sensitive args in logs |
| tests with injected buffers | deterministic logger output; no global state or races |

## Scalability and Operational Notes

| Concern | Current/safe approach |
|---|---|
| many environments | log operation summaries, not per-row/per-file events |
| concurrent commands | invocation-scoped logger plus existing locks; include env and operation fields |
| large archives | never log payload, sizes only if already available and non-sensitive |
| automation | keep stdout contracts immutable; offer explicit machine-readable logs on stderr or file only if required |
| backward compatibility | default behavior preserves current messages, streams, exit codes, and help success path |

## Sources

- `docs/ARCHITECTURE.md` — component boundaries, output discipline, plugin integration
- `cmd/dcontext/main.go`, `root.go`, `list.go`, command constructors — actual CLI/help/error flow
- `internal/lifecycle`, `internal/create`, `internal/archive`, `internal/dockerops`, `internal/contextops` — orchestration and infrastructure seams
- `scripts/uat/t-06-json-purity.sh`, `t-07-quiet-list.sh`, `t-27-export-stdout-to-rclone.sh`, `t-28-import-rclone-to-stdin.sh` — stdout/stderr and streaming contracts
- `.planning/PROJECT.md` — automated UAT and no-manual-test constraints
- Existing Go and command tests under `cmd/dcontext/` and `internal/` — stable error, rendering, and seam expectations
