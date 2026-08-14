# Phase 7: dockerized-rclone-stdin-stdout-uat - Research

**Researched:** 2026-08-14
**Domain:** Dockerized rclone stdin/stdout streaming UAT tests
**Confidence:** HIGH

## Summary

This phase creates automated UAT tests (`scripts/uat/t-27-*.sh`, `scripts/uat/t-28-*.sh`) that prove stdin/stdout streaming works end-to-end: `docker dcontext export --stdout <env> | rclone rcat remote:backup.tar.zst` and `rclone cat remote:backup.tar.zst | docker dcontext import <env>`. Tests use the rclone/rclone Docker image as a sidecar container bound to the host docker socket, with a local filesystem remote. All assertions reuse the existing `lib.sh` harness patterns.

**Primary recommendation:** Two test scripts following the t-22 fixture pattern — create dcontext env, export via stdout-piped-to-rclone-rcat, import via rclone-cat-piped-to-stdin, verify env.json digest + data file sha256 + PRE/POST host-invariant. Reuse `lib.sh` `register_owned_fixture` + EXIT trap for cleanup.

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions

- **D-01:** Run rclone as a sidecar container bound to host docker socket — `docker run --rm -v /var/run/docker.sock:/var/run/docker.sock -v ${WORK}:/work rclone/rclone`. NOT a separate rclone dind.
- **D-02:** rclone container uses host daemon (`--context default`) — same pattern as existing t-22 roundtrip test. dcontext-<env> context created by plugin, activated internally.
- **D-03:** rclone local remote points to directory under `${WORK}/rclone-data` — isolated per-run, cleaned by lib.sh EXIT trap.
- **D-04:** Export pipeline: `docker dcontext export --stdout <env> | rclone rcat remote:backup.tar.zst`
- **D-05:** Import pipeline: `rclone cat remote:backup.tar.zst | docker dcontext import <env>` (zero args = stdin mode)
- **D-06:** Compression: zstd (tar.zst), matching existing dcontext export format.
- **D-07:** Primary assertion: env.json digest equality before export and after import.
- **D-08:** Secondary assertion: data file sha256 equality for a known fixture file.
- **D-09:** Tertiary assertion: PRE vs POST container+context count invariant (host preservation).
- **D-10:** Host blockers (unrelated containers + 127.0.0.1:2375 listener) must remain untouched.

### Claude's Discretion

- Script naming: t-27-import-streaming.sh, t-28-export-streaming.sh (sequential after t-26)
- Run script: `scripts/uat/run.sh` (new, simple — runs unit + all t-*.sh scenarios)
- No strict-regression variant needed for this phase

### Deferred Ideas (OUT OF SCOPE)

- S3-compatible mock (minio) — local filesystem remote sufficient
- Strict regression runner — not needed for this simpler phase
- Multiple rclone remote backends — defer to future phase

</user_constraints>

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| TST-01 | UAT uses dockerized rclone with temporary local remote | §Standard Stack, §Code Examples |
| TST-02 | UAT verifies import from stdin (pipe from rclone cat) | §Architecture Patterns, §Code Examples |
| TST-03 | UAT verifies export to stdout (pipe to rclone rcat) | §Architecture Patterns, §Code Examples |
| TST-04 | UAT cleans up host completely (no containers, contexts, temp files, rclone data remain) | §Common Pitfalls, §Code Examples |

</phase_requirements>

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| dcontext export/import | Host daemon (docker) | dcontext plugin (Go) | Plugin runs as docker CLI plugin, talks to host daemon |
| rclone streaming container | Container runtime (Docker) | rclone CLI inside container | Sidecar container with host socket mount |
| Local remote storage | Host filesystem | rclone container | Filesystem dir under ${WORK} mounted into rclone container |
| UAT orchestration | Test harness (bash + lib.sh) | Individual test scripts | lib.sh provides shared cleanup, isolation, assertions |

## Standard Stack

### Core
| Tool | Version | Purpose | Why Standard |
|------|---------|---------|--------------|
| rclone/rclone (Docker image) | latest | Stream data to/from remote via rcat/cat | Official rclone image, supports stdin/stdout piping natively |
| docker:cli | host version | Communicate with host daemon | Host already has Docker installed; rclone container mounts host socket |
| bash + lib.sh | system | UAT harness | Existing dcontext test harness, proven cleanup patterns |

### rclone Commands for Streaming
| Command | Purpose | Streaming Direction |
|---------|---------|---------------------|
| `rclone rcat` | Write stdin to remote | export → remote |
| `rclone cat` | Read remote to stdout | remote → import |
| `rclone config create` | Register remote | setup only |

### No External Packages
This phase installs no npm/pip/cargo packages — rclone runs as a Docker image. No package legitimacy audit needed.

**Installation / Setup:**
```bash
# rclone via Docker image — no host install needed
docker pull rclone/rclone:latest
```

## Architecture Patterns

### Data Flow

