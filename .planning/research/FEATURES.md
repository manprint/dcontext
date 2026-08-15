# Feature Landscape

**Domain:** Cobra-based Docker CLI plugin help completeness and black-box UAT
**Researched:** 2026-08-15
**Overall confidence:** HIGH

## Scope and Current Command Surface

Root command is `dcontext`, exposed as Docker CLI plugin `docker dcontext`. Current
first-level commands: `list`, `create <name>`, `activate <name>`,
`deactivate <name>`, `remove <name>`, `export <name>`, and `import [file]`.
No nested user-facing subcommands exist. Docker plugin framework supplies plugin
metadata handling and Docker CLI global flag behavior; the Cobra root itself
defines no persistent flags.

Every user command has `Use`, `Short`, and argument validation. Only commands with
meaningful options register flags:

| Command | Arguments | Flags | Help-critical behavior |
|---|---|---|---|
| `list` | none | `--format table\|json`, `-q/--quiet` | JSON/quiet stdout is scriptable; daemon is avoided when registry empty |
| `create` | exactly one name | none | creates TLS dind environment; validates name before mutation |
| `activate` | exactly one name | none | switches Docker context; may stop conflicting port holder |
| `deactivate` | exactly one name | none | returns to prior context |
| `remove` | exactly one name | `-f/--force` | confirmation by default; force permits active/broken removal |
| `export` | exactly one name | `--stdout` | stopped, non-current precondition; default file output or archive stdout |
| `import` | zero or one file | `-f/--force`, `--name` | file or stdin; stdin must be piped; force replaces existing env |

## Table Stakes

Features users expect. Missing = CLI feels incomplete or unsafe.

| Feature | Why Expected | Complexity | Notes |
|---|---|---:|---|
| Root `--help` and bare-command help | Discoverability entry point | Low | Root `RunE` calls `cmd.Help()`; verify output and zero side effects |
| Command listing with accurate summaries | Users need know available lifecycle operations | Low | Existing short descriptions cover all seven commands |
| Per-command `--help` | Explains syntax, flags, and argument shape | Low | Cobra auto-generates usage; needs black-box assertions for every command |
| Accurate positional syntax | Prevents destructive/invalid invocation | Low | `Use` plus `ExactArgs`/custom import validation already present |
| Flag documentation | Users must understand output and destructive modes | Low | Existing flag usage strings are useful but should be tested as contract |
| Nested help traversal | Standard Cobra expectation (`cmd help`, `cmd --help`) | Low | No nested commands today; test all first-level paths and unknown-command behavior |
| Global/help flag compatibility | Docker plugin must coexist with Docker CLI flags | Med | Validate `docker dcontext --help`, `docker --context ... dcontext --help`, and help output streams |
| Side-effect-free help | Help must not contact Docker, mutate registry, prompt, or require env guard | Med | Especially important for commands whose `RunE` performs Docker operations; Cobra help should short-circuit |
| Stable stdout/stderr contract | Scripts depend on clean output | Med | Help should have deterministic stream behavior; operational diagnostics remain stderr |
| Examples for non-obvious workflows | Flags alone do not explain lifecycle preconditions | Low | Add examples/long text for export/import, stdin, `--stdout`, confirmation, and force |
| Exit status contract | Automation needs distinguish success from invalid usage | Low | UAT should assert help success and invalid command/arg failures |

## Useful Help Content

Current `Short` text is intentionally terse, but several commands hide important
operational facts. Recommended help improvements:

- Root `Long`: explain that this is `docker dcontext`, each environment is a
  private TLS-secured dind daemon, and state lives under `~/.dcontext`.
- `list`: document `table` default, JSON schema stability, and `-q` precedence
  over `--format`.
- `create`: state name constraints, image pull/start cost, and that mutation
  commands reject Docker override environment variables.
- `activate`/`deactivate`: explain current-context semantics and port conflict
  behavior.
- `remove`: explicitly state confirmation, active/broken behavior, and that
  `--force` is destructive.
- `export`: state stopped/non-current preconditions, default output filename,
  and `--stdout` piping use case; show `dcontext export demo --stdout > demo.tar.zst`.
