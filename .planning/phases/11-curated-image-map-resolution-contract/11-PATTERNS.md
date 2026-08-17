# Phase 11: Curated Image Map and Resolution Contract - Pattern Map

**Mapped:** 2026-08-17
**Files analyzed:** 3 (2 new, 1 modified)
**Analogs found:** 3 / 3

## File Classification

| New/Modified File | Role | Data Flow | Closest Analog | Match Quality |
|-------------------|------|-----------|----------------|---------------|
| `internal/create/custom.go` | service (domain pure) | transform (map lookup + validation) | `internal/create/name.go` + `internal/create/tag.go` | exact (validation) + exact (pure package style) |
| `internal/create/custom_test.go` | test | transform | `internal/create/name_test.go` + `internal/create/tag_test.go` | exact |
| `go.mod` | config | n/a | `go.mod:27` (self) | exact (indirect→direct promotion) |

**No changes this phase:** `internal/create/create.go`, `cmd/dcontext/create.go`, `internal/registry/env.go`, `internal/lifecycle/import.go` (all Phase 12 consumers).

## Pattern Assignments

### `internal/create/custom.go` (service, transform)

**Analog 1 (validation contract):** `internal/create/name.go`
**Analog 2 (pure package style):** `internal/create/tag.go`

**Package doc + import pattern** (mirror `name.go:1-13`):
```go
// Package create implements the dcontext create pipeline primitives
// (Phase 2).
//
// Contract (D-31): every create input is validated BEFORE any state mutation.
// This package holds the pure validators and resolvers — framework-free...
package create

import (
	"fmt"
	"sort"
	"strings"
)
```
custom.go needs NO new imports beyond stdlib — no cycle risk. `internal/create` imports only `dockerops`/`registry`/stdlib (verified `create.go:12-16`); `cmd/dcontext` already imports `internal/create` (`cmd/dcontext/create.go:9`). Adding stdlib-only `custom.go` cannot introduce a cycle.

**Package-level constant pattern** (mirror `name.go:18-26` — unexported var + doc comment; accessor-only surface):
```go
// curatedImages is the single source of truth for help, validation, and
// resolution (CIM-02). Full refs stay internal to this package — never
// exposed in help or list output. Tag pin: versioned 1.0.3, not latest
// (CIM-08 digest-pin policy).
var curatedImages = map[string]string{
	"dind-official-full":         "ghcr.io/manprint/dind-official-full:1.0.3",
	"dind-official-full-minimal": "ghcr.io/manprint/dind-official-full-minimal:1.0.3",
}
```
Anti-pattern: do NOT export the map (`var CustomImages = map[string]string{...}`) — mutability breaks the "code constant" claim (RESEARCH Anti-Patterns, Pattern 1).

