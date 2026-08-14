---
status: diagnosed
trigger: "Diagnose Phase 4 verification gaps in `.planning/phases/04-export-import-locking/04-VERIFICATION.md`: latest `make test-all` t-25 failed because Docker mount comparison expected `data;certs;` but observed `certs;data;`, followed by leftover `dcontext-uat-force-rollback`; targeted t-25 later passed. Read t-25 script, UAT lib/run, lifecycle import rollback code/tests, relevant summaries, and run full/targeted scenarios with captured evidence. Determine root cause precisely: semantic mount-order comparison vs production invariant, and cleanup failure path. Recommend minimal safe fix and exact regression tests. Do not modify production/scripts yet. Return diagnosis with file/line evidence and fix scope."
created: 2026-08-14T00:00:00Z
updated: 2026-08-14T01:28:00Z
---

## Current Focus

bug_class: heisenbug-mandelbug (verification result varies because Docker runtime mount listing order is not stable; cleanup leak is deterministic after assertion failure)
known_pattern_candidate: environment/config ordering plus error-handling cleanup path
hypothesis: t-25 compares Docker's unordered Mounts collection as an exact serialized string; independently, its failure path exits before fixture cleanup, so run.sh post-clean sees the retained rollback environment
test: named lifecycle regressions and final targeted t-25 pass; compare all evidence and complete RCA branching for diagnose-only return
expecting: root cause set is exact-order UAT comparator plus failure-abort cleanup gap; no production fix justified
next_action: return structured ROOT CAUSE FOUND with line evidence, minimal safe fix scope, and exact regression tests; leave production/scripts unchanged

reasoning_checkpoint:
  hypothesis: "t-25 reports a false rollback-config mismatch because it exact-compares Docker `.Mounts` serialization, and the resulting `fail()` exits before fixture teardown, leaving the created rollback container for run.sh postclean."
  confirming_evidence:
    - "`bash -x scripts/uat/t-25-import-force-rollback.sh` directly observed expected `/var/lib/docker=...data;/certs=...certs;` versus actual `/certs=...certs;/var/lib/docker=...data;` at t-25:94, with identical semantic source/destination pairs."
    - "t-25:102-104 perform fixture removal only after assertions; lib.sh:17 `fail()` calls `exit 1`; reproduced failure left `dcontext-uat-force-rollback` in Created state until exact-name manual cleanup."
    - "dockerops/dind.go:67-74 defines the two binds; lifecycle/import.go:439-455 reuses the journaled config and has no order-sensitive logic; complete make test-all rerun and isolated t-25 later passed."
  falsification_test: "Show rollback changes a mount destination/source, image, privilege, or network mode; or show t-25 cleanup runs after a line-94 assertion failure and no Docker fixture remains without external cleanup."
  fix_rationale: "Canonicalizing mount pairs tests production's semantic bind invariant without changing lifecycle behavior; an owned-resource EXIT cleanup path prevents assertion failures from leaking Docker fixtures while preserving strict postclean detection."
  blind_spots: "No comparator fix was applied, so repeated post-fix stability and forced-failure cleanup are recommendations, not executed tests; no Docker API contract test was added to prove ordering across daemon versions."
  candidate_causes:
    - "code: t-25 exact-serializes `.Mounts` and fail-fast control flow bypasses explicit teardown"
    - "environment: Docker daemon/runtime returns equivalent `.Mounts` entries in different orders across original/recreated containers or suite runs"
    - "data: none found; source/destination pairs and container settings remained equivalent"
  and_gate: "yes for combined incident: semantic-order mismatch is required for t-25 failure, and fail-fast cleanup omission is required for the subsequent leftover resource; either alone does not produce both symptoms."

## Evidence

- timestamp: 2026-08-14T00:20:00Z
  checked: `04-VERIFICATION.md`, `t-25-import-force-rollback.sh`, `scripts/uat/lib.sh`, `scripts/uat/run.sh`, `RESULTS.json`, `04-UAT.md`, and `04-04-SUMMARY.md`
  found: t-25 line 56 records `.Mounts` as an ordered `Destination=Source;` string; line 94 compares it exactly. `fail()` exits immediately at lib.sh:17, so a failure at line 94 bypasses t-25 cleanup lines 102-104. `run.sh` executes each scenario in a command substitution and only post-checks at lines 64-76; it does not remove leftover Docker resources.
  implication: reversed `data`/`certs` inspection order can fail UAT without proving production config corruption; once assertion fails, the fixture remains and explains `dcontext-uat-force-rollback` post-clean failure.