- `import`: show file and stdin forms, `--name`, `--force`, and terminal-stdin
  rejection. Clarify archive name is used unless overridden.

## UAT Coverage Needed for Help Milestone

Existing UAT covers install/discovery, list formats, lifecycle, archive flows,
guards, mutation safety, cleanup, and concurrency. It does **not** advertise a
help-specific scenario in `docs/TESTING.md`; current scenario inventory reaches
through `t-28` in the tree, while documentation says 26 required scenarios.
That inventory drift is itself a milestone acceptance item.

Add a dedicated help UAT (or equivalent executable acceptance matrix) covering:

1. `docker dcontext --help` succeeds, lists exactly seven user commands, and
   contains root description.
2. Bare `docker dcontext` behaves as help and performs no Docker/context/state
   mutation.
3. Each command's `--help` succeeds, contains command name, usage, and all
   command-local flags.
4. `docker dcontext help <command>` matches `<command> --help` materially.
5. Invalid arity displays actionable usage and exits non-zero without side effects.
6. Unknown command displays error plus available-command guidance.
7. Help works with isolated HOME/DOCKER_CONFIG and with Docker override variables
   set; it must not trigger lifecycle guard or daemon contact.
8. Help output has no archive-helper protocol markers, mutation diagnostics, or
   prompts; stdout/stderr behavior is recorded and stable.
9. Docker global flags accepted around plugin invocation do not corrupt help.
10. Hidden internal `--archive-helper` remains non-user-facing and is excluded
    from normal command listing/help expectations.

## Differentiators

| Feature | Value Proposition | Complexity | Notes |
|---|---|---:|---|
| Task-oriented examples | Turns help into copy/paste onboarding for lifecycle and backup workflows | Low | Highest value for export/import and activation |
| Preconditions in command help | Prevents failed destructive workflows before execution | Low | Mention stopped/current/force rules directly |
| Machine-readable help snapshot test | Detects accidental Cobra tree/flag regressions | Med | Prefer semantic assertions over brittle full-text golden files |
| Help side-effect probe | Proves safe use in scripts and diagnostics | Med | Run with fake Docker endpoint and sentinel registry/context files |

## Anti-Features

| Anti-Feature | Why Avoid | What to Do Instead |
|---|---|---|
| Expose archive helper as normal command | Internal protocol leaks into user UX and command count | Keep early `--archive-helper` dispatch hidden |
| Put operational state in help execution | Help becomes dependent on Docker, HOME, locks, or registry | Let Cobra render help before `RunE`; test with hostile/unavailable dependencies |
| Giant generated help golden files | Minor Cobra/version formatting changes create noisy failures | Assert required semantic lines, flags, and side-effect absence |
| Duplicate Docker global flags in Cobra | Plugin framework owns global parsing; duplication risks conflicts | Test official plugin integration instead |
| Promise undocumented output details | Users and scripts rely on contracts that then drift | Document only stable formats/schema and test them |

## Feature Dependencies

```text
Complete command inventory → help matrix
Help matrix → per-command usage/flag assertions
Per-command assertions → side-effect-free help UAT
Accurate preconditions/examples → useful help content
UAT inventory reconciliation → trustworthy milestone reporting
```

## MVP Recommendation

Prioritize:

1. Complete semantic help matrix for root and all seven commands.
2. Side-effect-free help UAT under isolated and hostile Docker/config conditions.
3. Useful long descriptions/examples for export/import, force, stdin, and lifecycle preconditions.

Defer full documentation redesign and localized help. First stabilize command tree,
flag contracts, streams, exit codes, and no-mutation behavior. Resolve documented
26-vs-actual-28 UAT count before declaring milestone complete.

## Sources

- `cmd/dcontext/root.go`, `main.go`, and all seven command constructors — current Cobra tree and plugin wiring.
- `cmd/dcontext/*_test.go` — existing command/flag/argument tests; no comprehensive help matrix found.
- `scripts/uat/` — current black-box scenario inventory, including `t-27` and `t-28`.
- `docs/TESTING.md` — documented UAT contract and coverage; scenario-count drift noted.
- `README.md` — user-facing command workflows and behavioral preconditions.
