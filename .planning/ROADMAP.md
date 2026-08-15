# Roadmap: dcontext

## Overview

v1.2 adds invocation-scoped structured diagnostics, complete side-effect-free Cobra help, and automated proof that logging never corrupts existing data streams or helper protocols.

## Milestones

- ✅ **v1.0 Core dind Environments** - Phases 1-4 (shipped 2026-08-14)
- ✅ **v1.1 Import/Export Streaming** - Phases 5-7 (shipped 2026-08-15)
- ✅ **v1.2 logging-helper** - Phases 8-10 (completed 2026-08-15)

## Phases

- [x] **Phase 8: Logging Contract and Configuration** - Establish scoped slog policy, routing, schema, precedence, and redaction.
- [x] **Phase 9: Application Instrumentation and Error Boundaries** - Add additive boundary events while preserving behavior and streams.
- [x] **Phase 10: Cobra Help and Automated Quality Gates** - Complete declarative help, isolate helper mode, and certify all contracts through tests and UAT.

## Phase Details

### Phase 8: Logging Contract and Configuration
**Goal**: Users receive deterministic, redacted, invocation-scoped structured diagnostics on stderr without global state or data-plane changes.
**Depends on**: Phase 7
**Requirements**: LOG-01, LOG-02, LOG-03, LOG-04, LOG-05, LOG-06, LOG-07, LOG-08
**Success Criteria** (what must be TRUE):
  1. Each normal invocation can configure documented debug/info/warn/error logging and invalid configuration fails before mutation.
  2. Default log records are deterministic machine-readable JSON on stderr, with stable command/operation, environment, result, duration, and classified-error fields where applicable.
  3. Logger tests prove injected writers, disabled levels, concurrent isolation, and absence of process-global logger state.
  4. Diagnostics contain no credentials, TLS material, guarded environment values, Docker auth data, archive contents, or raw sensitive arguments.
**Plans**: TBD

### Phase 9: Application Instrumentation and Error Boundaries
**Goal**: Users can observe lifecycle, list, import, and export outcomes through additive boundary events while existing behavior and streams remain unchanged.
**Depends on**: Phase 8
**Requirements**: CMD-01, CMD-02, CMD-03, CMD-04, CMD-05, STR-01, STR-02, STR-03, STR-04, STR-06
**Success Criteria** (what must be TRUE):
  1. Lifecycle, list, import, and export invocations emit one start/completion or equivalent outcome event with operation context and duration.
  2. Failed operations emit one classified boundary failure while returned error identity, text, exit status, guards, locks, prompts, and validation remain compatible.
  3. Concurrent invocations keep logger output and fields isolated, and internal archive/filesystem/SDK paths produce no per-payload noise.
  4. With logging enabled, list JSON/quiet output, export archive stdout, and import stdin remain byte- and schema-pure with diagnostics on stderr.
**Plans**: TBD

### Phase 10: Cobra Help and Automated Quality Gates
**Goal**: Users can rely on complete, executable, side-effect-free help and automated certification of logging, streams, and hidden-helper compatibility.
**Depends on**: Phase 9
**Requirements**: STR-05, HLP-01, HLP-02, HLP-03, HLP-04, HLP-05, HLP-06, HLP-07, HLP-08, TST-01, TST-02, TST-03, TST-04, TST-05, DOC-01, DOC-02
**Success Criteria** (what must be TRUE):
  1. Root and all seven user commands expose accurate usage, constraints, flags, preconditions, safeguards, stream behavior, and executable import/export examples; aliases materially agree.
  2. Help succeeds with no daemon, isolated configuration, override environment variables, or unavailable state without Docker contact, mutation, locks, prompts, diagnostics, or helper markers.
  3. Hidden archive-helper dispatch preserves its marker, archive, streams, and exit protocol without normal structured logs, while normal help excludes it.
  4. Automated unit, integration, and UAT coverage proves logging policy, redaction, event outcomes, stream purity, failure contracts, help matrix, global flags, and clean-host evidence.
  5. User-facing logging documentation and testing documentation match implemented controls, fields, redaction, stream guarantees, command/flag matrix, and acceptance scenarios.
**Plans**: TBD

## Progress

| Phase | Plans Complete | Status | Verification Status | Completed |
|-------|----------------|--------|---------------------|-----------|
| 8. Logging Contract and Configuration | 1/1 | phase_complete | passed | 2026-08-15 |
| 9. Application Instrumentation and Error Boundaries | 1/1 | phase_complete | passed | 2026-08-15 |
| 10. Cobra Help and Automated Quality Gates | 1/1 | phase_complete | passed | 2026-08-15 |
