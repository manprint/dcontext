# Phase 4: Export, Import & Locking - Discussion Log

> **Audit trail only.** Do not use as input to planning, research, or execution agents.
> Decisions are captured in CONTEXT.md — this log preserves the alternatives considered.

**Date:** 2026-08-13
**Phase:** 4-export-import-locking
**Areas discussed:** Archive layout, Export lifecycle, Import replacement, Lock behavior

---

## Archive layout

| Option | Description | Selected |
|--------|-------------|----------|
| Single env root | Entries live under `<name>/`; env identity has a clear tar-slip boundary. | ✓ |
| Flat contents | No archive root; identity must come from another source. | |
| Versioned envelope | `dcontext-archive/v1/<name>/` with extra format layer. | |

**User's choice:** Single env root.
**Notes:** env.json remains authoritative; preserve bytes, modes, ownership, timestamps, xattr, and ACL; output uses `<name>-<timestamp>.tar.zst`.

## Export lifecycle

| Option | Description | Selected |
|--------|-------------|----------|
| Stop and restore | Stop/export/restart and restore context automatically. | |
| Require stopped | Fail until user has stopped and deactivated environment. | ✓ |
| Stop and leave stopped | Stop automatically and leave it stopped. | |

**User's choice:** Require stopped.
**Notes:** Also fail if environment is current Docker context. Export failure leaves stopped state unchanged; export includes entire directory.

## Import replacement

| Option | Description | Selected |
|--------|-------------|----------|
| Archive root name | Identity comes from validated `<name>/` root. | ✓ |
| CLI override | User supplies an alternate name. | |
| env.json name | Identity comes only from env.json. | |

| Option | Description | Selected |
|--------|-------------|----------|
| Fail existing before mutation | Normal import rejects existing name. | ✓ |
| Prompt replacement | Normal import asks before replacement. | |
| Merge contents | Overlay archive over existing directory. | |

| Option | Description | Selected |
|--------|-------------|----------|
| Atomic replace | `--force` stages temp data and swaps with rollback. | ✓ |
| Remove then import | Destructive remove before import. | |
| Overwrite in place | Extract directly over existing directory. | |

**User's choice:** Archive-root identity, fail-before-mutation collision, atomic `--force` replacement.
**Notes:** Validate zstd, archive entries, tar-slip/device/link safety, schema/name, and free space before host mutation.

## Lock behavior

| Option | Description | Selected |
|--------|-------------|----------|
| All mutating commands | Export/import plus create/activate/deactivate/remove lock; reads stay lock-free. | ✓ |
| Export/import only | Lock only archive operations. | |
| Every command | Serialize reads too. | |

| Option | Description | Selected |
|--------|-------------|----------|
| Global then environment | Canonical order avoids deadlock. | ✓ |
| Environment then global | Per-env first, with deadlock risk. | |
| Per-environment only | Higher concurrency, weaker registry coordination. | |

| Option | Description | Selected |
|--------|-------------|----------|
| Fail fast busy | Non-blocking per-env lock and stable busy error. | ✓ |
| Wait indefinitely | Block until lock release. | |
| Wait with timeout | Retry for a bounded period. | |

| Option | Description | Selected |
|--------|-------------|----------|
| Sorted names | Lexical order for multi-environment lock acquisition. | ✓ |
| Single global only | Serialize all mutating work globally. | |
| Caller order | Acquire in operation order. | |

**User's choice:** All mutators, global then per-environment, fail-fast busy errors, lexical ordering for multiple environments.

## Claude's Discretion

- Exact archive library, temp paths, fsync/rollback implementation, and lock file placement.

## Deferred Ideas

None.