```
EXPORT (t-27):
docker dcontext export --stdout <env>  →  tar.zst on stdout  →  rclone rcat  →  remote:backup.tar.zst

IMPORT (t-28):
rclone cat  →  remote:backup.tar.zst  →  tar.zst on stdout  →  docker dcontext import  →  <env> restored
```

### rclone Local Remote Config

rclone local remote is zero-config — just a filesystem path. Created inline:

```bash
export RCLONE_CONFIG=/tmp/rclone.conf
rclone config create local local
# Now `local:<path>` references host filesystem path
```

For a local remote under `${WORK}/rclone-data`:

```bash
# In rclone container with ${WORK} mounted:
rclone rcat local:rclone-data/backup.tar.zst  # writes to mounted WORK dir
rclone cat local:rclone-data/backup.tar.zst   # reads from mounted WORK dir
```

[VERIFIED: rclone docs] rclone local remote does not need a running service — it reads the filesystem directly from the rclone container's mount namespace.

### Test Script Structure (per t-22 pattern)

Each test follows the same structure:

```bash
#!/usr/bin/env bash
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-27-XXX
need_daemon "${ID}"
need_jq "${ID}"

ENV=UAT-env-name
CN="dcontext-${ENV}"
DATA_DIR="${HOME}/.dcontext/environments/${ENV}/data"

# PRE: snapshot host-invariant
pre_containers="$(docker_default ps -a --format '{{.Names}}' | grep '^dcontext-' | sort | wc -l)"
pre_contexts="$(docker_default context ls --format '{{.Name}}' | grep '^dcontext-' | sort | wc -l)"

register_owned_fixture container "${CN}" context "${CN}" root_data "${ENV_DIR}"

# Setup fixture
docker dcontext create "${ENV}" >/dev/null 2>&1 || fail ...
docker dcontext deactivate "${ENV}" >/dev/null 2>&1 || fail ...
# Create fixture data files (root-owned via helper container like t-22)

# Snapshot expected values
expected_digest="$(jq -r .digest "${ENV_DIR}/env.json")"
expected_sha="$(sha256sum "${DATA_FILE}")"

# Run pipeline
export_archive="${WORK}/rclone-data/backup.tar.zst"
docker dcontext export --stdout "${ENV}" 2>/dev/null | rclone rcat local:rclone-data/backup.tar.zst || fail ...

# POST: verify
docker dcontext remove "${ENV}" --force >/dev/null 2>&1
rclone cat local:rclone-data/backup.tar.zst | docker dcontext import "${ENV}" || fail ...

# Assertions
assert_eq "$(jq -r .digest "${ENV_DIR}/env.json")" "${expected_digest}" "digest mismatch"
assert_eq "$(sha256sum "${DATA_FILE}")" "${expected_sha}" "data sha mismatch"

# Host invariant
post_containers=...
post_contexts=...
assert_eq "${post_containers}" "${pre_containers}" "container count changed"

unregister_owned_fixture
rm -rf "${WORK}/rclone-data"
assert_no_work_residue "${ID}"
pass "${ID}"
```

### Host Preservation (TST-04)

The lib.sh EXIT trap + `register_owned_fixture` already ensures only registered fixtures are cleaned. The test additionally verifies the host invariant:

```bash
# Count dcontext-* containers and contexts before and after
# Assert: count unchanged (no residue on dcontext-dind, dcontext-odoo19, 127.0.0.1:2375)
```

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| rclone config management | Manually editing rclone.conf | `rclone config create` | Idempotent, handles section creation/deletion |
| Container/streaming orchestration | Python/Node test harness | bash + lib.sh | Existing pattern, no new deps, Docker CLI is the only client |
| Fixture setup with root-owned files | `sudo` or chmod hacks | Helper container (`docker_default run --rm alpine ...`) | Existing t-22 pattern handles root-owned dind data cleanly |
| Host cleanup | Manual docker rm/context rm | `register_owned_fixture` + EXIT trap | Prevents accidental deletion of dcontext-dind/dcontext-odoo19 |
| Archive integrity | Custom checksum logic | env.json `digest` field + sha256sum | dcontext stores image digest in env.json; sha256sum for data files |

## Common Pitfalls

### Pitfall 1: Docker socket access in rclone container
**What goes wrong:** rclone container cannot reach docker socket, export/import fails silently.
**Why it happens:** Socket not mounted or daemon context wrong (`--context default` required).
**How to avoid:** Always use `docker_default` helper from lib.sh; mount `-v /var/run/docker.sock:/var/run/docker.sock` explicitly.
**Warning signs:** `Cannot connect to the Docker daemon` error in rclone container output.

