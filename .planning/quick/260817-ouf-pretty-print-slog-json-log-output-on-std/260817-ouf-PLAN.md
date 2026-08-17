---
phase: quick-260817-ouf
plan: 01
type: execute
wave: 1
depends_on: []
files_modified:
  - internal/logging/pretty.go
  - internal/logging/pretty_test.go
  - internal/logging/logging.go
autonomous: true
requirements: [LOG-02, LOG-04, LOG-08]
estimate:
  tokens: 8000
  raw_tokens: 4000
  tasks: 2
  confidence: low
must_haves:
  truths:
    - slog log records on stderr are pretty-printed as indented (2-space) multi-line JSON, one record per block.
    - Each log record is followed by a trailing blank line, so the shell prompt is not glued to the JSON.
    - Output remains valid machine-readable JSON — LOG-04 contract preserved (parseable by jq/json.Unmarshal) — with stable field names and key order (command, operation, environment, result, duration_ms).
    - Logs stay on the stderr diagnostic plane only; stdout streams are untouched (LOG-02).
    - Existing `internal/logging` and `cmd/dcontext` instrumentation tests pass unchanged (LOG-08 injected-writer contract).
  artifacts:
    - internal/logging/pretty.go
    - internal/logging/pretty_test.go
    - internal/logging/logging.go
  key_links:
    - `New()` writer wrap -> `slog.NewJSONHandler` (single change point; both Task 1 writer and Task 2 wiring must agree on the record framing)
    - `prettyWriter.Write` indent via `json.Indent` -> key order/value fidelity (byte-level transform, never re-marshal)
    - Trailing blank line -> existing tests that `json.Unmarshal(out.Bytes())` (trailing whitespace tolerated) and `strings.Contains` assertions (indentation-safe)
---

<objective>
Pretty-print slog JSON log output on stderr: 2-space indented multi-line records with a trailing blank line after each record.

Purpose: Human-readable diagnostics on the stderr plane, matching the formatting fix already shipped for command output (quick 260817-oi4), while preserving the LOG-04 machine-readable JSON contract and LOG-02 stderr-only routing.
Output: New `prettyWriter` in `internal/logging` wrapping the injected writer, wired into `New()`, plus unit tests proving indentation, trailing blank line, parseability, and fallback behavior.
</objective>

<execution_context>
@.planning/quick/260817-ouf-pretty-print-slog-json-log-output-on-std/260817-ouf-PLAN.md
@.planning/STATE.md
</execution_context>

<context>
`internal/logging.New(w, config)` is the single construction point for the invocation-scoped logger (`cmd/dcontext/root.go` line 34 passes `cmd.ErrOrStderr()`); it returns `slog.New(slog.NewJSONHandler(w, ...))`, which today emits one compact single-line JSON record per Write call, ending in a single `\n`. Requested formatting: indented (pretty) JSON + one blank line after every record. Only `internal/logging` is in scope — `FromContext`'s `io.Discard` fallback logger and the hidden `--archive-helper` dispatch (main.go, before logger init) stay untouched. Go 1.25 stdlib `slog` JSONHandler writes each complete record as a single Write call, so a stateless writer wrapper that re-formats per Write is sufficient. Use `json.Indent` (byte-level transform) to preserve slog key order and value fidelity (e.g. `duration_ms` stays an int64, no float64 re-encoding); never decode/re-marshal. If a Write payload is not valid JSON, pass it through unchanged rather than dropping bytes. No new dependencies (stdlib only).
</context>

<tasks>

<task type="tdd" tdd="true">
  <name>Task 1: Add prettyWriter that indents JSON records and appends a trailing blank line</name>
  <files>internal/logging/pretty.go, internal/logging/pretty_test.go</files>
  <behavior>
    - Test 1: `prettyWriter` Write receives one compact record `{"time":"t","level":"INFO","msg":"command event","command":"list","operation":"list","result":"ok","duration_ms":12}\n` -> output contains a newline-then-indent sequence (`\n  "`), ends with `}\n\n` (record newline + blank line), and `json.Unmarshal` on the record portion succeeds.
    - Test 2: key order preserved — the byte offset of `"command"` is less than the offset of `"duration_ms"` in the output.
    - Test 3: Write of non-JSON bytes (e.g. `b"raw output\n"`) passes through byte-identical (no data loss on malformed input).
    - Test 4: Write of empty/whitespace-only payload returns input length and writes nothing.
  </behavior>
  <action>Create `internal/logging/pretty.go` defining `prettyWriter` (unexported) wrapping `io.Writer` (`type prettyWriter struct{ w io.Writer }`). Implement `func (p *prettyWriter) Write(b []byte) (int, error)`: trim trailing `'\n'` bytes with `bytes.TrimRight(b, "\n")`; if the trimmed payload is empty, return `len(b), nil` without writing; else attempt `json.Indent(&buf, line, "", "  ")` — on success write the indented bytes followed by one extra `'\n'` (the trailing blank line) to the underlying writer; on `json.Indent` error (payload not valid JSON) write the original `b` unchanged. ALWAYS return `len(b)` (the input length) as the byte count regardless of transform, and propagate the underlying writer error. Keep the writer stateless (no internal buffer, no mutex) — stdlib slog serializes handler calls and each record arrives as one Write; a stateless wrapper is therefore concurrency-safe. Do NOT decode/re-marshal JSON (would reorder keys and change numeric types) — `json.Indent` only. Imports: `bytes`, `encoding/json`, `io`. Follow the red-green-refactor cycle: write `internal/logging/pretty_test.go` first (tests above, `package logging`, in-package test), run `go test ./internal/logging/ -run TestPretty -count=1` and confirm it FAILS (no prettyWriter yet), then implement `pretty.go` and confirm GREEN. Commit: `feat(quick-260817-ouf): add pretty writer for slog JSON records`.</action>
  <verify>
    <automated>cd /mnt/fabio/dati/Git/SperimentazioniAI/dcontext && go test ./internal/logging/ -run TestPretty -count=1</automated>
  </verify>
  <done>`prettyWriter` exists in `internal/logging/pretty.go`; `TestPretty*` in `pretty_test.go` pass — indented multi-line output, trailing blank line (`}\n\n`), key order preserved, non-JSON and empty payloads handled without data loss.</done>
