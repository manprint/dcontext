---
schema_version: 1
open_count: 9
waived_count: 0
fixed_count: 0
total_count: 9
last_updated: 2026-08-17T22:17:23.068Z
---

# Broken Windows Ledger

> Cross-phase defect register. With `workflow.windows_enforce` enabled, `/gsd-ship` blocks while `open_count > 0`.
> Waive with `gsd-tools windows waive <id> "<reason>"` (reason required).
> Mark fixed with `gsd-tools windows fixed <id>`.

| id | phase | kind | file | line | description | status | reason | recorded_at | resolved_at |
|----|-------|------|------|------|-------------|--------|--------|-------------|-------------|
| 1 | 04 | deviation | internal/registry/lock.go | 1 | Harden existing lock file permissions to 0600 | open |  | 2026-08-13T23:30:31.305Z |  |
| 2 | 04 | deviation | cmd/dcontext/mutation_lock_test.go | 1 | Correct unsupported flags in command guard test | open |  | 2026-08-13T23:30:31.381Z |  |
| 3 | 04 | deviation | internal/lifecycle/import.go | 1 | Added lifecycle archive/image/container seams required for validated import and rollback | open |  | 2026-08-14T00:47:33.161Z |  |
| 4 | 04 | deviation | internal/lifecycle/import.go | 1 | Expanded force journal for current-context restoration and ownership-aware rollback | open |  | 2026-08-14T00:47:33.248Z |  |
| 5 | 04 | deviation | cmd/dcontext/import.go | 1 | Added post-lock archive pathname identity recheck before host construction | open |  | 2026-08-14T00:47:33.327Z |  |
| 6 | 04 | deviation | internal/dockerops/archive_helper.go | 112 | Live Docker helper binds private immutable spool pathname because cross-process /proc fd bind fails; lifecycle retains descriptor-backed validation. | open |  | 2026-08-14T01:42:48.942Z |  |
| 7 | 04 | deviation | scripts/uat/t-12-create-concurrent.sh | 1 | Early concurrent create UAT exposed transient daemon readiness failure; captured diagnostics and strengthened assertions. | open |  | 2026-08-14T09:06:36.302Z |  |
| 8 | 04 | deviation | internal/registry/lock.go | 99 | Create lock initialization corrected to acquire shared global reservation before lock-parent setup. | open |  | 2026-08-14T09:06:36.378Z |  |
| 9 | 13 | unrun-verify | scripts/uat/run.sh |  | Full UAT suite run deferred (live daemon + ghcr pull needed): RESULTS.json skip-recording spot-check and t-31/t-33 live runs must execute during end-of-phase verification | open |  | 2026-08-17T22:17:23.068Z |  |

````json
[
  {
    "id": 1,
    "kind": "deviation",
    "phase": "04",
    "file": "internal/registry/lock.go",
    "line": 1,
    "description": "Harden existing lock file permissions to 0600",
    "status": "open",
    "reason": "",
    "recorded_at": "2026-08-13T23:30:31.305Z",
    "resolved_at": null
  },
  {
    "id": 2,
    "kind": "deviation",
    "phase": "04",
    "file": "cmd/dcontext/mutation_lock_test.go",
    "line": 1,
    "description": "Correct unsupported flags in command guard test",
    "status": "open",
    "reason": "",
    "recorded_at": "2026-08-13T23:30:31.381Z",
    "resolved_at": null
  },
  {
    "id": 3,
    "kind": "deviation",
    "phase": "04",
    "file": "internal/lifecycle/import.go",
    "line": 1,
    "description": "Added lifecycle archive/image/container seams required for validated import and rollback",
    "status": "open",
    "reason": "",
    "recorded_at": "2026-08-14T00:47:33.161Z",
    "resolved_at": null
  },
  {
    "id": 4,
    "kind": "deviation",
    "phase": "04",
    "file": "internal/lifecycle/import.go",
    "line": 1,
    "description": "Expanded force journal for current-context restoration and ownership-aware rollback",
    "status": "open",
    "reason": "",
    "recorded_at": "2026-08-14T00:47:33.248Z",
    "resolved_at": null
  },
  {
    "id": 5,
    "kind": "deviation",
    "phase": "04",
    "file": "cmd/dcontext/import.go",
    "line": 1,
    "description": "Added post-lock archive pathname identity recheck before host construction",
    "status": "open",
    "reason": "",
    "recorded_at": "2026-08-14T00:47:33.327Z",
    "resolved_at": null
  },
  {
    "id": 6,
    "kind": "deviation",
    "phase": "04",
    "file": "internal/dockerops/archive_helper.go",
    "line": 112,
    "description": "Live Docker helper binds private immutable spool pathname because cross-process /proc fd bind fails; lifecycle retains descriptor-backed validation.",
    "status": "open",
    "reason": "",
    "recorded_at": "2026-08-14T01:42:48.942Z",
    "resolved_at": null
  },
  {
    "id": 7,
    "kind": "deviation",
    "phase": "04",
    "file": "scripts/uat/t-12-create-concurrent.sh",
    "line": 1,
    "description": "Early concurrent create UAT exposed transient daemon readiness failure; captured diagnostics and strengthened assertions.",
    "status": "open",
    "reason": "",
    "recorded_at": "2026-08-14T09:06:36.302Z",
    "resolved_at": null
  },
  {
    "id": 8,
    "kind": "deviation",
    "phase": "04",
    "file": "internal/registry/lock.go",
    "line": 99,
    "description": "Create lock initialization corrected to acquire shared global reservation before lock-parent setup.",
    "status": "open",
    "reason": "",
    "recorded_at": "2026-08-14T09:06:36.378Z",
    "resolved_at": null
  },
  {
    "id": 9,
    "kind": "unrun-verify",
    "phase": "13",
    "file": "scripts/uat/run.sh",
    "line": null,
    "description": "Full UAT suite run deferred (live daemon + ghcr pull needed): RESULTS.json skip-recording spot-check and t-31/t-33 live runs must execute during end-of-phase verification",
    "status": "open",
    "reason": "",
    "recorded_at": "2026-08-17T22:17:23.068Z",
    "resolved_at": null
  }
]
````