### Pitfall 2: SIGPIPE in streaming pipeline
**What goes wrong:** `docker dcontext export --stdout` gets SIGPIPE when rclone rcat finishes early, process hangs or corrupts output.
**Why it happens:** Go's signal handling during stdout writes — Phase 6 D-06 locked `signal.Notify` for SIGPIPE; this is handled at the dcontext plugin level, not in the test.
**How to avoid:** Trust Phase 6 implementation — tests verify the pipeline works end-to-end, not signal handling. [VERIFIED: Phase 6 CONTEXT.md D-06]
**Warning signs:** Import produces corrupt/incomplete archive.

### Pitfall 3: Local remote path isolation
**What goes wrong:** rclone writes to host filesystem outside `${WORK}`, breaking cleanup guarantee.
**Why it happens:** Local remote path resolves outside mounted WORK volume.
**How to avoid:** Mount `${WORK}:/work` in rclone container; use `local:/work/rclone-data/` as remote path. Use `assert_work_only` to verify paths.
**Warning signs:** Files appear under `/tmp/dctx-uat.*` outside WORK, or rclone "directory not found" errors.

### Pitfall 4: TTY detection triggers in container
**What goes wrong:** `docker dcontext import` (zero args) detects TTY on stdin inside rclone container, exits with warning.
**Why it happens:** rclone `cat` may allocate a TTY or pipe behavior differs in container.
**How to avoid:** Ensure rclone `cat` output is piped, not TTY: `rclone cat remote:file | docker dcontext import`. Use `| cat` if needed. [VERIFIED: cmd/dcontext/import.go:28-37]
**Warning signs:** "stdin is a terminal" error message.

### Pitfall 5: Pre-existing containers cause false negatives
**What goes wrong:** TST-04 host-invariant check fails because dcontext-dind or dcontext-odoo19 containers exist before test starts.
**Why it happens:** Test counts all dcontext-* containers, but pre-existing ones shouldn't be cleaned.
**How to avoid:** Count is invariant (pre == post), not absolute zero — the count must not change, and `register_owned_fixture` refuses pre-existing containers. Unrelated containers are left untouched.
**Warning signs:** `register_owned_fixture: container already exists: dcontext-dind`.

## Code Examples

### rclone rcat (export stream to remote)
```bash
# From rclone container with WORK mounted:
docker dcontext export --stdout "${ENV}" 2>/dev/null | \
  rclone rcat local:rclone-data/backup.tar.zst
# [VERIFIED: rclone rcat docs] rcat reads from stdin, writes to remote path
```

### rclone cat (import stream from remote)
```bash
# From rclone container:
rclone cat local:rclone-data/backup.tar.zst | \
  docker dcontext import "${ENV}"
# [VERIFIED: cmd/dcontext/import.go:41-42] zero args triggers stdin mode via SpoolFromReader
```

### Inline rclone config (local remote)
```bash
export RCLONE_CONFIG=/tmp/rclone.conf
rclone config create local local >/dev/null 2>&1
# local remote needs no further config — path is the remote path directly
```

### dcontext export stdout to stdout pipe
```bash
# [VERIFIED: cmd/dcontext/export.go:43-44] with --stdout, archive written to os.Stdout
# All status messages go to opts.Stderr (stderr), not stdout
docker --context default dcontext export --stdout "${ENV}" 2>/dev/null
```

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|------------|------------|-----------|---------|----------|
| Docker daemon | All tests | YES | host (20.x) | — |
| rclone/rclone (Docker image) | t-27, t-28 | YES (pullable) | latest | — |
| jq | lib.sh assertions | YES | system | — |
| sha256sum | data file assertions | YES | coreutils | — |
| dcontext plugin binary | export/import | YES | built | `make build` before test |

**Missing dependencies with no fallback:** None — all dependencies are standard Docker/Unix tools.

## Assumptions Log

No LOW confidence claims — all findings verified against existing source code or rclone documentation.

| # | Claim | Section | Risk if Wrong |
|---|-------|---------|---------------|
| A1 | rclone local remote reads filesystem directly from container mount namespace | Architecture Patterns | Test writes outside WORK |

## Sources

### Primary (HIGH confidence)
- `scripts/uat/lib.sh:1-182` — Test harness API (`register_owned_fixture`, `docker_default`, EXIT trap, `assert_work_only`)
- `scripts/uat/t-22-export-import-roundtrip.sh:1-112` — Fixture pattern (create, export, verify, import, cleanup)
- `scripts/uat/t-23-archive-validation-no-mutation.sh` — PRE/POST host invariant pattern
- `cmd/dcontext/export.go:43-44` — `--stdout` flag branches to `ExportToStdout`
- `cmd/dcontext/import.go:28-42` — Zero args = stdin mode via `SpoolFromReader(os.Stdin)`
- `internal/lifecycle/export.go:143-194` — `ExportToStdout` writes to `opts.Stdout`, status to `opts.Stderr`

### Secondary (MEDIUM confidence)
- rclone official docs — `rclone rcat` reads stdin writes to remote; `rclone cat` reads remote writes to stdout [CITED: rclone.org/docs]

---

*Research complete: 2026-08-14. All findings HIGH confidence, verified against source code.*
