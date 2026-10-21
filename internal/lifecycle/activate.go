package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"dcontext/internal/create"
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
		return fmt.Errorf("environment '%s' has inconsistent state: container is running but env.json status is %q (run 'docker dcontext deactivate %s' to reset it)", name, env.Status, name)
	}
	if state.Running && current == ctxName {
		fmt.Fprintf(opts.Stderr, "environment '%s' already active\n", name)
		return nil
	}

	// Capture activation-time context only on the first activation. Empty means
	// Docker's default context, represented explicitly for safe restoration.
	if env.PreviousContext == "" {
		env.PreviousContext = restoreTarget(root, current, opts)
	}

	// Every mutation is journaled before it is attempted, so a failure at any
	// later step puts the host back as it was: the target container stopped
	// again (left running beside a "stopped" env.json, every later activate
	// would refuse it as inconsistent), the stopped rivals running again and
	// Docker's current context restored.
	journal := activateJournal{previous: current}
	fail := func(err error) error { return journal.rollback(ctx, root, ctxName, err, opts) }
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
	if !state.Running || current != ctxName {
		if err := stopRivals(ctx, root, name, env.Port, current, &journal, opts); err != nil {
			return fail(err)
		}
	}
	if !state.Running {
		// Set before the call: a start interrupted mid-request may still have
		// started the container, and stopping an exited one is a no-op.
		journal.started = true
		if err := opts.Host.StartContainer(ctx, ctxName); err != nil {
			return fail(fmt.Errorf("start container '%s': %w", ctxName, err))
		}
		if err := opts.Waiter.WaitReady(ctx, env.Port, filepath.Join(root, name, "certs")); err != nil {
			return fail(fmt.Errorf("wait for environment '%s': %w", name, err))
		}
	}

	// Journaled before the call: a failed `docker context use` may still have
	// switched, and restoring the original context is idempotent.
	journal.switched = current != ctxName
	if err := opts.Ctx.Use(ctx, ctxName); err != nil {
		return fail(fmt.Errorf("activate context '%s': %w", ctxName, err))
	}
	env.Status = "running"
	if err := opts.State.Write(envPath, env); err != nil {
		return fail(fmt.Errorf("write environment '%s': %w", name, err))
	}

	fmt.Fprintf(opts.Stderr, "environment '%s' activated (context: %s)\n", name, ctxName)
	return nil
}

// restoreTarget picks the context Deactivate will return to. A dcontext
// context that is current now belongs to an environment this activation stops
// as a rival, so restoring to it would point Docker at a dead daemon: inherit
// that environment's own restore target instead, else the default context.
func restoreTarget(root, current string, opts RunOptions) string {
	if current == "" {
		return "default"
	}
	rival, ok := strings.CutPrefix(current, "dcontext-")
	if !ok {
		return current
	}
	if create.ValidateName(rival) == nil {
		env, err := opts.State.Read(filepath.Join(root, rival, "env.json"))
		if err == nil && env.PreviousContext != "" && !strings.HasPrefix(env.PreviousContext, "dcontext-") {
			return env.PreviousContext
		}
	}
	return "default"
}

// stopRivals deactivates every OTHER environment that conflicts with the
// activation target: (1) any env whose env.json records the same loopback
// port (the registry scan is the authoritative port claim — the persistent
// env.json record, not just the live socket), and (2) the environment
// currently selected as the Docker context, regardless of port — the true
// switch case. Rival env.json is committed as stopped so the state matches
// the container. Each rival is journaled before its stop, so an error here
// (or at any later step) restarts the rivals already stopped and the target
// is never touched (D-31).
func stopRivals(ctx context.Context, root, name string, port int, current string, journal *activateJournal, opts RunOptions) error {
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
		if err := stopRival(ctx, root, *e.Env, journal, opts); err != nil {
			return err
		}
		fmt.Fprintf(opts.Stderr, "environment '%s' stopped (%s released for '%s')\n", e.Env.Name, reason, name)
	}
	return nil
}

