package lifecycle

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

// Deactivate restores the context captured at activation, stops the
// environment container, and commits stopped state. A manually selected
// context is warned about but never allowed to change the restore target.
func Deactivate(ctx context.Context, root, name string, opts RunOptions) error {
	opts = opts.withDefaults()
	if err := Guard(ctx, true); err != nil {
		return err
	}

	envPath := filepath.Join(root, name, "env.json")
	env, err := opts.State.Read(envPath)
	if err != nil {
		return fmt.Errorf("read environment '%s': %w", name, err)
	}
	ctxName := "dcontext-" + name
	current, err := opts.Ctx.Current()
	if err != nil {
		return fmt.Errorf("read current context: %w", err)
	}
	if current != ctxName {
		fmt.Fprintf(opts.Stderr, "warning: current context was manually changed from '%s' (now '%s') — restoring activation-time previous context\n", ctxName, current)
	}

	previous := env.PreviousContext
	if previous == "" {
		previous = "default"
	}
	// Records written before Activate learned to inherit restore targets can
	// name another environment's context; restoring to it is only useful
	// while that daemon still runs.
	if strings.HasPrefix(previous, "dcontext-") {
		st, stErr := opts.Host.ContainerState(ctx, previous)
		if stErr != nil || !st.Running || previous == ctxName {
			fmt.Fprintf(opts.Stderr, "warning: previous context '%s' has no running daemon — restoring default\n", previous)
			previous = "default"
		}
	}
	if err := opts.Ctx.Use(ctx, previous); err != nil {
		fmt.Fprintf(opts.Stderr, "warning: previous context '%s' not found — falling back to default\n", previous)
		if fallbackErr := opts.Ctx.Use(ctx, "default"); fallbackErr != nil {
			return fmt.Errorf("restore default context: %w", fallbackErr)
		}
	}

	state, err := opts.Host.ContainerState(ctx, ctxName)
	if err != nil {
		return fmt.Errorf("check container '%s': %w", ctxName, err)
	}
	if state.Exists {
		if err := opts.Host.StopContainer(ctx, ctxName, 10); err != nil {
			return fmt.Errorf("stop container '%s': %w", ctxName, err)
		}
	}

	env.Status = "stopped"
	if err := opts.State.Write(envPath, env); err != nil {
		return fmt.Errorf("write environment '%s': %w", name, err)
	}
	fmt.Fprintf(opts.Stderr, "environment '%s' deactivated (context restored to %s)\n", name, previous)
	return nil
}
