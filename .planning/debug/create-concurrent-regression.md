---
status: diagnosed
trigger: "Diagnose regression in `scripts/uat/t-12-create-concurrent.sh` after Phase 4 Plan 04-01 lock enforcement. Read t-12 script/lib, current lock/mutation adapter/create command/create lifecycle code, relevant commits/summaries, and run the failing UAT with captured stderr/logs. Determine root cause and minimal safe fix. Do not modify production code yet unless debugger workflow requires a narrowly verified fix; prefer investigation and return exact file/line, causal sequence, and recommended patch/tests. Preserve unrelated changes."
created: 2026-08-14T00:00:00Z
updated: 2026-08-14T02:39:00Z
---

## Current Focus

bug_class: unknown; classify after reproduction
bug_class: concurrency
hypothesis: Phase 4 lock scope violates create's implicit invariant: unique port allocation requires serialization or durable reservation through daemon bind; t-12 regression has primary global-busy failure and secondary same-port race
test: full Go test/vet plus history/plan comparison; distinguish harness-only retry failure from production port collision; no code edits
expecting: lock API/unit gates pass, live concurrent create still fails, and no existing test covers independent create after global release
next_action: hand back exact causal sequence and recommended minimal patch/tests; production code remains unchanged pending approval

## Symptoms

expected: t-12-create-concurrent.sh passes after Phase 4 Plan 04-01 lock enforcement; concurrent creates obey lock/mutation contract and produce expected result
actual: t-12-create-concurrent.sh regressed after lock enforcement
errors: not yet captured
reproduction: run scripts/uat/t-12-create-concurrent.sh with stderr/log capture
started: after Phase 4 Plan 04-01 lock enforcement

## Eliminated

## Evidence

- timestamp: 2026-08-14T01:58:00Z
  checked: repository status and recent history
  found: working tree contains many pre-existing unrelated untracked `.opencode/` and `.planning/` artifacts plus modifications to `.planning/phases/04-export-import-locking/04-RESEARCH.md`; recent history includes completed 04-01 locking docs and 04-02 archive commits
  implication: preserve unrelated changes; use read-only investigation and avoid broad staging or checkout

- timestamp: 2026-08-14T02:02:00Z
  checked: t-12, UAT lib/runner, lock adapter/implementation, create command/lifecycle, 04-01/04-02 plans
  found: t-12 launches two creates in parallel but redirects both stdout and stderr to /dev/null; create acquires per-name lock before pinned host construction and holds it across full pipeline; lock global reservation is released before long work
  implication: direct child diagnostics are currently hidden; first experiment must capture harness output and inspect produced state/resources

- timestamp: 2026-08-14T02:06:00Z
  checked: unchanged t-12 execution with stdout/stderr capture
  found: exit 1; only visible output is `FAIL ... create env-c1 exit code: expected '0' got '1'`; child stderr is discarded by lines 16 and 18; dcontext-env-c1 and dcontext-env-c2 remain running after early assertion failure
  implication: outer log cannot distinguish application failure; fresh visible child run required; residual resources are test-created and must be cleaned before rerun

- timestamp: 2026-08-14T02:11:00Z
  checked: fresh isolated visible two-process create run after cleaning prior test containers
  found: env-c1 exits 1 with `acquire mutation lock: registry is busy`; env-c2 exits 0 and reaches running state on port 2375; no per-environment busy error; lock root contains `.lock` and `locks/`
  implication: failure occurs in shared global `TryLock` at internal/registry/lock.go:29-37, before create.Run or port allocation; t-12 exposes startup overlap, not env-name contention or port TOCTOU

- timestamp: 2026-08-14T02:18:00Z
  checked: Phase 4 plan/context/summary, pre-lock create commit, lock unit tests
  found: pre-lock `cmd/dcontext/create.go` held blocking global lock through `create.Run`; post-lock commit `8844d3d` changed create to retain only per-name lock; `04-01-PLAN.md` explicitly requires global `TryLock`, releases it before long work, and tests only same-name per-lock contention; `t-12` still assumes two independent creates both exit 0 and distinct ascending ports
  implication: confirmed contract mismatch: t-12's old proof relied on whole-pipeline global serialization, while Phase 4 intentionally removed that serialization; immediate global-busy failure is one observable regression, and port uniqueness is no longer protected by the new lock scope

