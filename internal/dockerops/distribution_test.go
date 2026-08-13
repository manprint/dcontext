package dockerops

import (
	"errors"
	"strings"
	"testing"
)

// TestMapDistributionErrorManifestUnknown: a daemon error containing
// "manifest unknown" maps to ErrTagNotFound (Pitfall 4 — only this substring
// is authoritative for a missing tag).
func TestMapDistributionErrorManifestUnknown(t *testing.T) {
	raw := errors.New("Error response from daemon: manifest unknown: manifest unknown")
	if got := mapDistributionError(raw); !errors.Is(got, ErrTagNotFound) {
		t.Fatalf("mapDistributionError(manifest unknown) = %v, want ErrTagNotFound", got)
	}
}

// TestMapDistributionErrorPropagates: any other daemon/network error must
// propagate unchanged — a transient outage is NOT a missing tag (Pitfall 4).
func TestMapDistributionErrorPropagates(t *testing.T) {
	raw := errors.New("Get \"https://registry-1.docker.io/v2/\": dial tcp: connection refused")
	got := mapDistributionError(raw)
	if got != raw || errors.Is(got, ErrTagNotFound) {
		t.Fatalf("mapDistributionError(network error) = %v, want the original error propagated", got)
	}
}

// TestMapDistributionErrorNil: nil passes through.
func TestMapDistributionErrorNil(t *testing.T) {
	if got := mapDistributionError(nil); got != nil {
		t.Fatalf("mapDistributionError(nil) = %v, want nil", got)
	}
}

// TestErrTagNotFoundMessage: the sentinel's message is descriptive enough to
// surface in chain-walk errors.
func TestErrTagNotFoundMessage(t *testing.T) {
	if !strings.Contains(ErrTagNotFound.Error(), "tag not found") {
		t.Fatalf("ErrTagNotFound message %q, want containing %q", ErrTagNotFound, "tag not found")
	}
}
