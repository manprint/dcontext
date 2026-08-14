# Phase 6: Stdout Export - Discussion Log

> **Audit trail only.** Do not use as input to planning, research, or execution agents.
> Decisions are captured in CONTEXT.md — this log preserves the alternatives considered.

**Date:** 2026-08-14
**Phase:** 06-stdout-export
**Areas discussed:** --stdout flag design, Stderr message routing, SIGPIPE handling, Output file naming

---

## --stdout flag design

| Option | Description | Selected |
|--------|-------------|----------|
| Explicit --stdout flag | docker dcontext export --stdout myenv \| rclone rcat remote:backup.tar.zstd. Clear intent, matches docker save --output behavior. | ✓ |
| Auto-detect pipe | docker dcontext export myenv \| rclone rcat. No flag needed, but harder to test and less explicit. | |

**User's choice:** Explicit --stdout flag (Recommended)
**Notes:** Clear intent, matches docker save convention

---

## Stderr message routing

| Option | Description | Selected |
|--------|-------------|----------|
| All messages to stderr | All status including 'exported to' goes to stderr. Stdout stays pure for archive data. | ✓ |
| Skip final message | Suppress 'exported to' entirely when --stdout. Less noise, but user gets no confirmation. | |

**User's choice:** All messages to stderr (Recommended)
**Notes:** Stdout stays pure for archive data

---

## SIGPIPE handling

| Option | Description | Selected |
|--------|-------------|----------|
| Exit 0 on SIGPIPE | Broken pipe is normal when downstream (rclone) finishes early. Exit 0 matches Unix convention. | ✓ |
| Exit 1 on SIGPIPE | Treat broken pipe as error. User sees non-zero exit code. | |

**User's choice:** Exit 0 on SIGPIPE (Recommended)
**Notes:** Matches Unix convention for broken pipe

---

## Output file naming

| Option | Description | Selected |
|--------|-------------|----------|
| Keep current timestamped | myenv-20260814T120000Z.tar.zst. Existing behavior, no breaking change. | ✓ |
| Add --output flag | docker dcontext export --output backup.tar.zst myenv. More control, but new flag. | |

**User's choice:** Keep current timestamped (Recommended)
**Notes:** Existing behavior preserved, no breaking change

---

## Claude's Discretion

- Stderr message wording for export status — follow existing convention
- SIGPIPE detection timing — after Pack completes, during write to stdout

## Deferred Ideas

None — discussion stayed within phase scope
