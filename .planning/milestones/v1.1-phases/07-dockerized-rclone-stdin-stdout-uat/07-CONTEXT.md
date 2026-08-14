# Phase 7: dockerized rclone stdin/stdout UAT - Context

**Gathered:** 2026-08-14
**Status:** Ready for planning

<domain>
## Phase Boundary

Create UAT tests validating stdin/stdout streaming through dockerized rclone with a local remote. Prove import/export work through pipes: `docker dcontext export --stdout <env> | rclone rcat` for export, and `rclone cat | docker dcontext import` for import. Tests use zstd-compressed tar (tar.zst), consistent with existing export format.
</domain>

<decisions>
## Implementation Decisions

### Rclone Container Strategy
- **D-01:** Run rclone as a sidecar container bound to host docker socket — `docker run --rm -v /var/run/docker.sock:/var/run/docker.sock -v ${WORK}:/work rclone/rclone`. NOT a separate dind-in-dind. Uses `docker dcontext export/import --stdout` which talks to host dcontext context (reuses the existing dind env). — **Reversibility:** reversible
- **D-02:** Rclone container uses host daemon (`--context default`) — same pattern as existing t-22 roundtrip test. dcontext-<env> context created by `docker dcontext create`, activated internally by the plugin. — **Reversibility:** N/A — standard pattern
- **D-03:** Rclone local remote points to directory under `${WORK}/rclone-data` — isolated per-run, cleaned by lib.sh EXIT trap. — **Reversibility:** reversible

### Tar Streaming Pipeline
- **D-04:** Export pipeline: `docker dcontext export --stdout <env> | rclone rcat remote:backup.tar.zst` — streams tar.zst directly through pipe. — **Reversibility:** reversible — can add intermediate compression
- **D-05:** Import pipeline: `rclone cat remote:backup.tar.zst | docker dcontext import <env>` (zero args = stdin mode). — **Reversibility:** reversible
- **D-06:** Compression: zstd (tar.zst), matching existing dcontext default — no decompression/rewrapping needed. — **Reversibility:** N/A — matches Phase 5/6 format
- **D-07:** rclone rcat writes stream to remote; rclone cat reads from remote for import. Both run in the rclone container with WORK mounted. — **Reversibility:** N/A

### Test Assertions
- **D-08:** Primary assertion: env.json `digest` field equality before export and after import — proves archive integrity through streaming. — **Reversibility:** N/A
- **D-09:** Secondary assertion: data file sha256 equality for a known fixture file in the environment. — **Reversibility:** N/A
- **D-10:** Tertiary assertion: PRE vs POST container/context count invariant — `dcontext-*` containers and `dcontext-*` contexts must be unchanged (host preservation proof for TST-04). — **Reversibility:** N/A
- **D-11:** TST-04 (host cleanup) uses the same invariant check: count before, count after, assert no new residue under `${WORK}`. Existing dcontext-dind and dcontext-odoo19 containers and 127.0.0.1:2375 listener must remain untouched. — **Reversibility:** N/A

### Cleanup & Isolation
- **D-12:** Each test script sources `lib.sh`, uses `register_owned_fixture` pattern for any env/fixture created, EXIT trap for cleanup (same as t-22). — **Reversibility:** N/A — follows established pattern
- **D-13:** rclone container is transient (`--rm`), no persistent rclone config beyond the run — config generated inline via `rclone config create`. — **Reversibility:** reversible

### Claude's Discretion
- Script naming: t-27-import-streaming.sh, t-28-export-streaming.sh (sequential after t-26)
- Run script: `scripts/uat/run.sh` (new, simple — runs unit + all t-*.sh scenarios)
- No strict-regression variant needed for this phase (simpler scope)
</decisions>

<canonical_refs>
## Canonical References

**Downstream agents MUST read these before planning or implementing.**

### Export/Import Implementation
- `cmd/dcontext/export.go` — Export command with `--stdout` flag (lines 43-49)
- `cmd/dcontext/import.go` — Import command with stdin detection (lines 28-42)
- `internal/lifecycle/export.go` — `ExportToStdout()` function (lines 143-194)
- `internal/lifecycle/import.go` — `SpoolFromReader()` for non-seekable stdin readers

### UAT Harness
- `scripts/uat/lib.sh` — Shared test harness: isolated HOME, `register_owned_fixture`, EXIT cleanup, `docker_default` helper
- `scripts/uat/t-22-export-import-roundtrip.sh` — Pattern: create env, export, verify archive, import, verify round-trip
- `scripts/uat/t-23-archive-validation-no-mutation.sh` — Pattern: PRE/POST container+context count invariant (host preservation)

### Project Context
- `.planning/PROJECT.md` — Testing contract: no manual tests, isolated HOME, self-cleaning, host-clean guarantee
- `.planning/REQUIREMENTS.md` — TST-01 through TST-04 requirements for Phase 7
- `.planning/ROADMAP.md` — Phase 7 goal and success criteria

### Prior Phase Context
- `.planning/phases/06-stdout-export/06-CONTEXT.md` — D-06: scoped `signal.Notify` for SIGPIPE; lifecycle owns writer; stderr for messages
- `.planning/phases/05-import-streaming/05-CONTEXT.md` — D-05: zero args = stdin; D-07: TTY detection prevents hang

</canonical_refs>

<code_context>
## Existing Code Insights

### Reusable Assets
- `lib.sh`: Full harness with `register_owned_fixture`, `docker_default`, `assert_work_only`, `assert_no_work_residue`, EXIT cleanup trap — reuse as-is
- `docker dcontext export --stdout`: Produces tar.zst to stdout (implemented in Phase 6)
- `docker dcontext import`: Zero args = stdin mode (implemented in Phase 5)
- t-22 pattern: create env → export → inspect archive → remove → import → verify digest + file bytes + container config
- t-23 pattern: PRE vs POST container/context count snapshot for host preservation

### Integration Points
- New scripts source `lib.sh` and use `register_owned_fixture container "${CN}" context "${CN}" root_data "${ENV_DIR}"`
- rclone container must use host docker socket to access dcontext contexts
- Export stdout goes to stdout — must separate from status messages (stderr) — already implemented per Phase 6 D-03

</code_context>

<specifics>
## Specific Ideas

- Follow t-22's fixture pattern: create dcontext env, populate data, snapshot env.json digest
- rclone container: `docker run --rm --network host -v /var/run/docker.sock:/var/run/docker.sock -v ${WORK}:/work rclone/rclone`
  - Note: `--network host` gives rclone access to the same docker socket
  - rclone `config create` inline, no persistent config needed
- Export test: `docker dcontext export --stdout <env> | rclone rcat test:backup.tar.zst`
- Import test: `rclone cat test:backup.tar.zst | docker dcontext import <env>`
- Assert: env.json digest matches, data file sha256 matches, container/context count unchanged
- Use zstd for both pipeline stages (matches dcontext default export format)

</specifics>

<deferred>
## Deferred Ideas

- S3-compatible mock (minio) for more realistic remote — local filesystem remote sufficient for Phase 7 scope
- Strict regression runner — not needed for this simpler phase
- Multiple rclone remote backends — defer to future phase

</deferred>

---

*Phase: 07-Dockerized rclone stdin/stdout UAT*
*Context gathered: 2026-08-14*
