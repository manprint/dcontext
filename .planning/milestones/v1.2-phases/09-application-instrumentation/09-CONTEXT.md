# Phase 9 Context

## Decisions

- Instrument only command boundaries in `cmd/dcontext`; internal packages remain silent.
- Use invocation logger already stored in command context by the root pre-run hook.
- Emit one outcome event per lifecycle, list, import, and export execution. Success uses `result=ok`; failure uses `result=error` and classified error metadata.
- Measure elapsed duration at the boundary. Never log arguments, archive data, prompts, or returned error text.
- Preserve `RunE` error values unchanged and keep all command output routed through existing Cobra writers.
- Hidden archive helper remains outside Cobra and receives no structured events.

## Verification

- Unit tests assert outcome fields and error identity.
- Stream tests assert stdout remains data-only and diagnostics remain stderr-only.
- Race-enabled package tests cover separate injected loggers.
