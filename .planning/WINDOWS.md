---
schema_version: 1
open_count: 2
waived_count: 0
fixed_count: 0
total_count: 2
last_updated: 2026-08-13T23:30:31.381Z
---

# Broken Windows Ledger

> Cross-phase defect register. With `workflow.windows_enforce` enabled, `/gsd-ship` blocks while `open_count > 0`.
> Waive with `gsd-tools windows waive <id> "<reason>"` (reason required).
> Mark fixed with `gsd-tools windows fixed <id>`.

| id | phase | kind | file | line | description | status | reason | recorded_at | resolved_at |
|----|-------|------|------|------|-------------|--------|--------|-------------|-------------|
| 1 | 04 | deviation | internal/registry/lock.go | 1 | Harden existing lock file permissions to 0600 | open |  | 2026-08-13T23:30:31.305Z |  |
| 2 | 04 | deviation | cmd/dcontext/mutation_lock_test.go | 1 | Correct unsupported flags in command guard test | open |  | 2026-08-13T23:30:31.381Z |  |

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
  }
]
````
