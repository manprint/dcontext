# Deferred Items — Phase 02, Plan 02-01

Items discovered during execution that are outside this plan's scope. They are
logged here per the executor scope boundary; they are NOT fixed here.

| Item | Location | Why deferred | Sugg. owner |
|------|----------|--------------|-------------|
| `gofmt -l` flags `internal/list/golden_test.go` as unformatted | `internal/list/golden_test.go` | Pre-existing (untouched by 02-01); fixing it would pollute this plan's diff. Run `gofmt -w internal/list/golden_test.go` in a later plan or as housekeeping. | Phase 1 housekeeping / any later phase |