- timestamp: 2026-08-14T02:24:00Z
  checked: fresh two-process create run with shell retry on `registry is busy` only
  found: loser no longer failed at lock; env-c2 reached running on port 2375, env-c1 also recorded port 2375 and failed after 60s TLS wait with `x509: certificate signed by unknown authority`; both processes passed lock acquisition and overlapped inside create.Run
  implication: global-busy retry is not a sufficient fix; Phase 4 exposes AllocatePort's documented bind-test TOCTOU (internal/create/port.go:23-24) because old whole-pipeline global lock had serialized allocation through container bind

- timestamp: 2026-08-14T02:31:00Z
  checked: `go test ./... -count=1`, `go vet ./...`, cleanup resource scan
  found: full Go test suite passes; vet passes; no dcontext containers/contexts remain after experiments; one earlier targeted create package run failed only because a leftover test container occupied 2375, then passed after cleanup
  implication: lock API/unit gates do not detect regression; failing behavior is live integration/concurrency-specific, and evidence supports minimal production fix plus UAT/regression coverage rather than changing unrelated files

- timestamp: 2026-08-14T02:39:00Z
  checked: RCA branches and falsification criteria
  found: code branch explains both `registry is busy` and released-port collision; environment/workload branch is simultaneous independent process startup; harness branch suppresses child stderr but does not create the failure; changing only UAT retries cannot make port allocation safe
  implication: root cause confirmed; recommend a create-specific port reservation boundary, not a generic global-busy retry or broad lock reversion

## Reasoning Checkpoint

reasoning_checkpoint:
  hypothesis: "Phase 4's nonblocking global TryLock is released before create.Run, but create.Run still depends on old whole-pipeline serialization for AllocatePort; this causes one concurrent create to fail at global acquisition and, if retried, allows both creates to select the same port because AllocatePort closes its probe before daemon bind."
  confirming_evidence:
    - "Visible fresh run: env-c1 exited `acquire mutation lock: registry is busy`; env-c2 succeeded. Error occurs before create.Run/port allocation at internal/registry/lock.go:29-37 and cmd/dcontext/create.go:53-57."
    - "Retry-only run: both creates entered create.Run; env-c2 became running on 2375 while env-c1 also recorded 2375 and failed after 60s TLS wait with x509 unknown-authority; internal/create/port.go:23-30 documents close-before-use TOCTOU."
    - "History shows pre-Phase-4 create held blocking global lock through create.Run, while 8844d3d changed it to per-environment lock only; t-12 still asserts both independent creates exit 0 and have distinct ports."
  falsification_test: "If two fresh independent creates can repeatedly pass with distinct ports while global reservation is released before allocation, or if instrumented execution shows the loser fails after port allocation for a cause unrelated to lock/port overlap, this hypothesis is wrong."
  fix_rationale: "Preserve short global lock for unrelated environments, but make create's port choice a serialized/durable reservation that remains protected until the chosen port is committed or the create rolls back; this restores the invariant without holding global lock across pull/readiness/archive work."
  blind_spots: "Not yet implemented or benchmarked a reservation API; exact safe handoff point (initial env.json write versus real daemon bind) needs design review. Existing port probe itself is not held, so state reservation must prevent reuse and rollback must release it."
  candidate_causes:
    - "code: nonblocking global TryLock returns registry busy; create's port allocation no longer has old global serialization"
    - "environment: t-12 starts two processes simultaneously; Docker/image/bootstrap timing determines contention winner and exposes the race"
    - "data/harness: t-12 discards child stderr, obscuring the specific lock error; this is observability loss, not production cause"
  and_gate: "no for the observed first failure: global TryLock loser alone makes t-12 fail. Yes for secondary same-port/TLS failure after retry: simultaneous overlap plus release-before-allocation TOCTOU are both required."

## Resolution

root_cause: "Phase 4 Plan 04-01 removed create's whole-pipeline blocking global lock and replaced it with nonblocking global TryLock plus long-lived per-environment lock. This is incompatible with create's port-allocation invariant: one contender can fail immediately at registry busy, and allowing both through leaves AllocatePort's close-before-use race unsynchronized, so both can record 2375 and one daemon fails readiness."
fix: "Not applied. Recommended: add create-specific serialized/durable port reservation spanning allocation through initial env.json reservation/daemon-bind handoff, while retaining short global scope for unrelated long Docker work. Do not fix with blind global-busy retry; do not restore global lock across full create pipeline unless accepting lost independent-environment concurrency."
verification: "Diagnosis reproduced live with captured child stderr; full go test ./... -count=1 and go vet ./... pass after cleanup; no production files modified. UAT requires regression rerun after approved fix."
files_changed: []