**Accessor pattern** (mirror `tag.go:28-34` HostVersion — exported pure function with doc comment naming the contract IDs):
```go
// CustomImageRef resolves a curated name to its full internal ref
// (exact, case-sensitive map lookup — CIM-03). ok=false on unknown names.
func CustomImageRef(name string) (ref string, ok bool) {
	ref, ok = curatedImages[name]
	return ref, ok
}

// CustomImageNames returns the curated names in sorted order (CIM-02).
// Sorted ⇒ deterministic help listing (HLP-06) and error messages.
func CustomImageNames() []string {
	names := make([]string, 0, len(curatedImages))
	for name := range curatedImages {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
```
Use `sort.Strings` (stdlib) — hand-rolled comparator banned for 2 names (RESEARCH Don't-Hand-Roll).

**Validation pattern — mirror `ValidateName` D-31/D-33 shape** (`name.go:34-47`):
```go
// ValidateCustomImage implements the exact-case-sensitive-match contract
// (CIM-03, D-31): unknown names fail hard with an actionable error listing
// the valid choices. Pure — no daemon, no I/O, no mutation.
func ValidateCustomImage(name string) error {
	if _, ok := curatedImages[name]; ok {
		return nil
	}
	return fmt.Errorf("invalid custom image %q: must be one of [%s]", name, strings.Join(CustomImageNames(), " "))
}
```
Error shape mirrors `name.go` D-33 style (`invalid environment name %q: ...`): `invalid ... %q: ...`. Validator pulls valid choices from `CustomImageNames()` — error can't drift from the map (single source of truth even in error text). No `strings.ToLower`/`HasPrefix` — case-sensitive by construction (CIM-03, Pitfall 3 in RESEARCH).

**Error handling pattern:** none needed — pure function returns `error`; command layer prints (D-33), matching `ValidateName` (`name.go:34` returns error, no try/catch, no AppError class). Package contract (`name.go:1-8`): "no AppError class; errors propagate to the command layer."

---

### `internal/create/custom_test.go` (test)

**Analog 1 (substring-pinning):** `internal/create/name_test.go`
**Analog 2 (invariant helpers):** `internal/create/tag_test.go`

**Imports pattern** (stdlib test style from `name_test.go:1-6`, plus the promoted module):
```go
package create

import (
	"strings"
	"testing"

	"github.com/distribution/reference"
)
```
Same-package tests (`package create`, not `create_test`) — unexported map visible for invariant assertions, mirrors `name_test.go:1` / `tag_test.go:1`.

**Substring-pinning table pattern** (mirror `name_test.go:33-58` TestValidateNameInvalid — cases struct with `wantSub`):
```go
// TestValidateCustomImageUnknownListsChoices: unknown names must error and
// list EVERY valid choice (CIM-03, D-33).
func TestValidateCustomImageUnknownListsChoices(t *testing.T) {
	err := ValidateCustomImage("bogus")
	if err == nil {
		t.Fatal("ValidateCustomImage(bogus) = nil, want error")
	}
	for _, name := range CustomImageNames() { // single source of truth in the error too
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q must list valid choice %q", err, name)
		}
	}
}

// TestValidateCustomImageCaseSensitive: exact case-sensitive match (CIM-03).
func TestValidateCustomImageCaseSensitive(t *testing.T) {
	for _, wrong := range []string{"Dind-Official-Full", "DIND-OFFICIAL-FULL", "Dind-Official-Full-Minimal", ""} {
		if err := ValidateCustomImage(wrong); err == nil {
			t.Errorf("ValidateCustomImage(%q) = nil, want error (case-sensitive, CIM-03)", wrong)
		}
	}
}
```

**Map-invariant test pattern** (mirror `tag_test.go:47-65` fatal-on-mismatch style + `tag_test.go:151-153` compile-time assertion):
```go
// TestCustomImageNamesSorted: names are sorted — deterministic help + errors.
func TestCustomImageNamesSorted(t *testing.T) {
	names := CustomImageNames()
	for i := 1; i < len(names); i++ {
		if names[i-1] >= names[i] {
			t.Fatalf("names must be strictly sorted, got %v", names)
		}
	}
}
```
CIM-17 enumerates 9 test functions: non-empty list, sorted, unique, case-sensitivity, error-lists-choices, ref grammar (parse + Domain + NamedTagged + no-`latest`), resolution round-trip (`CustomImageRef` resolves every name from `CustomImageNames()`).

**Ref-grammar test pattern** (`distribution/reference`, promoted to direct — RESEARCH Pattern Code Example):
```go
func TestCuratedRefsGrammar(t *testing.T) {
	names := CustomImageNames()
	if len(names) == 0 {
		t.Fatal("curated image list must be non-empty (CIM-02)")
	}
	for _, name := range names {
		ref, ok := CustomImageRef(name)
		if !ok {
			t.Fatalf("CustomImageRef(%q) must resolve every name from CustomImageNames()", name)
		}
		parsed, err := reference.ParseNormalizedNamed(ref)
		if err != nil {
			t.Fatalf("ref %q must parse with distribution/reference grammar: %v", ref, err)
		}
		if reference.Domain(parsed) != "ghcr.io" {
			t.Fatalf("ref %q must be fully qualified on ghcr.io, got domain %q", ref, reference.Domain(parsed))
		}
		tagged, ok := parsed.(reference.NamedTagged)
		if !ok {
			t.Fatalf("ref %q must carry an explicit tag (no implicit latest)", ref)
		}
		if tagged.Tag() == "latest" {
			t.Fatalf("ref %q uses bare latest — digest-pin policy requires a versioned tag (CIM-08)", ref)
		}
	}
}
```
No fakes needed — no interfaces, no Host. `tag_test.go` fakeDistributor pattern NOT used in Phase 11 (branch tests land Phase 12, per RESEARCH CIM-17 boundary).

---

### `go.mod` (config, n/a)

**Analog:** `go.mod:27` (self)

Promote `github.com/distribution/reference v0.6.0` from the indirect require block (line 27) to the direct block (lines 5-16):
```
github.com/distribution/reference v0.6.0    // direct, in first require block
```
Implementation order (A3): write `custom_test.go` importing `reference` FIRST, then `go mod tidy` performs the block move. Zero new modules — hash already anchored `go.sum:29-30`. A3 risk: worst case `// indirect` reappears if tidy runs before the import exists (aesthetic).

## Shared Patterns

### Validation-first, pre-mutation (D-31)
**Source:** `internal/create/name.go:34-47` + `internal/create/create.go:136-139`
**Apply to:** `custom.go` (`ValidateCustomImage`) — and in Phase 12, dual placement: cmd pre-check (`cmd/dcontext/create.go:48` `ValidateName` precedent) + `create.Run` re-validation at top (create.go:136-139 precedent, defense in depth).
```go
// 1. Validation first — before ANY state mutation (D-31).
if err := ValidateName(name); err != nil {
	return err
}
```

### Actionable D-33 error shape
**Source:** `internal/create/name.go:36-46`
**Apply to:** `custom.go` validator + all test pins. Errors name the rule violated, exact strings pinned by substring in tests (`name_test.go:33-58`).
```go
return fmt.Errorf("invalid environment name %q: use only [a-z0-9._-], max %d chars", name, maxNameLen)
```

### Stdout purity / stderr diagnostics
**Source:** `cmd/dcontext/create.go:44-74` + `internal/create/create.go:313`
**Apply to:** Phase 12 command wiring (custom.go itself is pure — no I/O). Errors returned from RunE go to stderr; stdout stays data-pure.

## No Analog Found

| File | Role | Data Flow | Reason |
|------|------|-----------|--------|
| — | — | — | All Phase 11 files have exact in-package analogs |

## Metadata

**Analog search scope:** `internal/create/` (full read: name.go, name_test.go, tag.go, tag_test.go, create.go), `cmd/dcontext/create.go`, `go.mod`
**Files scanned:** 8
**Pattern extraction date:** 2026-08-17
**Cycle check:** `custom.go` imports stdlib only (`fmt`, `sort`, `strings`) → no import cycle possible. `cmd/dcontext` already imports `internal/create` (`cmd/dcontext/create.go:9`); `internal/create` imports only `dockerops`/`registry`/stdlib (`create.go:12-16`). Phase 12 consumers (`create.Run`, `cmd/dcontext`) are downstream of the same package — confirmed safe.