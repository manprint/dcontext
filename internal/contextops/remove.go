package contextops

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Remove removes a docker context via the re-exec seam (D-16).
//
// Teardown is idempotent (Pattern 4, verified live — RESEARCH L272): `docker
// context rm` on a missing context exits 1 with "does not exist" in its
// output, which is treated as success. Any other failure propagates — the
// rollback in create collects teardown errors and reports them, but never
// mistakes a real removal error for success.
func Remove(ctx context.Context, name string) error {
	if _, err := reexec(ctx, "context", "rm", name); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && strings.Contains(string(exitErr.Stderr), "does not exist") {
			return nil // already gone — idempotent teardown
		}
		return fmt.Errorf("context rm %s: %w", name, err)
	}
	return nil
}
