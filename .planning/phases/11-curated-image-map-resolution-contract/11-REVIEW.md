---
phase: 11-curated-image-map-resolution-contract
reviewed: 2026-08-17T21:30:00Z
depth: standard
files_reviewed: 3
files_reviewed_list:
  - internal/create/custom.go
  - internal/create/custom_test.go
  - go.mod
findings:
  critical: 0
  warning: 1
  info: 4
  total: 5
status: issues_found
---

# Phase 11: Code Review Report

**Reviewed:** 2026-08-17T21:30:00Z
**Depth:** standard
**Files Reviewed:** 3
**Status:** issues_found

## Summary

Reviewed `internal/create/custom.go` (unexported `curatedImages` map + `CustomImageRef`/`CustomImageNames`/`ValidateCustomImage`), `internal/create/custom_test.go` (8 tests), and the `go.mod` direct-block promotion of `github.com/distribution/reference v0.6.0`, against contract CIM-02/03/08/16/17 and the locked decisions D-42/D-43/D-45/D-40.

**Verified independently (not just SUMMARY claims):**
- `go test ./internal/create/...` passes (8 Phase 11 tests); `go vet` clean; `go build` clean.
- `go mod tidy` re-run → zero diff (idempotent); `git diff go.sum` empty; `distribution/reference` imported only by `custom_test.go`.
- Scope discipline: `git diff 78fc5a4^..c771cac --name-only` = exactly `custom.go`, `custom_test.go`, `go.mod`. `create.go`, `env.go`, `import.go`, `cmd/dcontext` untouched.
- Map contents match CONTEXT-locked refs (`ghcr.io/manprint/dind-official-full:1.0.3`, `...-minimal:1.0.3`); exact case-sensitive lookup by construction (no ToLower/HasPrefix anywhere); choices-listing error derives from `CustomImageNames()`; fresh-slice sorted names; ref grammar test enforces qualified+tagged+non-`latest`.

No logic bugs, no security issues (no secrets, no I/O, no injection surface, pure accessor functions; refs are compile-time constants). One warning: the D-33 error-shape contract is not pinned the way the plan's acceptance criteria and `name_test.go` precedent require. Four info items.

## Warnings

### WR-01: ValidateCustomImage error-shape contract not test-pinned (D-33 drift risk)

**File:** `internal/create/custom_test.go:69-79`
**Issue:** Plan acceptance criterion (11-01-PLAN.md Task 1) requires `ValidateCustomImage("bogus").Error()` to contain the exact string `invalid custom image "bogus": must be one of [` — the D-33 shape mirroring `name_test.go`'s substring-pinning pattern (name_test.go:33-58 pins per-rejection-class substrings). The implemented `TestValidateCustomImageUnknownListsChoices` only asserts `err != nil` and that each curated name is a substring. A future refactor of the error text (e.g., "unknown custom image %q: choose from […]") would pass every test while silently breaking the locked D-33 shape and the Phase 12 cmd-layer consumer that may parse/match it.
**Fix:**
```go
err := ValidateCustomImage("bogus")
if err == nil {
	t.Fatal("ValidateCustomImage(bogus) = nil, want error")
}
wantPrefix := `invalid custom image "bogus": must be one of [`
if !strings.Contains(err.Error(), wantPrefix) {
	t.Errorf("error %q must contain shape %q", err, wantPrefix)
}
for _, name := range CustomImageNames() {
	if !strings.Contains(err.Error(), name) {
		t.Errorf("error %q must list valid choice %q", err, name)
	}
}
```

## Info

### IN-01: `curatedImages` is a mutable `var`, not a constant by construction

**File:** `internal/create/custom.go:15-18`
**Issue:** D-42/plan describe the map as a "code constant"; Go forbids `const` maps, so `var` is the only option — but the map value itself is mutable from anywhere inside `package create`. The single-source-of-truth invariant holds for external packages ("mutation impossible outside package" is true) but relies on in-package discipline; a future Phase 12 edit (or a same-package test) could `curatedImages["x"] = …` and silently drift help/validation/resolution.
**Fix:** Acceptable as-is (locked design); optionally document the no-mutation rule in the doc comment ("never assign to this map from outside this file") or guard with a test that snapshots keys+values and fatals on change.

### IN-02: Doc comment references planning artifact that gets archived

**File:** `internal/create/custom.go:14`
**Issue:** `// see the Digest-Pin Policy record in 11-01-PLAN.md` — production code points at a phase-planning file. `gsd-cleanup` archives phase directories after milestone completion, leaving a dangling reference. The policy text is also inlined in the comment (no information loss), only the pointer dangles.
**Fix:** Drop the file reference or rephrase to self-contained policy ("see the Digest-Pin Policy record in the phase 11 PLAN for the Phase 12 rule").

### IN-03: `latest` gate violation in doc comment (plan-internal contradiction)

**File:** `internal/create/custom.go:11`
**Issue:** Plan verification requires `grep -c "latest" internal/create/custom.go` == 0, but Task 1 action mandates the doc comment say "never `latest`" — the implementation has 1 prose occurrence (line 11). SUMMARY discloses as NOTE; honest reporting, but the gate itself was mis-specified. The intent (no bare-`latest` ref value) is enforced by `TestCuratedRefsGrammar` and the map values (`:1.0.3`).
**Fix:** Tighten the gate to `grep -cE ":[a-z0-9._-]*latest" internal/create/custom.go` (ref-value scope only), or explicitly exempt doc-comment prose in the verification section.

### IN-04: `CustomImageRef` unknown-name → `ok=false` path unpinned

**File:** `internal/create/custom_test.go:44-54`
**Issue:** Plan must_have states `CustomImageRef(name)` "returns ok=false for unknown names", but no test asserts the miss path — `TestCustomImageRefResolvesAllNames` covers hits only; the case-sensitivity test exercises `ValidateCustomImage`, not `CustomImageRef`. A regression that made `CustomImageRef` return `ok=true` with an empty/garbage ref for unknown names would go uncaught.
**Fix:** Add:
```go
func TestCustomImageRefUnknown(t *testing.T) {
	if ref, ok := CustomImageRef("bogus"); ok {
		t.Fatalf("CustomImageRef(bogus) = (%q, true), want ok=false", ref)
	}
}
```

---

_Reviewed: 2026-08-17T21:30:00Z_
_Reviewer: Claude (gsd-code-reviewer)_
_Depth: standard_