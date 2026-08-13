package main

import (
	"strings"
	"testing"
)

func TestConfirmRemoveTokens(t *testing.T) {
	tests := []struct {
		name  string
		input string
		ok    bool
	}{
		{name: "lowercase y", input: "y\n", ok: true},
		{name: "uppercase Y", input: "Y\n", ok: true},
		{name: "trimmed yes", input: "  yes  \n", ok: true},
		{name: "uppercase YES", input: "YES\n", ok: true},
		{name: "negative", input: "n\n"},
		{name: "blank", input: "\n"},
		{name: "invalid", input: "yup\n"},
		{name: "eof", input: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr strings.Builder
			err := confirmRemove(strings.NewReader(tt.input), &stderr, "demo")
			if tt.ok {
				if err != nil {
					t.Fatalf("confirmRemove(%q) returned error: %v", tt.input, err)
				}
			} else if err == nil || err.Error() != removeConfirmationError {
				t.Fatalf("confirmRemove(%q) error = %v, want %q", tt.input, err, removeConfirmationError)
			}
			if got, want := stderr.String(), "Remove environment 'demo'? [y/N] "; got != want {
				t.Fatalf("stderr prompt = %q, want %q", got, want)
			}
		})
	}
}

func TestConfirmRemoveWritesOnlyToStderr(t *testing.T) {
	var stderr strings.Builder
	if err := confirmRemove(strings.NewReader("yes\n"), &stderr, "demo"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stderr.String(), "\n") {
		t.Fatalf("prompt must not add a newline: %q", stderr.String())
	}
}

func TestConfirmRemoveStableError(t *testing.T) {
	var stderr strings.Builder
	err := confirmRemove(strings.NewReader("no\n"), &stderr, "demo")
	if err == nil || err.Error() != removeConfirmationError {
		t.Fatalf("error = %v, want exact %q", err, removeConfirmationError)
	}
}
