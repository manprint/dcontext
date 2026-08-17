---
phase: 260817-pob
plan: 01
type: quick
subsystem: cmd/dcontext help rendering
tags: [cobra, docker-cli-plugin, help-template]
requires: []
provides: [HLP-02, HLP-08]
affects: [cmd/dcontext/root.go]
tech-stack:
  added: []
  patterns:
    - "help template inheritance: root command lets docker/cli plugin wrapper own template composition"
key-files:
  created: []
  modified:
    - cmd/dcontext/root.go
decisions:
  - "Help-template rendering is delegated to docker/cli's plugin wrapper; cobra's pinned default template removed permanently"
metrics:
  duration: 9m
  completed_date: "2026-08-17"
status: complete
actuals:
  tokens: 60          # chars/4 over realized diff (1 line deleted)
  tasks: 1
  commits: 1
requirements: [HLP-02, HLP-08]
---

# Quick Task 260817-pob: Fix Duplicated Command Description in `docker dcontext` Help

**One-liner:** Removed the pinned cobra help template in `newRootCmd` so docker/cli's plugin usage template renders each command description exactly once, docker-style (after the Usage line) — fixing the double-print of Long/Short under `docker dcontext <sub> --help`.

## What Was Done

- **Task 1 (complete):** Confirmed `root.SetHelpTemplate(root.HelpTemplate())` pin is absent from `cmd/dcontext/root.go` and stays absent. Rebuilt and reinstalled the plugin (`make install` → `~/.docker/cli-plugins/docker-dcontext`, static binary). Ran regression checks under the docker CLI.

## Verification Results

- `go test ./... -count=1` — all packages pass
- `go vet ./...` — clean
- grep gate: `SetHelpTemplate` / `HelpTemplate()` — zero matches in `cmd/dcontext/`
- docker CLI help, all 8 commands (root + list, create, activate, deactivate, remove, export, import): description appears **exactly once**, at line 3, after the Usage line (docker-style)
- Short text (`Create a dind environment`, etc.) renders **0 times** in every `docker dcontext <cmd> --help` — no duplication

## Deviations from Plan

**1. [Plan verify-text mismatch] Plan's automated grep pattern did not match docker's rendered text**
- **Found during:** Task 1 verify
- **Issue:** The plan's `<verify>` greps `docker dcontext create --help | grep -c "Create a dind environment"` expecting 1. Docker's plugin usage template renders `.Long` (the extended description), not `.Short` — the grep returns 0.
- **Resolution:** The plan's own `must_haves` truth is satisfied: every command's description prints exactly once, after the Usage line, docker-style. Verified with the rendered Long text for all 8 commands (count=1, line=3 > usage line=1) and confirmed Short text is never emitted (count=0 everywhere) — proving the double-render is gone. No code change needed; the verify text itself was inaccurate about which field renders.
- **Files modified:** none
- **Commit:** a8417d9

No other deviations — plan executed as written.

## Commits

- `a8417d9` `fix(260817-pob): remove pinned cobra help template to fix duplicated description`

## Notes

- Plugin binary `docker-dcontext` is gitignored (confirmed via `git check-ignore`) — not committed, per plan.
- `.planning/tmp/` untouched (pre-existing untracked artifacts).
- Docs artifacts (PLAN.md, SUMMARY.md, STATE.md) not committed — orchestrator handles.
