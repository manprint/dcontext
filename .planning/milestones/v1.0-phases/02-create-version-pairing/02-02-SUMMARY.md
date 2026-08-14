---
phase: 02-create-version-pairing
plan: 02
subsystem: create
tags: [create, dind, tls, two-phase-start, rollback, write-ahead, concurrency, mTLS]

# Dependency graph
requires:
  - phase: 02-create-version-pairing
    plan: 01
    provides: ValidateName (LIFE-08), AllocatePort (D-20/D-21), HostVersion+ResolveTag (VER-01, D-35), env.json schema with Port+Digest, Host facade (DistributionInspect+ServerVersion), ErrTagNotFound sentinel
provides:
  - `docker dcontext create <name>` end-to-end: two-phase dind start (bootstrap certs → explicit dockerd CMD on the allocated loopback port), TLS wait-ready, pairing verify, write-ahead env.json(creating→running) with ownership-aware rollback (LIFE-01, STATE-03, SEC-02, VER-01)
  - dockerops: PullImage (JSONMessages progress), Bootstrap/EnvContainerConfig, RunContainer (ID ownership), RemoveContainer(Force), WaitForCertFiles, EnvInfo/EnvServerVersion
  - contextops: Create (TLS cert paths via re-exec, D-16) / Remove (idempotent)
  - e2e suite t-09..t-14 (happy path, mutation-free, duplicate/ownership, concurrency, mTLS negative, deterministic teardown)
affects: [03-*, verifier, gsd-verify-work]

# Actuals (#2632) — chars/4 over the realized diff (+62,127 chars)
actuals:
  tokens: 15532
  tasks: 3
  commits: 4

