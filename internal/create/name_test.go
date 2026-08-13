package create

import (
	"strings"
	"testing"
)

// name63 is a 63-char name: exactly the docker container-name limit (D-32).
const name63 = "abcdefghijklmnopqrstuvwxyz0123456789abcdefghijklmnopqrstuvwxyz0123456789a"

// name64 is one char over the limit.
const name64 = "abcdefghijklmnopqrstuvwxyz0123456789abcdefghijklmnopqrstuvwxyz0123456789ab"

// TestValidateNameValid: every accepted class passes with nil.
func TestValidateNameValid(t *testing.T) {
	valid := []string{
		"a",                    // single char
		"name.with-dot_under",  // all allowed punctuation
		"12345",                // digits only
		name63,                 // exact 63-char boundary
		"-leading-hyphen-ok",   // allowed chars; prefix ban is only for "dcontext-"
		"..",                   // allowed chars, no length constraint beyond 63
	}
	for _, name := range valid {
		if err := ValidateName(name); err != nil {
			t.Errorf("ValidateName(%q) = %v, want nil", name, err)
		}
	}
}

// TestValidateNameInvalid: every rejected class produces an actionable error
// naming the rule it violated (D-33).
func TestValidateNameInvalid(t *testing.T) {
	cases := []struct {
		name    string
		wantSub string // substring the error must contain
	}{
		{"UPPER", "[a-z0-9._-]"},
		{"with space", "[a-z0-9._-]"},
		{"a/b", "[a-z0-9._-]"},
		{"a:b", "[a-z0-9._-]"},
		{"ünïcode", "[a-z0-9._-]"},
		{name64, "63"},
		{"dcontext-x", "dcontext-"},
		{"dcontext-", "dcontext-"},
		{"", "empty"},
	}
	for _, tc := range cases {
		err := ValidateName(tc.name)
		if err == nil {
			t.Errorf("ValidateName(%q) = nil, want error", tc.name)
			continue
		}
		if !strings.Contains(err.Error(), tc.wantSub) {
			t.Errorf("ValidateName(%q) error %q, want substring %q", tc.name, err, tc.wantSub)
		}
	}
}