- timestamp: 2026-08-14T00:22:00Z
  checked: `internal/dockerops/dind.go:42-75` and `internal/lifecycle/import.go:341-525`
  found: production creates the same two bind mounts (`data -> /var/lib/docker`, `certs -> /certs`) through `EnvContainerConfig`; force rollback reuses journaled `oldState.Config` when available (`import.go:439-455`) and otherwise derives the same config (`442`). No code compares or depends on Mounts slice order.
  implication: current evidence favors semantic mount equivalence plus a test cleanup-path defect, not a production mount-order invariant violation.

- timestamp: 2026-08-14T00:23:00Z
  checked: `internal/lifecycle/import_test.go:188-255`, git history, and current `RESULTS.json`
  found: focused lifecycle tests cover normal rollback and switch-away ordering, but no test asserts force rollback preserves container config semantically or exercises UAT failure cleanup. `RESULTS.json` has exactly one t-25 record with status `fail`; historical UAT/SUMMARY pass claims are stale.
  implication: regression coverage needs both canonicalized mount comparison and a failure-path cleanup assertion; docs need fresh full-run evidence after fix.

- timestamp: 2026-08-14T00:29:00Z
  checked: isolated `bash scripts/uat/t-25-import-force-rollback.sh`
  found: exit 0; output ended `PASS t-25-import-force-rollback`. Host default context had no dcontext containers/contexts and no `/tmp/dctx-uat.*` residue afterward. A root-owned fixture `find` permission diagnostic appeared, but script still passed.
  implication: targeted pass is repeatable in current isolated run but does not falsify the full-run-only failure; full suite must be tested for cross-scenario state/order sensitivity.

- timestamp: 2026-08-14T00:38:00Z
  checked: captured `make test-all` output and host state after 120-second tool timeout
  found: strict regression and Go tests passed; UAT passed t-01 through t-23, then make reported `test-e2e ... Terminado` before t-24 completed. Host had one exited suite-owned container `dcontext-uat-export-preconditions`; no dcontext context or `/tmp/dctx-uat.*` entry was listed.
  implication: this run was externally interrupted, not a reproduced t-25 failure. Its residue must be cleaned before a valid rerun; timeout bound was too short for full UAT.

- timestamp: 2026-08-14T00:42:00Z
  checked: exact leftover inspection/removal
  found: `docker inspect dcontext-uat-export-preconditions` showed an exited container with no labels; removed only that exact name. Default context now lists no dcontext containers/contexts/tmp dirs.
  implication: preflight is clean for next run; cleanup was manual investigation hygiene, not a production/script change.

- timestamp: 2026-08-14T00:50:00Z
  checked: complete `make test-all` rerun with 10-minute bound
  found: exit 0. Strict regression passed; Go tests passed; t-01 through t-26 each passed; host-clean and strict-status passed; `go vet ./...` passed. `RESULTS.json` now records t-25 pass. Default host has only pre-existing `default` and `test-fabio` contexts, no dcontext containers, and no `/tmp/dctx-uat.*`.
  implication: prior t-25 failure is not reproduced now; targeted/full reruns demonstrate environmental/order variability in Docker inspection. The semantic assertion remains invalid regardless of current pass.

- timestamp: 2026-08-14T00:58:00Z
  checked: second targeted t-25 under `bash -x`
  found: reproduction succeeded. `old_config` was `...|/var/lib/docker=<data>;/certs=<certs>;`; post-rollback inspection was `...|/certs=<certs>;/var/lib/docker=<data>;`. Script exited 1 at line 94. `fail()` then exited before cleanup line 102, confirming exact failure path and explaining why fixture cleanup is skipped.
  implication: mount mismatch is caused by comparing ordered Docker `.Mounts` output, not by changed mount destinations/sources or other container settings. Need inspect leftover resource before cleanup.