</task>

<task type="auto" tdd="true">
  <name>Task 2: Wire prettyWriter into New() and prove end-to-end via New + Event</name>
  <files>internal/logging/logging.go, internal/logging/pretty_test.go</files>
  <behavior>
    - Test 5 (add to `pretty_test.go`): `New(&out, Config{Level: "info"})` followed by `Event(logger, slog.LevelInfo, "list", "scan", "dev", "ok", 12, "")` -> `out.String()` contains `\n  "` (indented), ends with `}\n\n`, and `json.Unmarshal(out.Bytes(), &record)` succeeds with keys command/operation/environment/result/duration_ms present (proves the full `New` path, not just the writer).
  </behavior>
  <action>Modify `New` in `internal/logging/logging.go` (per LOG-04 format contract, LOG-02 stderr routing, LOG-08 injected-writer testability): after the nil-writer check, wrap the injected writer before passing it to the handler — replace `slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level}))` with `slog.New(slog.NewJSONHandler(&prettyWriter{w: w}, &slog.HandlerOptions{Level: level}))`. Do NOT touch `FromContext` (its `io.Discard` fallback has no observable output), `Resolve`/`ResolveEnv`/`ParseLevel`, `Event`, or any caller. Add Test 5 to `pretty_test.go` (RED not needed — wiring is exercised live), then run the full suite. Commit: `feat(quick-260817-ouf): pretty-print slog JSON logs with trailing blank line`.</action>
  <verify>
    <automated>cd /mnt/fabio/dati/Git/SperimentazioniAI/dcontext && go test ./internal/logging/ -count=1 && go test ./cmd/dcontext/ -count=1 && go test ./... -count=1</automated>
  </verify>
  <done>`New()` emits indented JSON with a trailing blank line per record; Test 5 (New + Event integration) and all pre-existing tests pass — `TestNewWritesJSONToInjectedWriterAndRedactsUnlistedData` (still parses via `json.Unmarshal`), `TestDisabledLevelsAndConcurrentIsolation`, and both `cmd/dcontext` instrumentation tests (Contains-based assertions) remain green; full `go test ./...` passes.</done>
</task>

</tasks>

<threat_model>
## Trust Boundaries

| Boundary | Description |
|----------|-------------|
| logging writer -> stderr | Pretty-printed JSON is still machine-consumed by scripts/tests (LOG-04); a formatting bug could silently break parsers or drop bytes. |

## STRIDE Threat Register

| Threat ID | Category | Component | Severity | Disposition | Mitigation Plan |
|-----------|----------|-----------|----------|-------------|-----------------|
| T-quick-01 | Tampering | `internal/logging/pretty.go` prettyWriter.Write | high | mitigate | Tests re-parse output with `json.Unmarshal` (Test 1/Test 5) and assert indentation + `}\n\n` suffix; non-JSON fallback passes bytes through unchanged (Test 3) so no data loss is possible; full `go test ./...` pins regressions. |
| T-quick-02 | Information Disclosure | `internal/logging/logging.go` New | medium | mitigate | Wiring changes only the writer passed to the same JSONHandler; LOG-02 stderr-only routing and LOG-07 redaction are untouched — verified by `cmd/dcontext` instrumentation tests (stdout byte-purity assertions) and unchanged `Event` allowlist. |
| T-quick-03 | Tampering | `internal/logging/pretty.go` json.Indent | medium | mitigate | Key order and numeric fidelity preserved by using byte-level `json.Indent` (never decode/re-marshal); Test 2 pins command-before-duration_ms order; no new dependencies introduced (stdlib only). |
</threat_model>

<verification>
- `go test ./internal/logging/ -count=1` green after both tasks (pretty + existing logging tests).
- `go test ./cmd/dcontext/ -count=1` green — instrumentation stdout/stderr separation and error-identity tests unchanged.
- `go test ./... -count=1` green — no other package consumes `logging.New` output bytes.
- Optional manual smoke (if a host daemon or state exists): `go run ./cmd/dcontext list --log-level info 2>&1 >/dev/null | head -5` shows an indented JSON record followed by a blank line.
- `git diff` restricted to `internal/logging/` (pretty.go, pretty_test.go, logging.go) — no changes to root.go, list/render, or streams.
</verification>

<success_criteria>
- Every slog record on stderr renders as 2-space-indented multi-line JSON followed by a blank line.
- Output remains valid JSON parseable by jq/`json.Unmarshal` (LOG-04 preserved), key order and field values stable.
- Logs remain on stderr only (LOG-02); stdout data streams byte-identical.
- All unit tests pass: new pretty/New tests + pre-existing logging and instrumentation suites.
</success_criteria>

<output>
Create `.planning/quick/260817-ouf-pretty-print-slog-json-log-output-on-std/260817-ouf-SUMMARY.md` when done
</output>
