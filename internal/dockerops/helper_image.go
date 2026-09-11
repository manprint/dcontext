package dockerops

import (
	"context"
	"fmt"
	"io"

	"github.com/moby/moby/client"
)

// HelperImage is the image every short-lived root helper runs: the data-dir
// cleanup helper (STATE-04) and the archive pack/extract helper. It is pinned
// to a major tag rather than the floating "latest" for the same reason the
// dind image is version-paired and never implicit-latest (D-35): a helper that
// silently changes underneath the plugin is not reproducible.
//
// The helpers never execute anything from the image itself — the archive
// helper runs the bind-mounted dcontext binary with a read-only rootfs, and
// the cleanup helper runs a single POSIX `sh` builtin pipeline — so the image
// is only ever a minimal namespace to run in.
const HelperImage = "alpine:3"

// ensureHelperImage guarantees HelperImage exists locally before a helper
// container is created. ContainerCreate does not pull an absent image, so
// without this every helper-backed operation (remove, export, import) fails on
// a host that has never pulled the helper image — and it fails as an opaque
// "No such image" from the daemon at the worst possible moment, in the middle
// of a teardown or an import rollback.
//
// A nil client is the fake-API test path (Host wired with only the narrow
// archive seam) and is a no-op. The local inspect is a single cheap call per
// helper, so the result is deliberately not memoized: caching it would mean
// holding a client reference for the process lifetime to save roughly a
// millisecond on the one or two helpers a command runs.
func ensureHelperImage(ctx context.Context, c *client.Client, progress io.Writer) error {
	if c == nil {
		return nil
	}
	if progress == nil {
		progress = io.Discard
	}
	if _, err := c.ImageInspect(ctx, HelperImage); err == nil {
		return nil
	}
	if err := PullImage(ctx, c, HelperImage, progress); err != nil {
		return fmt.Errorf("helper image %s is unavailable: %w", HelperImage, err)
	}
	return nil
}
