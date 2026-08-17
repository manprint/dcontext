package create

import (
	"strings"
	"testing"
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