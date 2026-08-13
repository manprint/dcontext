package contextops

import (
	"context"
	"fmt"
)

// Use switches Docker's current context through the invoking CLI and verifies
// the config-store write by reading currentContext back (D-36).
func Use(ctx context.Context, name string) error {
	if _, err := reexec(ctx, "context", "use", name); err != nil {
		return fmt.Errorf("context use %s: %w", name, err)
	}

	current, err := CurrentContext()
	if err != nil {
		return fmt.Errorf("context use %s: verify: %w", name, err)
	}
	// Docker stores the default context as an empty currentContext field.
	if name == "default" && current == "" {
		return nil
	}
	if current != name {
		return fmt.Errorf("context use %s: verification failed (currentContext=%q)", name, current)
	}
	return nil
}
