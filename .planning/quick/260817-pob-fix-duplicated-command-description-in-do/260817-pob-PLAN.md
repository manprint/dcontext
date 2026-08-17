---
phase: 260817-pob
plan: 01
type: execute
wave: 1
depends_on: []
files_modified:
  - cmd/dcontext/root.go
autonomous: true
requirements: [HLP-02, HLP-08]
estimate:
  tokens: 12000
  raw_tokens: 9000
  tasks: 1
  confidence: high

must_haves:
  truths:
    - Under the docker CLI, every user command's description prints exactly once (after the Usage line, docker-style)
    - Root and all seven subcommands show clean help with no duplicated description
    - go tests and go vet pass
  artifacts:
    - cmd/dcontext/root.go (no pinned cobra default help template)
  key_links:
    - cobra help template inheritance: root command template propagates to all subcommands
    - docker/cli plugin wrapper (cli.NewTopLevelCommand) usageTemplate composition with cobra default help template
---

<objective>
Fix duplicated command description in `docker dcontext <sub> --help` output.

Purpose: `cmd/dcontext/root.go` previously pinned cobra's DEFAULT help template onto the plugin root command via `root.SetHelpTemplate(...)`. Under the docker CLI, the plugin root is wrapped by docker/cli's plugin top-level command, whose usage template already renders Long/Short after the Usage line; the pinned default help template additionally renders `(or .Long .Short)` before UsageString — so subcommand descriptions print twice. Removing the pin lets docker's usage template own the rendering, yielding a single docker-style description line. This restores HLP-02 (accurate summary in help) and HLP-08 (docker plugin invocation does not corrupt help behavior).

Output: `cmd/dcontext/root.go` without any help-template override; rebuilt `docker-dcontext`; verified single-description help under the docker CLI for all commands.
</objective>

<execution_context>
@/mnt/fabio/dati/Git/SperimentazioniAI/dcontext/.opencode/gsd-core/workflows/execute-plan.md
@/mnt/fabio/dati/Git/SperimentazioniAI/dcontext/.opencode/gsd-core/templates/summary.md
</execution_context>

<context>
@.planning/STATE.md
@cmd/dcontext/root.go
</context>

<tasks>

<task type="auto">
  <name>Task 1: Confirm help-template pin removal and verify single-description help under docker CLI</name>
  <files>cmd/dcontext/root.go</files>
  <action>
    Confirm `newRootCmd` in cmd/dcontext/root.go does NOT contain the SetHelpTemplate pinning call that previously forced cobra's default help template (it was removed; the call is absent and must stay absent). The root command relies solely on cobra's inherited template resolution: when run directly it uses cobra's defaults; when run under the docker CLI, docker/cli's plugin wrapper supplies its usage template. Do NOT re-add any help-template override on root or any subcommand — that reintroduces the double-render of Long/Short (default template prints `(or .Long .Short)` before UsageString while docker's usage template also prints the description after the Usage line). No other files change.

    Rebuild and reinstall the plugin: `go build -o docker-dcontext .` then copy to `~/.docker/cli-plugins/docker-dcontext` (or `make build && make install` if the Makefile target exists).

    Regression check under the docker CLI: for each of the seven subcommands (list, create, activate, deactivate, remove, export, import), the subcommand's own summary text must appear exactly once in `docker dcontext <sub> --help`; root help (`docker dcontext --help`) must show the root description exactly once. The description appears after the Usage line, docker-style, not before it.
  </action>
  <verify>
    <automated>go test ./... -count=1 && go vet ./... && docker dcontext create --help 2>&1 | grep -c "Create a dind environment" | grep -qx 1</automated>
  </verify>
  <done>
    - No SetHelpTemplate call anywhere in cmd/dcontext/root.go (grep of the pinning expression over cmd/dcontext returns zero matches)
    - `go test ./... -count=1` and `go vet ./...` pass
    - `docker dcontext <sub> --help` for all seven subcommands prints the subcommand description exactly once, after the Usage line
    - `docker dcontext --help` prints the root description exactly once
  </done>
</task>

</tasks>

<threat_model>
## Trust Boundaries

| Boundary | Description |
|----------|-------------|
| CLI args → help renderer | user-supplied command name + flags select help template composition |

## STRIDE Threat Register

| Threat ID | Category | Component | Severity | Disposition | Mitigation Plan |
|-----------|----------|-----------|----------|-------------|-----------------|
| T-260817pob-01 | Spoofing | docker/cli plugin wrapper | low | accept | Template composition is docker/cli upstream code; we only stop overriding it. |
| T-260817pob-02 | Tampering | cmd/dcontext/root.go | low | mitigate | No help-template override exists; regression verified via grep gate + docker CLI help checks in task verify. |
| T-260817pob-03 | Information Disclosure | help output | low | accept | Help is declarative static text, no state/docker contact (HLP-07 invariant unchanged). |
</threat_model>

<verification>
- `go test ./... -count=1` passes
- `go vet ./...` clean
- docker CLI help checks: description appears exactly once for root and all seven subcommands
- grep gate: pinning SetHelpTemplate expression absent from cmd/dcontext
</verification>

<success_criteria>
- No help-template override in cmd/dcontext/root.go
- `docker dcontext <sub> --help` shows each description once, docker-style (after Usage line)
- All automated checks pass; plugin reinstalled at `~/.docker/cli-plugins/docker-dcontext`
</success_criteria>

<output>
Create `.planning/quick/260817-pob-fix-duplicated-command-description-in-do/260817-pob-SUMMARY.md` when done
</output>