package lifecycle

import (
	"context"
	"fmt"
	"path/filepath"

	"dcontext/internal/registry"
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
	if state.Running && env.Status != "running" {
		return fmt.Errorf("environment '%s' has inconsistent state: container is running but env.json status is %q", name, env.Status)
	}
	if state.Running && current == ctxName {
		fmt.Fprintf(opts.Stderr, "environment '%s' already active\n", name)
		return nil
	}

	// Capture activation-time context only on the first activation. Empty means
	// Docker's default context, represented explicitly for safe restoration.
	if env.PreviousContext == "" {
		env.PreviousContext = current
		if env.PreviousContext == "" {
			env.PreviousContext = "default"
		}
	}

	if !state.Running || current != ctxName {
		// Auto-deactivate rivals before switching. Two rival classes:
		//   1. any OTHER environment currently running on the same loopback
		//      port (host networking: one dind daemon per port) — repairs
		//      envs created before registry-aware port allocation (persistent
		//      env.json claim). Without it, the rival daemon either holds the
		//      port (target dockerd fails to bind and exits) or answers the
		//      TLS wait with its own certs — every dind CA is subject-named
		//      "docker:dind CA" but keyed differently, so the handshake fails
		//      with x509 unknown-authority.
		//   2. the currently-selected environment (docker current context),
		//      regardless of port — this makes activate a true switch:
		//      `activate odoo19` while il-secondo is current deactivates
		//      il-secondo even though port uniqueness gives them different
		//      ports. Non-selected environments on other ports stay running.
		if err := stopRivals(ctx, root, name, env.Port, current, opts); err != nil {
			return err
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

// stopRivals deactivates every OTHER environment that conflicts with the
// records the same loopback port and whose container is currently running.
// stopRivals deactivates every OTHER environment that conflicts with the
// activation target: (1) any env whose env.json records the same loopback
// port (the registry scan is the authoritative port claim — the persistent
// env.json record, not just the live socket), and (2) the environment
// currently selected as the Docker context, regardless of port — the true
// switch case. Rival env.json is committed as stopped so the state matches
// the container. Errors abort before any target mutation, keeping the
// pre-mutation guarantee (D-31).
func stopRivals(ctx context.Context, root, name string, port int, current string, opts RunOptions) error {
	entries, err := registry.Scan(root)
	if err != nil {
		return fmt.Errorf("scan environments for port %d: %w", port, err)
	}
	for _, e := range entries {
		if e.Err != nil || e.Env == nil || e.Env.Name == name {
			continue
		}
		rivalCtx := "dcontext-" + e.Env.Name
		// A port claim only conflicts when the target actually has one: a
		// pre-D-20 record with port 0 must not "collide" with every other
		// port-less environment. The context-switch class stays unconditional
		// so activating a port-less legacy environment still deactivates the
		// currently selected one.
		samePort := port > 0 && e.Env.Port == port
		if !samePort && rivalCtx != current {
			continue
		}
		st, err := opts.Host.ContainerState(ctx, rivalCtx)
		if err != nil {
			return fmt.Errorf("check container '%s': %w", rivalCtx, err)
		}
		if !st.Running {
			continue
		}
		reason := fmt.Sprintf("port %d", port)
		if rivalCtx == current {
			reason = "context switch"
		}
		if err := opts.Host.StopContainer(ctx, rivalCtx, 10); err != nil {
			return fmt.Errorf("stop conflicting environment '%s': %w", e.Env.Name, err)
		}
		e.Env.Status = "stopped"
		if err := opts.State.Write(filepath.Join(root, e.Env.Name, "env.json"), *e.Env); err != nil {
			return fmt.Errorf("write environment '%s': %w", e.Env.Name, err)
		}
		fmt.Fprintf(opts.Stderr, "environment '%s' stopped (%s released for '%s')\n", e.Env.Name, reason, name)
	}
	return nil
}