- timestamp: 2026-08-14T01:02:00Z
  checked: host state after failed targeted t-25 and exact-name cleanup
  found: leftover was `dcontext-uat-force-rollback` in `Created` state with no labels; no `dcontext-` context or `/tmp/dctx-uat.*` remained. Removed only exact container/context names; host returned to no dcontext resources.
  implication: post-clean reports the container because t-25's assertion aborts before its explicit `dcontext remove --force`; shared `lib.sh` EXIT trap deletes WORK but cannot remove Docker fixture resources.

- timestamp: 2026-08-14T01:07:00Z
  checked: temporary shell failure-path proof (`fail` calls `exit 1`; cleanup command placed after it)
  found: exit status was 1 and cleanup marker was absent.
  implication: this independently confirms shell control flow: any t-25 assertion failure skips lines 102-104; `lib.sh` EXIT trap only removes WORK, not Docker environment resources.

- timestamp: 2026-08-14T01:14:00Z
  checked: requested lifecycle regression command `go test ./internal/lifecycle -run 'TestExport|TestImportNormal|TestImportImageMismatchLeavesOldResourcesUntouched|TestForceImportSwitchesAwayBeforeOldRemoval|TestSourcePathReplacementDoesNotChangeSpoolBytes' -count=1`
  found: all named tests passed. These tests verify import rollback/switch-away and immutable source behavior, but none inspect a real Docker `.Mounts` ordering or t-25 shell cleanup after assertion failure.
  implication: production lifecycle code has focused passing coverage; missing regression is specifically UAT comparator semantics and scenario failure cleanup.

- timestamp: 2026-08-14T01:19:00Z
  checked: named lifecycle command plus final isolated t-25
  found: lifecycle command passed; t-25 passed. The only recurring non-fatal output is root-owned fixture `find` permission diagnostic from line 18; scenario still cleans host resources. This is unrelated to mount comparison.
  implication: current implementation is operationally green, but prior full-run failure remains a valid verification-gap diagnosis because comparator can reject equivalent state and failure path can leak Docker fixture until external cleanup.

## Symptoms

expected: Phase 4 verification should pass t-25 and leave no Docker resources or temporary rollback fixture after failures.
actual: Latest `make test-all` t-25 failed because comparison expected `data;certs;` but observed `certs;data;`; leftover `dcontext-uat-force-rollback` followed. Targeted t-25 later passed.
errors: Mount comparison mismatch: expected `data;certs;`, observed `certs;data;`; leftover `dcontext-uat-force-rollback`.
reproduction: Run `make test-all`; observe t-25 mount comparison failure and subsequent leftover resource. Run targeted t-25 afterward; it passes.
started: Latest Phase 4 verification run; exact introduction pending history/evidence review.

## Eliminated

## Evidence

## Resolution

root_cause: "Two contributing verification defects: (1) t-25 serializes Docker `.Mounts` in daemon-returned order and compares exact strings, although production invariant is set/semantic equality of destination-to-source binds; Docker returned `/certs` before `/var/lib/docker` on rollback while values remained equivalent. (2) t-25 uses fail-fast `fail()` (`exit 1`) before explicit fixture cleanup, so mount assertion failure bypasses `docker dcontext remove --force` and leaves `dcontext-uat-force-rollback`; `lib.sh` EXIT cleanup removes WORK only, while run.sh postclean detects but does not repair Docker leftovers."
fix: "No fix applied (diagnose-only). Minimal safe scope: normalize t-25 mount comparison by extracting mount pairs and sorting/canonicalizing them before comparison, while retaining assertions for image, privileged, network mode, destinations, and sources. Add failure-safe scenario cleanup that always removes the owned fixture/container/context and waits for holder/process cleanup before assertions or via an EXIT trap; do not weaken run.sh host-clean gate. Optionally harden postclean diagnostics/ownership, but do not have it delete resources because pre-existing resources must remain untouched."
verification: "Evidence: isolated t-25 pass; second `bash -x` t-25 reproduced exact mismatch and exit before cleanup; complete `make test-all` rerun exit 0 with t-01..t-26 pass, host-clean, strict-status, and vet; named lifecycle tests passed; host clean after exact-name cleanup. Original failing full run is not reproducible in current rerun, so semantic comparator diagnosis is based on direct mismatch observation and code contract, not a production behavior change."
files_changed: []
