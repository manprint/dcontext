# Requirements: v1.2 logging-helper

**Milestone:** v1.2
**Goal:** Deliver production-grade structured diagnostics and complete, side-effect-free help without changing data-plane output or existing command behavior.
**Phase range:** 08-10

## Logging Contract

- [x] **LOG-01** Invocation creates one `log/slog` logger scoped to that process invocation; no package-global logger or `slog.SetDefault` is used.
- [x] **LOG-02** Logger writes only to the command diagnostic writer (`stderr`); it never writes to stdout, archive streams, or Docker plugin metadata output.
- [x] **LOG-03** Logging policy accepts only documented `debug`, `info`, `warn`, and `error` levels and rejects invalid values before command mutation.
- [x] **LOG-04** Logging format is deterministic and machine-readable JSON by default, with any supported alternative explicitly documented and tested.
- [x] **LOG-05** Logging configuration has one documented precedence order: command flag, environment variable when supported, then default; no dcontext config file is introduced.
- [x] **LOG-06** Log records expose stable low-cardinality fields for command/operation, environment when applicable, result, duration in milliseconds, and classified errors when applicable.
- [x] **LOG-07** Logs use allowlisted or redacted attributes and never contain credentials, TLS key/certificate contents, guarded environment values, Docker auth data, archive contents, or raw sensitive arguments.
- [x] **LOG-08** Logger construction accepts injected writers and is unit-testable without process-global state or timing-dependent assertions.

## Command Observability

- [x] **CMD-01** Lifecycle, list, import, and export command boundaries emit a start/completion or equivalent outcome event with operation context and duration.
- [x] **CMD-02** Failed operations emit one classified structured failure event at the owning command boundary without duplicating, suppressing, replacing, or altering the returned error.
- [x] **CMD-03** Logging remains additive: existing status messages, prompts, exit codes, argument validation, guards, locks, and error text remain behaviorally compatible by default.
- [x] **CMD-04** Internal orchestration receives logging only through explicit options or context seams where needed; archive, renderer, filesystem, and SDK internals do not emit per-file, per-row, or payload logs.
- [x] **CMD-05** Concurrent command invocations can use separate injected loggers without races or cross-invocation fields/output.

## Stream and Helper Safety

- [x] **STR-01** `list --format json` stdout remains exactly parseable as its existing JSON contract when logging is enabled.
- [x] **STR-02** `list --quiet` stdout remains exactly one environment name per line when logging is enabled.
- [x] **STR-03** `export --stdout` stdout remains a valid archive byte stream with no log, status, prompt, or other text bytes.
- [x] **STR-04** Import stdin remains data-only input; all logging and diagnostics remain on stderr.
- [ ] **STR-05** Hidden `--archive-helper` dispatch occurs before normal logger initialization and preserves its existing marker, archive, stdout, stderr, and exit-code protocol without structured logs.
- [x] **STR-06** Existing error and stream behavior is covered with separate stdout/stderr assertions, including successful and failing commands and broken-pipe handling.

## Help Completeness

- [ ] **HLP-01** Root help and bare `docker dcontext` identify the plugin, explain private TLS dind environments and state location, and list exactly the seven user commands: `list`, `create`, `activate`, `deactivate`, `remove`, `export`, and `import`.
- [ ] **HLP-02** Every user command declares accurate usage, summary, positional-argument constraints, and command-specific flags in help output.
- [ ] **HLP-03** Help documents list formats, JSON/quiet precedence, lifecycle preconditions, mutation guards, remove confirmation/force behavior, export stopped/non-current requirements, export stdout piping, import file/stdin forms, name override, force replacement, and terminal-stdin rejection.
- [ ] **HLP-04** Export and import help include executable task-oriented examples for default file flow and stdout/stdin pipeline flow.
- [ ] **HLP-05** `command --help` and `help command` materially agree for every user command; unknown commands and invalid arity provide actionable usage and non-zero status without mutation.
- [ ] **HLP-06** Help succeeds with no Docker daemon, isolated HOME/DOCKER_CONFIG, Docker override environment variables, and unavailable state; it performs no daemon contact, registry mutation, lock acquisition, prompt, or lifecycle action.
- [ ] **HLP-07** Help output has stable documented stream and exit-status behavior and excludes helper protocol markers, operational diagnostics, and prompts.
- [ ] **HLP-08** Docker plugin invocation with supported Docker global flags does not corrupt help behavior; hidden archive helper remains excluded from normal command listings.

## Verification and Documentation

