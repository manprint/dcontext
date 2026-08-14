---
status: complete
phase: 03-activate-deactivate-remove
source: [03-01-SUMMARY.md, 03-02-SUMMARY.md, 03-03-SUMMARY.md]
started: 2026-08-13T19:19:41Z
updated: 2026-08-13T19:44:37Z
---

## Current Test

[testing complete]

## Tests

### 1. Env-var guard
expected: All four Docker override variables block lifecycle state reads and mutation before activate, deactivate, or remove; read-only list remains usable.
result: pass
source: automated
coverage_id: D1 / D5

### 2. Context switching and read-back
expected: Context use is performed through Docker CLI re-exec and verified by reading currentContext, including Docker's empty representation for default.
result: pass
source: automated
coverage_id: D2

### 3. Activate lifecycle
expected: A stopped environment starts, waits for TLS readiness, captures previousContext, switches to dcontext-<name>, persists running state, and repeated activation is idempotent.
result: pass
source: automated
coverage_id: D3 / D1

### 4. Deactivate lifecycle
expected: Deactivate warns on manual context changes, restores activation-time previousContext with default fallback, stops the environment, persists stopped state, and preserves state on stop failure.
result: pass
source: automated
coverage_id: D4 / D2

### 5. Stop semantics
expected: Missing or exited containers are handled idempotently; existing containers stop with a 10-second timeout and daemon errors propagate.
result: pass
source: automated
coverage_id: D5

### 6. Remove lifecycle
expected: Remove safely stops and removes the environment container, switches away from its current context, removes the context, helper-cleans root-owned data, and removes registry state.
result: pass
source: automated
coverage_id: D3

### 7. Broken-state recovery
expected: Force removal reconstructs targets from the dcontext-<name> namespace and cleans matching partial or corrupt environments without requiring parseable env.json.
result: pass
source: automated
coverage_id: D4

### 8. Full automated gate
expected: Build, vet, unit tests, UAT scenarios, and host-clean postcondition all pass.
result: pass
source: automated
coverage_id: D6

### 9. Activate end-to-end scenario
expected: t-15 activates a stopped environment and verifies running state, running container, and current dcontext context.
result: pass
source: automated
coverage_id: D1

### 10. Deactivate and remove end-to-end scenarios
expected: t-16 verifies previous-context restoration and stopped state; t-17 and t-20 verify safe removal, including current-context handling.
result: pass
source: automated
coverage_id: D2 / D3

### 11. Guard and broken-state end-to-end scenarios
expected: t-18 verifies all guard variables across mutating commands while list remains allowed; t-19 verifies corrupt-state force removal.
result: pass
source: automated
coverage_id: D4 / D5

### 12. Remove confirmation contract
expected: t-21 prompts on stderr for normal stopped-environment removal; only trimmed, case-insensitive `y`/`yes` confirms. Negative and EOF input exit non-zero without changing container, context, data directory, or env.json. Affirmative input completes ordered cleanup, and `--force` succeeds with stdin closed without prompting.
result: pass
source: automated
coverage_id: D7

## Automated Checks

- `go build ./...` — pass
- `go vet ./...` — pass
- `go test ./... -count=1` — pass
- `bash scripts/uat/run.sh` — pass: t-01 through t-20, host-clean
- `bash scripts/uat/t-21-remove-confirmation.sh` — pass: negative, EOF, affirmative, force, host-clean
- `bash scripts/uat/run.sh` — pass: t-01 through t-21, host-clean
- `make test-all` — pass: Go tests, full UAT, vet
- Playwright-MCP/UI checks — unavailable; Phase 3 has no UI-SPEC or frontend surface

## Summary

total: 12
passed: 12
issues: 0
pending: 0
skipped: 0
blocked: 0

## Gaps

[none]
