# Phase 5: Import Streaming - Discussion Log

> **Audit trail only.** Do not use as input to planning, research, or execution agents.
> Decisions are captured in CONTEXT.md — this log preserves the alternatives considered.

**Date:** 2026-08-14
**Phase:** 5-import-streaming
**Areas discussed:** Name override behavior, Stdin detection method, Stdin validation safety

---

## Name Override Behavior

| Option | Description | Selected |
|--------|-------------|----------|
| Override all three | Patch env.json, rename directory, update context name. Archive bytes untouched, metadata rewritten post-extraction. | ✓ |
| Rename dir + context only | Extract as-is, then rename dir + context. env.json keeps original name. Simpler but inconsistent. | |
| Error on mismatch | Reject import if archive name differs from --name. Simplest but least flexible. | |

**User's choice:** Override all three (Recommended)
**Notes:** Most consistent approach — all three identity markers stay in sync.

| Option | Description | Selected |
|--------|-------------|----------|
| Pre-Import patch | After SpoolImport validates archive, patch inspection.RootName before Import() runs. Minimal code change. | ✓ |
| Post-extraction rename | Inside Import(), after extraction, rename dir + context + patch env.json. More rollback complexity. | |

**User's choice:** Pre-Import patch (Recommended)
**Notes:** Cleaner — entire pipeline uses the new name from the start.

| Option | Description | Selected |
|--------|-------------|----------|
| Yes, always | Same behavior whether importing from file or stdin. Consistent UX. | ✓ |
| Stdin only | Only for stdin import. File import keeps archive name. | |

**User's choice:** Yes, always (Recommended)
**Notes:** Consistent UX regardless of input source.

| Option | Description | Selected |
|--------|-------------|----------|
| Yes, --name + --force | Rename on import replaces existing env with new name. Same force semantics. | ✓ |
| Reject combination | Error: can't use --name with --force. Separate operations. | |

**User's choice:** Yes, --name + --force (Recommended)
**Notes:** Natural extension of existing force semantics.

---

## Stdin Detection Method

| Option | Description | Selected |
|--------|-------------|----------|
| Zero args = stdin | `docker dcontext import` (no args) reads stdin. File import keeps `docker dcontext import <file>`. Clean, matches `docker load` pattern. | ✓ |
| Dash arg `-` | `docker dcontext import -` reads stdin. Explicit, no ambiguity. Extra character to type. | |
| Explicit --stdin flag | `docker dcontext import --stdin <file>` reads stdin. Verbose but explicit flag. | |

**User's choice:** Zero args = stdin (Recommended)
**Notes:** Matches `docker load` convention — familiar pattern for Docker users.

| Option | Description | Selected |
|--------|-------------|----------|
| ArbitraryArgs + manual | cobra.ArbitraryArgs with manual check: 0 args → stdin, 1 arg → file, >1 → error. Clean error messages. | ✓ |
| MaximumNArgs(1) | cobra.MaximumNArgs(1) + check len(args)==0 for stdin. Simpler but less control over error msg. | |

**User's choice:** ArbitraryArgs + manual (Recommended)
**Notes:** Better error messages and full control over arg validation.

| Option | Description | Selected |
|--------|-------------|----------|
| Error on TTY | Check `os.Stdin.Stat()` for ModeCharDevice. If TTY, print warning to stderr and exit 1. Prevents hang. | ✓ |
| Warn but continue | Print warning but continue. User might be testing. | |
| No check | Let it hang. User's problem. | |

**User's choice:** Error on TTY (Recommended)
**Notes:** Prevents the most common user mistake — forgetting to pipe.

| Option | Description | Selected |
|--------|-------------|----------|
| Import [file] | `docker dcontext import [file]` — optional arg暗示stdin possible. Matches `docker load`. | ✓ |
| Import [file | -] | `docker dcontext import [file | -]` — explicit dash option in usage. | |

**User's choice:** Import [file] (Recommended)
**Notes:** Clean usage string that暗示stdin is available.

---

## Stdin Validation Safety

| Option | Description | Selected |
|--------|-------------|----------|
| Spool to temp | Buffer stdin to temp file, then inspect + hash. Same as current SpoolImport but without seek check. Proven pattern, safe. | ✓ |
| Seek-or-spool | Try to seek, fallback to temp buffer if not seekable. Handles both file and stdin in one path. | |

**User's choice:** Spool to temp (Recommended)
**Notes:** Proven pattern — same as current SpoolImport, just without the seek requirement.

| Option | Description | Selected |
|--------|-------------|----------|
| Hash-only | After spooling, compute hash and use hash-only comparison. Skip SourcePathChanged entirely for stdin. Safe because archive is already in temp file. | ✓ |
| Skip re-validation | Skip re-validation entirely for stdin. Archive was just spooled, can't have changed. Simpler but less safe. | |

**User's choice:** Hash-only (Recommended)
**Notes:** Safe — archive is in temp file, hash comparison is sufficient.

| Option | Description | Selected |
|--------|-------------|----------|
| Same as file import | Same cleanup as current SpoolImport: defer os.Remove(spool.Name()). Proven pattern. | ✓ |
| Keep for debugging | Keep temp file for debugging. Add --debug flag to retain. | |

**User's choice:** Same as file import (Recommended)
**Notes:** No special handling needed — same proven cleanup pattern.

| Option | Description | Selected |
|--------|-------------|----------|
| No limit | No limit. Spool entire stdin to temp, then process. Simple, matches file import behavior. | ✓ |
| Size warning | Warn if stdin exceeds 10GB. Prevent accidental disk fill. | |

**User's choice:** No limit (Recommended)
**Notes:** Matches file import behavior — no artificial limits.

---

## Claude's Discretion

- Stderr message wording for TTY detection — use standard Unix convention
- Temp file naming pattern — follow existing `.dcontext-import-*.spool` convention

## Deferred Ideas

None — discussion stayed within phase scope
