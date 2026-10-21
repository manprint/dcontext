package lifecycle

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"dcontext/internal/create"
	"dcontext/internal/dockerops"
	"dcontext/internal/registry"
)

// Remove tears down an environment in safety order: stop the host container,
// switch away from its current context, remove the context, remove dind data
// through a root helper, then record the terminal state. Force permits removal
// of a running or unreadable environment but never bypasses a failed stop.
func Remove(ctx context.Context, root, name string, force bool, opts RunOptions) error {
	opts = opts.withDefaults()
	if err := Guard(ctx, true); err != nil {
		return err
	}
	if err := create.ValidateName(name); err != nil {
		return err
	}

	envDir := filepath.Join(root, name)
	envPath := filepath.Join(envDir, "env.json")
	dataDir := envDir
	ctxName := "dcontext-" + name

	env, readErr := opts.State.Read(envPath)
	if readErr != nil {
		if !force {
			return fmt.Errorf("read environment '%s': %w (use --force to remove broken state)", name, readErr)
		}
		env = registry.Env{Name: name, SchemaVersion: registry.EnvSchemaVersion}
	}
	env.Name = name

	state, err := opts.Host.ContainerState(ctx, ctxName)
	if err != nil {
		return fmt.Errorf("check container '%s': %w", ctxName, err)
	}
	if state.Running && !force {
		return fmt.Errorf("environment '%s' is active — deactivate it first, or use --force", name)
	}
	if !force {
		if err := opts.Confirm(name); err != nil {
			return err
		}
	}
	if state.Exists {
		if err := opts.Host.StopContainer(ctx, ctxName, 10); err != nil {
			return fmt.Errorf("stop container '%s': %w", ctxName, err)
		}
		if err := opts.Host.RemoveContainer(ctx, ctxName); err != nil {
			return fmt.Errorf("remove container '%s': %w", ctxName, err)
		}
	}
	// A create killed between bootstrap start and its rollback leaves the
	// bootstrap container behind; it holds the certs bind and would block a
	// later create of the same name.
	bootName := ctxName + dockerops.ContainerBootstrapSuffix
	boot, err := opts.Host.ContainerState(ctx, bootName)
	if err != nil {
		return fmt.Errorf("check container '%s': %w", bootName, err)
	}
	if boot.Exists {
		if err := opts.Host.RemoveContainer(ctx, bootName); err != nil {
			return fmt.Errorf("remove container '%s': %w", bootName, err)
		}
	}

	current, err := opts.Ctx.Current()
	if err != nil {
		return fmt.Errorf("read current context: %w", err)
	}
	if current == ctxName {
		if err := opts.Ctx.Use(ctx, "default"); err != nil {
			return fmt.Errorf("switch away from context '%s': %w", ctxName, err)
		}
	}
	if err := opts.Ctx.Remove(ctx, ctxName); err != nil {
		return fmt.Errorf("remove context '%s': %w", ctxName, err)
	}
	if err := opts.Host.RemoveDataDir(ctx, dataDir); err != nil {
		return fmt.Errorf("remove data directory '%s': %w", dataDir, err)
	}
	env.Status = "removed"
	if _, err := os.Stat(envDir); err == nil {
		// Persist the terminal state only after all external resources are gone.
		// A helper failure therefore leaves env.json intact and recoverable.
		if err := opts.State.Write(envPath, env); err != nil {
			return fmt.Errorf("write removed environment '%s': %w", name, err)
		}
		if err := os.Remove(envPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove terminal env.json '%s': %w", envPath, err)
		}
		if err := os.Remove(envDir); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove environment directory '%s': %w", envDir, err)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("check environment directory '%s': %w", envDir, err)
	}
	fmt.Fprintf(opts.Stderr, "environment '%s' removed\n", name)
	return nil
}
