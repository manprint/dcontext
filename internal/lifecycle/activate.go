package lifecycle

import (
	"context"
	"fmt"
	"path/filepath"
)

// Activate starts an existing environment when needed, waits for its TLS
// daemon, switches Docker's current context, and commits the running state.
// Guard and all preconditions run before mutation (D-37/D-31).
func Activate(ctx context.Context, root, name string, opts RunOptions) error {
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
	state, err := opts.Host.ContainerState(ctx, ctxName)
	if err != nil {
		return fmt.Errorf("check container '%s': %w", ctxName, err)
	}
	if !state.Exists {
		return fmt.Errorf("container '%s' not found — environment may be corrupt (run 'docker dcontext remove %s --force')", ctxName, name)
	}

	current, err := opts.Ctx.Current()
	if err != nil {
		return fmt.Errorf("read current context: %w", err)
	}
	if state.Running && current == ctxName {
		fmt.Fprintf(opts.Stderr, "environment '%s' already active\n", name)
		return nil
	}
	if state.Running && env.Status != "running" {
		return fmt.Errorf("environment '%s' has inconsistent state: container is running but env.json status is %q", name, env.Status)
	}

	// Capture activation-time context only on the first activation. Empty means
	// Docker's default context, represented explicitly for safe restoration.
	if env.PreviousContext == "" {
		env.PreviousContext = current
		if env.PreviousContext == "" {
			env.PreviousContext = "default"
		}
	}

	if !state.Running {
		if err := opts.Host.StartContainer(ctx, ctxName); err != nil {
			return fmt.Errorf("start container '%s': %w", ctxName, err)
		}
		if err := opts.Waiter.WaitReady(ctx, env.Port, filepath.Join(root, name, "certs")); err != nil {
			return fmt.Errorf("wait for environment '%s': %w", name, err)
		}
	}

	if err := opts.Ctx.Use(ctx, ctxName); err != nil {
		return fmt.Errorf("activate context '%s': %w", ctxName, err)
	}
	env.Status = "running"
	if err := opts.State.Write(envPath, env); err != nil {
		return fmt.Errorf("write environment '%s': %w", name, err)
	}

	fmt.Fprintf(opts.Stderr, "environment '%s' activated (context: %s)\n", name, ctxName)
	return nil
}
