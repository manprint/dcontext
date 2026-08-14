---
status: complete
phase: 05-import-streaming
source: 05-01-SUMMARY.md
started: 2026-08-14T14:15:00Z
updated: 2026-08-14T14:15:00Z
---

## Current Test

[testing complete]

## Tests

### 1. SpoolFromReader buffers stdin to seekable temp file
expected: SpoolFromReader accepts any io.Reader, copies to temp file, returns ImportSource with empty SourcePath
result: pass
source: automated
coverage_id: D1

### 2. SpoolFromReader rejects nil reader
expected: SpoolFromReader(nil) returns error containing "import archive is required"
result: pass
source: automated
coverage_id: D1

### 3. Import accepts 0 or 1 args
expected: Import command with 0 args (stdin) or 1 arg (file) does not return arg-count error
result: pass
source: automated
coverage_id: D2

### 4. Import rejects 2+ args
expected: Import command with 2 args returns error containing "expected 0 or 1 arguments"
result: pass
source: automated
coverage_id: D2

### 5. TTY stdin detection
expected: Import from TTY stdin prints "warning: reading from terminal, pipe a file instead" to stderr and exits 1
result: pass
source: automated
coverage_id: D3

### 6. --name flag registered
expected: Import command has --name flag with usage "override environment name on import"
result: pass
source: automated
coverage_id: D4

### 7. Name override flows through Import
expected: Import with OverrideName="custom" creates envDir and ctxName using "custom" instead of archive name
result: pass
source: automated
coverage_id: D4

### 8. SourcePathChanged skipped for stdin
expected: When SourcePath is empty (stdin), SourcePathChanged is not called
result: pass
source: automated
coverage_id: D5

## Summary

total: 8
passed: 8
issues: 0
pending: 0
skipped: 0

## Gaps

[none]