# Tech tracking
tech-stack:
  added: [] # no new dependencies — moby client v0.5.1 used as-is (verified live API shapes)
  patterns:
    - Consumer-side interface seams over HostOps/CtxOps/Waiter/Verifier/PortAlloc for daemon-free per-step failure-injection tests (fake RunContainer writes certs via the /certs bind — mirrors the real bootstrap entrypoint)
    - Write-ahead + ownership rollback (D-28/D-29): observed-ID-only teardown in reverse creation order; env.json stays 'creating', env dir never deleted
    - Two-phase dind start (Pattern 1, SEC-02): short-lived official-entrypoint bootstrap generates TLS material; the real container overrides CMD with an explicit loopback-only dockerd (entrypoint's fixed 0.0.0.0:2376 never used)
    - Exact-name container lookup via anchored regex filter (docker 'name' filter is a prefix match — verified live)
    - Root-owned cleanup via helper container in the UAT harness (dind writes as root; Pitfall 7)

key-files:
  created:
    - cmd/dcontext/create.go
    - internal/create/create.go
    - internal/create/wait.go
    - internal/create/create_test.go
    - internal/create/wait_test.go
    - internal/dockerops/dind.go
    - internal/dockerops/pull.go
    - internal/dockerops/info.go
    - internal/contextops/create.go
    - internal/contextops/remove.go
    - scripts/uat/t-09-create-basic.sh
    - scripts/uat/t-10-create-invalid-name.sh
    - scripts/uat/t-11-create-duplicate.sh
    - scripts/uat/t-12-create-concurrent.sh
    - scripts/uat/t-13-create-tls-negative.sh
    - scripts/uat/t-14-create-teardown.sh
  modified:
    - cmd/dcontext/root.go
    - internal/dockerops/dockerops.go
    - internal/dockerops/container.go
    - internal/contextops/reexec.go
    - scripts/uat/lib.sh

key-decisions:
  - "Deviation (Rule 3, blocking): `docker context create` READS the TLS cert files at creation time (dead endpoint OK, missing files fail — 'unable to create docker endpoint config: open .../ca.pem: no such file or directory', verified live). Research assumption wrong: bootstrap cert generation moved BEFORE the context create (D-22 mechanism ahead of the D-28 context step). New order: pre-checks → resolve tag → port → WriteEnv(creating) → bootstrap+certs → context create → pull → env container → WaitReady → verify → WriteEnv(running)"
  - "Deviation (Rule 1): docker's ContainerByName 'name' filter is a PREFIX match — filter 'dcontext-a' matches 'dcontext-a-bootstrap'. Pre-check and lookups false-positived on name-colliding siblings; fixed with anchored regex ^/<name>$ (API names carry the leading slash), regexp-quoted. Found by t-14"
  - "moby v0.5.1 API reality (Rule 1/3): ContainerCreateOptions (not types.ContainerCreateConfig), ContainerStart(ctx,id,opts), Info→SystemInfoResult, ImagePull→ImagePullResponse.JSONMessages(ctx) iter.Seq2, jsonstream.Progress is a struct (Current/Total) — plan's api/types signatures adapted throughout"
  - "WaitReady = cert pre-check → TLS ping loop (500ms/60s, D-25); pingerFactory seam keeps daemon-free unit tests"
  - "Pairing mismatch (D-26/A4): warning + env.json records ACTUAL env version (never a hard failure); vfs driver = warning only (never assert overlay2)"
  - "Rollback removes ONLY observed IDs (envID/bootID/ctxCreated), reverse order; foreign resources never touched (Pitfall 6) — pinned by t-11(b) and t-14"
  - "Global flock (D-05) held for the WHOLE pipeline in cmd (not just state writes) — serializes env.json transitions AND port allocation; t-12 proves distinct ports"
  - "t-14 data-dir assertion adjusted: docker creates bind sources only at container START; the bootstrap fails at CREATE so data/ never materializes — env dir + env.json(creating) are the D-29 invariants"
  - "t-13 plaintext: dockerd's TLS listener answers plaintext HTTP/1.1 with 400 'malformed request' (curl exits 0) — invariant is the _ping API never answers 'OK' over plaintext"

patterns-established:
  - "Per-step failure injection: unit tests fail Run at context-create/pull/bootstrap-create/env-create/wait-ready and assert the exact observed-ID teardown list (create_test.go)"
  - "UAT harness root-cleanup: cleanup trap root_cleans WORK first (helper container), so FAIL paths too leave the host clean for run.sh post-cleanup"
  - "e2e determinism: t-14 uses a pre-created foreign bootstrap-name fixture (collision at CREATE — no timing races); t-11 uses distinct env names per case because pre-checks short-circuit in order (env dir → container → context)"

requirements-completed: [LIFE-01, STATE-03, SEC-02, VER-01]

# Coverage metadata (#1602)
coverage:
  - id: D1
    description: "`docker dcontext create <name>` end-to-end happy path: bootstrap-generated TLS certs, explicit loopback-only dockerd CMD, wait-ready TLS ping, pairing verify, env.json creating→running with port+digest+version recorded, pull of the resolved docker:<tag>-dind ref (LIFE-01, VER-01)"
    requirement: LIFE-01
    verification:
      - kind: unit
        ref: "internal/create/create_test.go#TestRunSuccess"
        status: pass
      - kind: e2e
        ref: "scripts/uat/t-09-create-basic.sh"
        status: pass
    human_judgment: false
  - id: D2
    description: "mTLS end-to-end (SEC-02): daemon binds 127.0.0.1:<allocated port> ONLY via explicit dockerd CMD (never the entrypoint's fixed 0.0.0.0:2376); TLS ping with client certs succeeds; TLS without client cert rejected; plaintext never answers the API; positive control via the CLI context"
    requirement: SEC-02
    verification:
      - kind: e2e
        ref: "scripts/uat/t-13-create-tls-negative.sh"
        status: pass
      - kind: e2e
        ref: "scripts/uat/t-09-create-basic.sh#TLS-reachable context"
        status: pass
    human_judgment: false
  - id: D3
    description: "Ownership-aware rollback + write-ahead (STATE-03, D-28/D-29, Pitfall 6): every failure point removes only observed IDs in reverse order, env.json stays 'creating' with the state hint, env dir never deleted; foreign containers/contexts untouched; deterministic teardown e2e"
    requirement: STATE-03
    verification:
      - kind: unit
        ref: "internal/create/create_test.go#TestRunFailContextCreate"
        status: pass
      - kind: unit
        ref: "internal/create/create_test.go#TestRunFailPull"
        status: pass
      - kind: unit
        ref: "internal/create/create_test.go#TestRunFailBootstrapCreate"
        status: pass
      - kind: unit
        ref: "internal/create/create_test.go#TestRunFailEnvContainerCreate"
        status: pass
      - kind: unit
        ref: "internal/create/create_test.go#TestRunFailWaitReady"
        status: pass
      - kind: e2e
        ref: "scripts/uat/t-14-create-teardown.sh"
        status: pass
      - kind: e2e
        ref: "scripts/uat/t-11-create-duplicate.sh#foreign container untouched"
        status: pass
    human_judgment: false
  - id: D4
    description: "Invalid/duplicate names rejected with a clear error BEFORE any mutation (D-31/A2): no env dir, no env.json, no container, no context on the failure path (LIFE-01)"
    requirement: LIFE-01
    verification:
      - kind: unit
        ref: "internal/create/create_test.go#TestRunPrecheckEnvDirExists"
        status: pass
      - kind: unit
        ref: "internal/create/create_test.go#TestRunPrecheckContainerExists"
        status: pass
      - kind: unit
        ref: "internal/create/create_test.go#TestRunPrecheckContextExists"
        status: pass
      - kind: e2e
        ref: "scripts/uat/t-10-create-invalid-name.sh"
        status: pass
      - kind: e2e
        ref: "scripts/uat/t-11-create-duplicate.sh"
        status: pass
    human_judgment: false
  - id: D5
    description: "Concurrency (D-20 value proof, LIFE-01): two parallel creates land on DISTINCT ascending-scanned loopback ports (>=2375), both TLS-reachable and running; global flock serializes state writes (env.json files parse cleanly)"
    verification:
      - kind: e2e
        ref: "scripts/uat/t-12-create-concurrent.sh"
        status: pass
    human_judgment: false
  - id: D6
    description: "Full automated gate: unit suite + e2e t-01..t-14 pass under run.sh with host-clean pre-flight AND post-cleanup (zero dcontext-* containers/contexts/tmp dirs left behind)"
    verification:
      - kind: e2e
        ref: "scripts/uat/run.sh"
        status: pass
      - kind: unit
        ref: "go test ./..."
        status: pass
      - kind: unit
        ref: "go vet ./..."
        status: pass
    human_judgment: false
  - id: D7
    description: "WaitReady poll mechanics (D-24/D-25): cert pre-check before ANY ping (pinger never constructed on missing certs), success on first/last poll, timeout error carries the last ping error"
    verification:
      - kind: unit
        ref: "internal/create/wait_test.go#TestWaitReadySuccessFirstPing"
        status: pass
      - kind: unit
        ref: "internal/create/wait_test.go#TestWaitReadySucceedsAfterPolls"
        status: pass
      - kind: unit
        ref: "internal/create/wait_test.go#TestWaitReadyTimeoutIncludesLastError"
        status: pass
      - kind: unit
        ref: "internal/create/wait_test.go#TestWaitReadyCertPrecheck"
        status: pass
    human_judgment: false

# TDD Gate Compliance
Plan Task 2 was declared TDD-style (test-first per-step failure injection). The Task 1 tracer had ALREADY built the production seams (Run consumes HostOps/CtxOps/Waiter/Verifier/PortAlloc), so the RED run failed on test-scaffold bugs (certs must be written by the fake bootstrap bind — pre-created certs tripped the env-dir pre-check; prefix-match ContainerByName surfaced by t-14) rather than missing implementation: the implementation required no GREEN changes beyond the two Rule 1/3 fixes documented above. RED and GREEN commits are present in history (test(02-02) then fix(02-02)).

# Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 - Blocking] Bootstrap certs moved BEFORE context create**
- **Found during:** Task 1 verification (debug run)
- **Issue:** `docker context create` requires the TLS cert FILES to exist at creation ("unable to create docker endpoint config: open .../ca.pem: no such file or directory"); dead endpoint is accepted, missing files are not — the plan's research (cert generation after context create) was wrong
- **Fix:** pipeline order now: bootstrap certs (WaitForCertFiles) → remove bootstrap → context create → pull → env container
- **Files modified:** internal/create/create.go (step order), internal/create/wait.go
- **Commit:** d568ca0

**2. [Rule 1 - Bug] Exact-name container lookup**
- **Found during:** t-14 first run (deterministic teardown)
- **Issue:** docker's `name` filter is a PREFIX match — `ContainerByName`/pre-check false-positived when a foreign container name starts with `dcontext-<name>`; also violated the documented "exact name" contract
- **Fix:** anchored regex filter `^/<name>$` (API names carry the leading slash), regexp-quoted
- **Files modified:** internal/dockerops/container.go
- **Commit:** ace8a3f

**3. [Rule 1/3 - API adaptation] moby v0.5.1 reality**
- **Found during:** Task 1 implementation
- **Issue:** plan's api/types signatures differ from the pinned client version (ContainerCreateConfig vs ContainerCreateOptions, ContainerStart options, Info result type, ImagePull stream shape, jsonstream.Progress struct)
- **Fix:** implemented against the real client API; behavior unchanged
- **Files modified:** internal/dockerops/dind.go, pull.go, info.go
- **Commit:** d568ca0

**4. [Rule 3 - Blocking] UAT harness root-owned leftovers**
- **Found during:** Task 1 e2e verification
- **Issue:** dind writes env data/certs as root inside the isolated HOME; the harness user cannot `rm -rf` them — leftover `/tmp/dctx-uat.*` dirs tripped run.sh's post-cleanup (and would abort pre-flight)
- **Fix:** lib.sh `root_clean` helper (alpine helper container, paths under WORK only) + cleanup trap root_cleans FIRST so FAIL paths also leave the host clean
- **Files modified:** scripts/uat/lib.sh, t-09 (self-clean), t-12, t-13, t-14
- **Commit:** d568ca0 (helper), 6c99046 (trap hardening)

### Scenario-vs-plan adjustments (documented, not bugs)
- t-14: `data/` never materializes — docker creates bind sources only at container START and the bootstrap fails at CREATE; the D-29 invariants are the preserved env dir + env.json(creating)
- t-13 plaintext: dockerd TLS listener 400s plaintext HTTP (curl exits 0); asserted invariant is the `_ping` API never answers "OK" over plaintext
- t-11: distinct env names per case — pre-checks short-circuit in order (env dir → container → context)

### Tracer feedback gate
Task 1 is the plan's tracer. Per `workflow.human_verify_mode: end-of-phase` (config) the mid-flight human-check on the bootstrap mechanism (D-22 entrypoint cert auto-generation) is harvested at end-of-phase by the verifier — evidence above: t-09 asserts the context is TLS-reachable with cert paths, certs exist under `<env>/certs/{ca,client,server}`, and t-13 proves mTLS. NO blocking checkpoint was declared in the plan; the executor did not halt.

# Known Stubs
None — all user-visible paths are wired and covered by passing scenarios.

# Threat Flags
| Flag | File | Description |
|------|------|-------------|
| threat_flag: none | — | No surface beyond the plan's threat_model: loopback-only daemon bind (T-02-07/T-02-09 mitigations verified by t-12/t-13); no new network endpoints or auth paths outside the design |

## Self-Check: PASSED
All 16 created files present; all 4 commits in history (d568ca0, 5b9c5ec, ace8a3f, 6c99046); `make test-all` green (unit + vet + t-01..t-14 ALL PASS, host-clean PASS).