- [ ] **TST-01** Unit tests cover logger policy, level/format validation, writer routing, stable fields, redaction, error identity, and disabled levels.
- [ ] **TST-02** Unit or integration tests cover command event outcomes, concurrent invocation isolation, stdout/stderr separation, helper isolation, and unchanged error contracts.
- [ ] **TST-03** Automated UAT adds a help acceptance matrix for root, bare root, all seven commands, aliases (`help command`), invalid input, unknown command, hostile/no-daemon dependencies, and Docker global flags.
- [ ] **TST-04** Automated UAT verifies JSON, quiet, export-stdout archive, import-stdin, helper protocol, redaction, and failure-path stream purity with logging enabled.
- [ ] **TST-05** UAT inventory and documentation reconcile actual scenarios with required scenarios; each new behavior has automated coverage and host cleanup evidence under the repository testing contract.
- [ ] **DOC-01** User-facing documentation describes logging controls, defaults, stderr destination, stable fields/limitations, redaction policy, and stream-preservation guarantees.
- [ ] **DOC-02** Help text and testing documentation remain consistent with the implemented command/flag matrix and automated acceptance scenarios.

## Deferred Future Requirements

- **FUT-01** Persistent logging configuration file and rotation/retention policy.
- **FUT-02** OpenTelemetry or distributed trace/span export and cross-process correlation.
- **FUT-03** Per-file, per-row, or verbose Docker SDK/archive tracing and progress telemetry.
- **FUT-04** Localized help, broad help redesign, or generated documentation portal.
- **FUT-05** Direct unvalidated streaming optimizations that bypass stdin spooling or export integrity safeguards.
- **FUT-06** Additional logging sinks such as dedicated files, syslog, or remote collectors.

## Explicitly Out Of Scope

- Changing lifecycle semantics, Docker context behavior, archive format, import/export safety model, or existing stdout data schemas.
- Logging archive bytes, secrets, TLS material, Docker credentials, complete inherited environments, or arbitrary raw arguments.
- Exposing `--archive-helper` as a user-facing command or adding structured logs to its protocol.
- Adding a dcontext configuration database/file, external logging dependency, or global logger.
- Supporting macOS/Windows, rootless dind, multi-host orchestration, or a web UI.
- Manual-only verification; all user-facing requirements require automated unit, integration, or UAT evidence.

## Traceability

| Requirement | Phase | Verification | Status |
|---|---|---|---|
| LOG-01 | Phase 8 | 08-01 | Satisfied |
| LOG-02 | Phase 8 | 08-01 | Satisfied |
| LOG-03 | Phase 8 | 08-01 | Satisfied |
| LOG-04 | Phase 8 | 08-01 | Satisfied |
| LOG-05 | Phase 8 | 08-01 | Satisfied |
| LOG-06 | Phase 8 | 08-01 | Satisfied |
| LOG-07 | Phase 8 | 08-01 | Satisfied |
| LOG-08 | Phase 8 | 08-01 | Satisfied |
| CMD-01 | Phase 9 | TBD | Pending |
| CMD-02 | Phase 9 | TBD | Pending |
| CMD-03 | Phase 9 | TBD | Pending |
| CMD-04 | Phase 9 | TBD | Pending |
| CMD-05 | Phase 9 | TBD | Pending |
| STR-01 | Phase 9 | TBD | Pending |
| STR-02 | Phase 9 | TBD | Pending |
| STR-03 | Phase 9 | TBD | Pending |
| STR-04 | Phase 9 | TBD | Pending |
| STR-05 | Phase 10 | TBD | Pending |
| STR-06 | Phase 9 | TBD | Pending |
| HLP-01 | Phase 10 | TBD | Pending |
| HLP-02 | Phase 10 | TBD | Pending |
| HLP-03 | Phase 10 | TBD | Pending |
| HLP-04 | Phase 10 | TBD | Pending |
| HLP-05 | Phase 10 | TBD | Pending |
| HLP-06 | Phase 10 | TBD | Pending |
| HLP-07 | Phase 10 | TBD | Pending |
| HLP-08 | Phase 10 | TBD | Pending |
| TST-01 | Phase 10 | TBD | Pending |
| TST-02 | Phase 10 | TBD | Pending |
| TST-03 | Phase 10 | TBD | Pending |
| TST-04 | Phase 10 | TBD | Pending |
| TST-05 | Phase 10 | TBD | Pending |
| DOC-01 | Phase 10 | TBD | Pending |
| DOC-02 | Phase 10 | TBD | Pending |
