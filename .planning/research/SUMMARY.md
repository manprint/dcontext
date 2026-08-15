# Project Research Summary

**Project:** dcontext — milestone v1.2 logging-helper
**Domain:** Go structured logging and Docker CLI plugin help/diagnostics
**Researched:** 2026-08-15
**Confidence:** MEDIUM

## Executive Summary

dcontext is a Cobra-based Docker CLI plugin with strict data-plane contracts: stdout carries list/JSON and archive bytes, while stderr carries diagnostics. Research recommends additive, invocation-scoped `log/slog` on stderr, injected from the command boundary, with no new dependency, no config file, and no global logger. Help remains declarative Cobra metadata and must work without Docker, state, locks, or mutation.

Milestone should prioritize stable logging construction, level/format policy, redaction, and helper-mode isolation before broad command instrumentation. Main risks are corrupting stdout/archive protocols, leaking secrets, changing existing error behavior, and emitting logs from hidden archive-helper mode. Preserve defaults and verify through separate stdout/stderr buffers plus black-box UAT.

## Key Findings

### Recommended Stack

Use Go 1.25.9 stdlib `log/slog`, `io.Writer`, `context`, `errors`, and `testing`; retain Cobra v1.10.2. Configure JSON logs to injected `cmd.ErrOrStderr()` with validated `debug|info|warn|error` levels. Avoid logrus, zap, zerolog, config files, and `slog.SetDefault`.

**Core technologies:**
- `log/slog`: structured records, levels, JSON/text handlers — zero production dependency.
- `io.Writer`: injectable destination — deterministic tests and stream isolation.
- Cobra streams: `ErrOrStderr` for diagnostics, `OutOrStdout` for data — preserves plugin contract.

### Expected Features

Research scope is mixed: FEATURES focuses on help completeness, while STACK/ARCHITECTURE focus on logging. For v1.2, treat logging-helper behavior as primary and help findings as adjacent acceptance coverage.

**Must have (table stakes):**
- Invocation logger with stable level/format policy and stderr-only output.
- Clean stdout for JSON, quiet list, archive streams, and helper protocol.
- Structured boundary events, error identity preservation, and redaction.
- Root/per-command help that is side-effect-free and documents diagnostics where relevant.

**Should have (competitive):**
- Stable low-cardinality fields: `command`, `operation`, `environment`, `result`, `duration_ms`, error class.
- Semantic help matrix and side-effect probe; task-oriented examples for import/export.
- Explicit environment configuration only if required, with flag > env > default precedence.

**Defer (v2+):**
- Persistent logging/config file, OpenTelemetry, localized/help redesign, per-file or per-row tracing, direct unvalidated streaming optimizations.

### Architecture Approach

Initialize logger after hidden helper dispatch and before normal plugin execution. Pass logger explicitly through command/runtime options or context; keep internal packages framework-free. Instrument orchestration boundaries, not SDK/filesystem internals. Keep help metadata local to Cobra constructors and data rendering unchanged.

**Major components:**
1. `main.go` — detect helper mode; disable normal logging there; initialize normal invocation logger.
2. `root.go`/commands — parse policy, enrich help, emit one boundary event per operation.
3. Internal orchestration — accept optional logger seams without changing defaults or error contracts.
4. Renderers/archive/UAT — enforce stdout byte purity, helper protocol stability, schema, and redaction.

### Critical Pitfalls

PITFALLS.md exists but documents shipped v1.1 streaming rather than v1.2 logging. Derive v1.2 risks from it and ARCHITECTURE/STACK:

1. **Logging stdout** — corrupts JSON, quiet output, or tar.zst; bind logger only to stderr and test byte purity.
2. **Logging in helper mode** — breaks marker/archive protocol; dispatch helper before normal logger setup.
3. **Global logger** — creates races and hidden output; use invocation-scoped injection.
4. **Secret-rich attributes** — credentials, TLS material, env values, archive contents, and sensitive args must never be logged; use allowlisted fields/redaction.
5. **Changed error/help behavior** — duplicate or suppressed errors and side-effectful help are regressions; preserve Cobra settings and lock behavior with tests.

## Implications for Roadmap

### Phase 1: Logging Contract and Construction
**Rationale:** Every later event depends on destination, defaults, schema, and lifecycle ownership.
**Delivers:** `slog` builder, injected writer, validated flags/env policy, stable fields, redaction tests.
**Addresses:** logging table stakes and stack recommendation.
**Avoids:** stdout pollution, global state, secret leakage.

### Phase 2: Command/Orchestration Instrumentation
**Rationale:** Add observability only after contract is fixed; command boundary owns operation context.
**Delivers:** start/completion/failure events for lifecycle, list, import/export; preserved status and errors.
**Uses:** invocation logger and explicit seams.
**Implements:** command and orchestration boundaries while leaving archive/data paths pure.

### Phase 3: Helper Isolation and Acceptance Matrix
**Rationale:** Hidden protocol and stream regressions are highest-impact integration risks.
**Delivers:** helper-mode no-log behavior, stdout/stderr tests, JSON/archive parsing, redaction and concurrent-invocation checks, help no-daemon UAT.
**Addresses:** side-effect-free help and stream contracts from FEATURES.
**Avoids:** protocol corruption, duplicate errors, accidental Docker/state access.

### Phase Ordering Rationale

- Establish policy before adding call sites.
- Instrument command boundaries before internals to control cardinality and error ownership.
- Verify helper and stream invariants end-to-end before declaring compatibility.

### Research Flags

Phases likely needing deeper research:
- **Phase 1:** confirm exact CLI flag/env precedence and backward-compatible default output expectations.
- **Phase 3:** validate Docker plugin/helper protocol and black-box UAT behavior in the actual harness.

Phases with standard patterns:
- **Phase 2:** `log/slog` injection and Cobra writer routing are well documented; repository seam review still required.

## Confidence Assessment

| Area | Confidence | Notes |
|------|------------|-------|
| Stack | HIGH | Repository and stdlib/Cobra guidance agree; versions explicit. |
| Features | MEDIUM | Strong help analysis, but scope overlaps v1.2 logging only partially. |
| Architecture | HIGH | Detailed repository boundary and data-flow analysis. |
| Pitfalls | MEDIUM | High-quality, but file targets v1.1 streaming; v1.2 risks are inferred. |

**Overall confidence:** MEDIUM

### Gaps to Address

- Confirm milestone v1.2 requirements: FEATURES and PITFALLS are not dedicated to logging-helper.
- Decide whether logs are enabled by default and whether text format is required.
- Define stable event schema and compatibility policy before implementation.
- Verify helper invocation detection and plugin exit/error rendering with black-box tests.
- Reconcile documented UAT scenario-count drift before acceptance.

## Sources

### Primary (HIGH confidence)
- `.planning/research/STACK.md` — Go/Cobra baseline, slog policy, stream and test contracts.
- `.planning/research/ARCHITECTURE.md` — component boundaries, data/error flow, integration patterns.
- Repository `cmd/dcontext`, `internal/`, `docs/TESTING.md` — actual plugin and UAT behavior.

### Secondary (MEDIUM confidence)
- `.planning/research/FEATURES.md` — help matrix, anti-features, and acceptance recommendations.
- `.planning/research/PITFALLS.md` — streaming/helper risks reused where applicable to logging.
- Go `log/slog` and Cobra stream documentation — API behavior.

---
*Research completed: 2026-08-15*
*Ready for roadmap: yes*
