package dockerops

import (
	"context"
	"strings"
	"testing"
)

// TestHelperImageIsPinnedAndShared pins the helper-image policy.
//
// Every short-lived root helper (archive pack/extract, data-dir cleanup) runs
// the same image, named in exactly one place. A floating "latest" would let
// the image change underneath the plugin between two runs of the same command
// — the same reason the dind image is version-paired and never implicit-latest
// (D-35).
func TestHelperImageIsPinnedAndShared(t *testing.T) {
	if HelperImage == "" || strings.HasSuffix(HelperImage, ":latest") || !strings.Contains(HelperImage, ":") {
		t.Fatalf("HelperImage = %q, want an explicitly tagged, non-latest reference", HelperImage)
	}
	cfg := helperContainerConfig([]string{"helper"}, nil)
	if cfg.Config.Image != HelperImage {
		t.Fatalf("archive helper image = %q, want the shared %q", cfg.Config.Image, HelperImage)
	}
}

// TestEnsureHelperImageIsANoOpWithoutAClient keeps the fake-API test path
// daemon-free: protocol tests construct a Host with only the narrow archive
// seam wired, and the availability check must not dereference the absent
// pinned client.
func TestEnsureHelperImageIsANoOpWithoutAClient(t *testing.T) {
	if err := ensureHelperImage(context.Background(), nil, nil); err != nil {
		t.Fatalf("ensureHelperImage with no client = %v, want nil", err)
	}
}
