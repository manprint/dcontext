package main

import (
	"context"
	"errors"
	"io"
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
		{name: "y without newline", input: "y", ok: true},
		{name: "no without newline", input: "no"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr strings.Builder
			err := confirmRemove(context.Background(), strings.NewReader(tt.input), &stderr, "demo")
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
	if err := confirmRemove(context.Background(), strings.NewReader("yes\n"), &stderr, "demo"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stderr.String(), "\n") {
		t.Fatalf("prompt must not add a newline: %q", stderr.String())
	}
}

func TestConfirmRemoveStableError(t *testing.T) {
	var stderr strings.Builder
	err := confirmRemove(context.Background(), strings.NewReader("no\n"), &stderr, "demo")
	if err == nil || err.Error() != removeConfirmationError {
		t.Fatalf("error = %v, want exact %q", err, removeConfirmationError)
	}
}

// An interrupt must end a prompt that is still waiting for input.
func TestConfirmRemoveReturnsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	in, w := io.Pipe()
	defer w.Close()
	done := make(chan error, 1)
	var stderr strings.Builder
	go func() { done <- confirmRemove(ctx, in, &stderr, "demo") }()
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}