// stopRival stops one running rival under its own mutation lock, so a
// concurrent command on the rival cannot interleave with the stop and the
// env.json commit.
func stopRival(ctx context.Context, root string, rival registry.Env, journal *activateJournal, opts RunOptions) error {
	if opts.LockEnv != nil {
		unlock, err := opts.LockEnv(rival.Name)
		if err != nil {
			return fmt.Errorf("stop conflicting environment '%s': %w", rival.Name, err)
		}
		defer unlock()
	}
	// Journaled before the stop, with the env.json value it had: an
	// interrupted stop may still have stopped it, and restarting a running
	// container is a no-op.
	journal.rivals = append(journal.rivals, rival)
	if err := opts.Host.StopContainer(ctx, "dcontext-"+rival.Name, 10); err != nil {
		return fmt.Errorf("stop conflicting environment '%s': %w", rival.Name, err)
	}
	rival.Status = "stopped"
	if err := opts.State.Write(filepath.Join(root, rival.Name, "env.json"), rival); err != nil {
		return fmt.Errorf("write environment '%s': %w", rival.Name, err)
	}
	return nil
}

// activateJournal records what an activation changed, in order, so a failure
// at any later step can undo exactly that.
type activateJournal struct {
	previous string         // current context before the activation
	started  bool           // the target container was started by this run
	switched bool           // the current context was moved to the target
	rivals   []registry.Env // rivals stopped, with their pre-stop env.json
}

// rollback undoes the journal in reverse and returns cause joined with every
// step that could not be undone. It runs under cleanupContext: an
// interrupted command still restores the host.
func (j *activateJournal) rollback(ctx context.Context, root, ctxName string, cause error, opts RunOptions) error {
	if !j.started && !j.switched && len(j.rivals) == 0 {
		return cause
	}
	rctx, cancel := cleanupContext(ctx)
	defer cancel()
	errs := []error{cause}
	if j.started {
		if err := opts.Host.StopContainer(rctx, ctxName, 10); err != nil {
			errs = append(errs, fmt.Errorf("stop container '%s' after failed activation: %w", ctxName, err))
		}
	}
	for i := len(j.rivals) - 1; i >= 0; i-- {
		if err := restartRival(rctx, root, j.rivals[i], opts); err != nil {
			errs = append(errs, err)
		}
	}
	if j.switched {
		previous := j.previous
		if previous == "" {
			previous = "default"
		}
		if err := opts.Ctx.Use(rctx, previous); err != nil {
			errs = append(errs, fmt.Errorf("restore context '%s' after failed activation: %w", previous, err))
		}
	}
	return errors.Join(errs...)
}

// restartRival undoes stopRival: under the rival's lock, its container runs
// again, env.json gets back its pre-stop value and its daemon answers. The
// record is restored as soon as the container runs — before the wait — so a
// slow daemon never leaves a running container beside a "stopped" env.json.
func restartRival(ctx context.Context, root string, rival registry.Env, opts RunOptions) error {
	if opts.LockEnv != nil {
		unlock, err := opts.LockEnv(rival.Name)
		if err != nil {
			return fmt.Errorf("restart conflicting environment '%s': %w", rival.Name, err)
		}
		defer unlock()
	}
	if err := opts.Host.StartContainer(ctx, "dcontext-"+rival.Name); err != nil {
		return fmt.Errorf("restart conflicting environment '%s': %w", rival.Name, err)
	}
	if err := opts.State.Write(filepath.Join(root, rival.Name, "env.json"), rival); err != nil {
		return fmt.Errorf("restore environment '%s': %w", rival.Name, err)
	}
	// A pre-D-20 record has no port to wait on.
	if rival.Port > 0 {
		if err := opts.Waiter.WaitReady(ctx, rival.Port, filepath.Join(root, rival.Name, "certs")); err != nil {
			return fmt.Errorf("restart conflicting environment '%s': %w", rival.Name, err)
		}
	}
	return nil
}
