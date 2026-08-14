# Phase 7: Dockerized rclone stdin/stdout UAT - Discussion Log

**Gathered:** 2026-08-14
**Mode:** default (no flags)
**Advisor mode:** false

## Domain Boundary

Create UAT tests validating stdin/stdout streaming through dockerized rclone with a local remote. Prove import/export work through pipes: `docker dcontext export --stdout <env> | rclone rcat` for export, and `rclone cat | docker dcontext import` for import. Tests use zstd-compressed tar (tar.zst).

## Gray Areas Presented

1. **Docker-in-Docker for rclone** — Host socket vs dind
2. **Tar streaming pipeline** — zstd vs plain tar
3. **Remote type** — local filesystem vs s3 mock (minio)
4. **Test assertions** — digest + byte + invariant

## Area-by-Area Discussion

### Area 1: Docker-in-Docker for rclone

**Question presented:** Run rclone as a container bound to host docker socket, using `docker dcontext export/import --stdout` which talks to host dcontext context. Not a separate rclone dind.

**Options:**
- Host socket rclone (selected)
- rclone own dind

**Selection:** Host socket rclone

**Notes:**
- Reuses existing t-22 pattern (`docker_default` / `docker --context default`)
- rclone container uses `--rm`, binds WORK dir, mounts host docker socket
- dcontext-<env> dind context created by plugin, activated internally
- Must NOT touch existing dcontext-dind or dcontext-odoo19 containers
- Must NOT touch 127.0.0.1:2375 listener (TST-04 host-clean constraint)

### Area 2: Tar streaming pipeline

**Question presented:** dcontext exports tar.zst by default; stdout export also produces tar.zst. Pipeline: `export --stdout | rclone rcat remote:backup.tar.zst` and `rclone cat remote:backup.tar.zst | import`.

**Options:**
- zstd consistent (selected)
- plain tar

**Selection:** zstd consistent

**Notes:**
- Matches existing export format — no transcoding needed
- Export: `docker dcontext export --stdout <env> | rclone rcat remote:backup.tar.zst`
- Import: `rclone cat remote:backup.tar.zst | docker dcontext import <env>` (zero args = stdin)

### Area 3: Remote type

**Question presented:** Use rclone local remote pointing to workdir under ${WORK}?

**Options:**
- Local filesystem remote (selected)
- s3 minio mock

**Selection:** Local filesystem remote

**Notes:**
- Simplest — filesystem dir under ${WORK}/rclone-data
- Cleaned by lib.sh EXIT trap automatically
- Sufficient for stdin/stdout streaming proof

### Area 4: Test assertions

**Question presented:** Primary: env.json digest equality. Secondary: data file sha256. Tertiary: PRE/POST container+context count invariant.

**Options:**
- Digest + byte + invariant (selected)
- Custom

**Selection:** Digest + byte + invariant

**Notes:**
- Primary: env.json `digest` field equality (PROVEN provenance of archive)
- Secondary: data file sha256 for fixture file
- Tertiary: container/context count invariant (host preservation for TST-04)
- Follows t-23 PRE/POST snapshot pattern

## Deferred Ideas

- S3-compatible mock (minio) for more realistic remote — local filesystem remote sufficient for Phase 7 scope
- Strict regression runner — not needed for this simpler phase
- Multiple rclone remote backends — defer to future phase

---

*Discussion completed: 2026-08-14*
