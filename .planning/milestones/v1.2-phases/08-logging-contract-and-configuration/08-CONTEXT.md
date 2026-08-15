# Phase 8: Logging Contract and Configuration - Context

**Status:** Ready for planning and execution

<domain>
## Phase Boundary
Implement invocation-scoped structured logging policy and construction. Do not instrument command boundaries or alter helper protocol; those belong to later phases.
</domain>

<decisions>
## Implementation Decisions
- Use stdlib `log/slog` with one logger constructed at normal invocation startup.
- Route logger to injected `cmd.ErrOrStderr()` only; JSON is the sole format in this phase.
- Resolve level as `--log-level`, then `DCONTEXT_LOG_LEVEL`, then `info`; accept only debug/info/warn/error.
- Expose stable fields through explicit helpers: command, operation, environment, result, duration_ms, error_class.
- Redact unknown/sensitive values rather than serializing arbitrary arguments.
- Keep hidden archive-helper dispatch before logger construction and free of structured logs.
</decisions>

<canonical_refs>
- `.planning/REQUIREMENTS.md`
- `.planning/PROJECT.md`
- `.planning/research/STACK.md`
- `.planning/research/ARCHITECTURE.md`
- `cmd/dcontext/main.go`
</canonical_refs>

<code_context>
- Cobra command writers are available through `cmd.ErrOrStderr()`.
- Existing commands reserve stdout for list/export data.
- No logging package or global logger exists.
</code_context>
</decisions>

<deferred>
Command instrumentation, help changes, alternate formats, and helper UAT remain later-phase work.
</deferred>
