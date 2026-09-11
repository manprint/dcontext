package create

import (
	"fmt"
	"strings"
	"testing"

	"github.com/distribution/reference"
)

// TestCustomImageNamesNonEmpty: the curated list must never be empty —
// help/validation/resolution all read it (CIM-02).
func TestCustomImageNamesNonEmpty(t *testing.T) {
	if len(CustomImageNames()) == 0 {
		t.Fatal("CustomImageNames() = empty list, want at least one curated name (CIM-02)")
	}
}

// TestCustomImageNamesSorted: names are strictly ascending — deterministic
// help listing (HLP-06) and error messages.
func TestCustomImageNamesSorted(t *testing.T) {
	names := CustomImageNames()
	for i := 1; i < len(names); i++ {
		if names[i-1] >= names[i] {
			t.Fatalf("names must be strictly sorted, got %v", names)
		}
	}
}

// TestCustomImageNamesUnique: no duplicate names in the curated list.
func TestCustomImageNamesUnique(t *testing.T) {
	names := CustomImageNames()
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		if seen[name] {
			t.Fatalf("duplicate curated name %q in %v", name, names)
		}
		seen[name] = true
	}
}

// TestCustomImageRefResolvesAllNames: every name from CustomImageNames()
// resolves via CustomImageRef to a non-empty ref (CIM-02 — resolution and
// the name list read the same map).
func TestCustomImageRefResolvesAllNames(t *testing.T) {
	for _, name := range CustomImageNames() {
		ref, ok := CustomImageRef(name)
		if !ok {
			t.Fatalf("CustomImageRef(%q) = ok=false, want resolution", name)
		}
		if ref == "" {
			t.Fatalf("CustomImageRef(%q) = empty ref, want non-empty", name)
		}
	}
	if ref, ok := CustomImageRef("bogus"); ok {
		t.Fatalf("CustomImageRef(bogus) = (%q, true), want ok=false", ref)
	}
}

// TestValidateCustomImageValid: both exact curated names validate with nil
// (exact case-sensitive match, CIM-03).
func TestValidateCustomImageValid(t *testing.T) {
	for _, name := range CustomImageNames() {
		if err := ValidateCustomImage(name); err != nil {
			t.Errorf("ValidateCustomImage(%q) = %v, want nil", name, err)
		}
	}
}

// TestValidateCustomImageUnknownListsChoices: unknown names must error AND
// the error must list every valid choice from the map itself (CIM-03, D-33)
// — the error text derives from CustomImageNames(), never a second copy.
func TestValidateCustomImageUnknownListsChoices(t *testing.T) {
	err := ValidateCustomImage("bogus")
	if err == nil {
		t.Fatal("ValidateCustomImage(bogus) = nil, want error")
	}
	shape := fmt.Sprintf("invalid custom image %q: must be one of [", "bogus")
	if !strings.HasPrefix(err.Error(), shape) {
		t.Errorf("error %q must match D-33 shape %q", err, shape)
	}
	for _, name := range CustomImageNames() {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q must list valid choice %q", err, name)
		}
	}
}

// TestValidateCustomImageCaseSensitive: case/typo variants must error —
// no fuzzy/partial matching (CIM-03). Exact match by construction.
func TestValidateCustomImageCaseSensitive(t *testing.T) {
	for _, wrong := range []string{"Dind-Official-Full", "DIND-OFFICIAL-FULL", "Dind-Official-Full-Minimal", ""} {
		if err := ValidateCustomImage(wrong); err == nil {
			t.Errorf("ValidateCustomImage(%q) = nil, want error (case-sensitive, CIM-03)", wrong)
		}
	}
}

// TestCuratedRefsGrammar: every curated ref must parse with the Docker CLI's
// exact grammar, be fully qualified on ghcr.io, carry an explicit tag, and
// never be bare "latest" (CIM-02, CIM-08 digest-pin policy).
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
