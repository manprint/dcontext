package lifecycle

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dcontext/internal/dockerops"
	"dcontext/internal/registry"
)

func removeOptions(env registry.Env) (RunOptions, *lifecycleHostFake, *lifecycleContextFake, *lifecycleStateFake, *strings.Builder) {
	host := &lifecycleHostFake{state: dockerops.ContainerState{Exists: true, Running: true}}
	ctxOps := &lifecycleContextFake{current: "dcontext-demo", useErr: map[string]error{}}
	state := &lifecycleStateFake{env: env}
	var stderr strings.Builder
	return RunOptions{Stderr: &stderr, Host: host, Ctx: ctxOps, State: state, Confirm: func(string) error { return nil }}, host, ctxOps, state, &stderr
}

func TestRemoveForceStopsSwitchesRemovesDataAndWrites(t *testing.T) {
	clearLifecycleEnv(t)
	root := t.TempDir()
	envDir := filepath.Join(root, "demo")
	if err := os.MkdirAll(filepath.Join(envDir, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	opts, host, ctxOps, state, stderr := removeOptions(registry.Env{Name: "demo", Status: "running"})

	if err := Remove(context.Background(), root, "demo", true, opts); err != nil {
		t.Fatalf("Remove failed: %v", err)
	}
	if len(host.stopCalls) != 1 || host.stopTimeout[0] != 10 {
		t.Fatalf("unexpected stop calls: %v/%v", host.stopCalls, host.stopTimeout)
	}
	if got := strings.Join(host.removeCalls, ","); got != "dcontext-demo" {
		t.Fatalf("unexpected container remove calls: %q", got)
	}
	if got := strings.Join(ctxOps.useCalls, ","); got != "default" {
		t.Fatalf("unexpected context switch calls: %q", got)
	}
	if got := strings.Join(ctxOps.removeCalls, ","); got != "dcontext-demo" {
		t.Fatalf("unexpected context remove calls: %q", got)
	}
	if got := strings.Join(host.removeDirCalls, ","); got != filepath.Join(root, "demo") {
		t.Fatalf("unexpected data removal calls: %q", got)
	}
	if state.env.Status != "removed" || !strings.Contains(stderr.String(), "removed") {
		t.Fatalf("unexpected state/output: %+v %q", state.env, stderr.String())
	}
}

func TestRemoveRequiresConfirmationBeforeMutation(t *testing.T) {
	clearLifecycleEnv(t)
	root := t.TempDir()
	envDir := filepath.Join(root, "demo")
	if err := os.MkdirAll(filepath.Join(envDir, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	opts, host, ctxOps, state, stderr := removeOptions(registry.Env{Name: "demo", Status: "stopped"})
	host.state = dockerops.ContainerState{Exists: true, Running: false}
	opts.Confirm = nil

	err := Remove(context.Background(), root, "demo", false, opts)
	if err == nil || err.Error() != RemoveConfirmationError {
		t.Fatalf("expected exact confirmation error, got %v", err)
	}
	if len(host.stopCalls) != 0 || len(host.removeCalls) != 0 || len(host.removeDirCalls) != 0 || len(ctxOps.useCalls) != 0 || len(ctxOps.removeCalls) != 0 || len(state.writes) != 0 {
		t.Fatalf("unconfirmed remove mutated resources: host=%+v ctx=%+v state=%+v", host, ctxOps, state)
	}
	if _, err := os.Stat(envDir); err != nil {
		t.Fatalf("unconfirmed remove changed environment directory: %v", err)
	}
	if stderr.Len() != 0 {
		t.Fatalf("lifecycle confirmation should not emit a prompt: %q", stderr.String())
	}
}

func TestRemoveForceSkipsConfirmationCallback(t *testing.T) {
	clearLifecycleEnv(t)
	root := t.TempDir()
	envDir := filepath.Join(root, "demo")
	if err := os.MkdirAll(filepath.Join(envDir, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	opts, _, _, _, _ := removeOptions(registry.Env{Name: "demo", Status: "stopped"})
	opts.Confirm = func(string) error {
		return errors.New("confirmation callback must not run for force")
	}

	if err := Remove(context.Background(), root, "demo", true, opts); err != nil {
		t.Fatalf("force Remove failed: %v", err)
	}
}

func TestRemoveRunningWithoutForceBlocksBeforeMutation(t *testing.T) {
	clearLifecycleEnv(t)
	opts, host, ctxOps, state, _ := removeOptions(registry.Env{Name: "demo", Status: "running"})

	err := Remove(context.Background(), t.TempDir(), "demo", false, opts)
	if err == nil || !strings.Contains(err.Error(), "use --force") {
		t.Fatalf("expected active-environment guard, got %v", err)
	}
	if len(host.stopCalls) != 0 || len(host.removeCalls) != 0 || len(ctxOps.useCalls) != 0 || len(ctxOps.removeCalls) != 0 || len(host.removeDirCalls) != 0 || len(state.writes) != 0 {
		t.Fatalf("blocked remove mutated resources: host=%+v ctx=%+v state=%+v", host, ctxOps, state)
	}
}

func TestRemoveCreatingWithoutContainerIsIdempotent(t *testing.T) {
	clearLifecycleEnv(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "demo", "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	opts, host, ctxOps, state, _ := removeOptions(registry.Env{Name: "demo", Status: "creating"})
	host.state = dockerops.ContainerState{}
	ctxOps.current = ""

	if err := Remove(context.Background(), root, "demo", false, opts); err != nil {
		t.Fatalf("Remove creating failed: %v", err)
	}
	if len(host.stopCalls) != 0 || len(ctxOps.removeCalls) != 1 || state.env.Status != "removed" {
		t.Fatalf("unexpected creating cleanup: stops=%v removes=%v env=%+v", host.stopCalls, ctxOps.removeCalls, state.env)
	}
}

func TestRemoveForceReconstructsBrokenState(t *testing.T) {
	clearLifecycleEnv(t)
	root := t.TempDir()
	envDir := filepath.Join(root, "demo")
	if err := os.MkdirAll(filepath.Join(envDir, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(envDir, "env.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	opts, host, ctxOps, _, _ := removeOptions(registry.Env{})
	opts.State = stateAdapter{}
	host.state = dockerops.ContainerState{Exists: true, Running: false}
	ctxOps.current = ""

	if err := Remove(context.Background(), root, "demo", true, opts); err != nil {
		t.Fatalf("broken-state Remove failed: %v", err)
	}
	if _, err := os.Stat(envDir); !os.IsNotExist(err) {
		t.Fatalf("broken environment directory remains, stat err=%v", err)
	}
}

func TestRemoveFailureInjectionPreservesOrdering(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*lifecycleHostFake, *lifecycleContextFake, *lifecycleStateFake)
		want  string
	}{
		{name: "stop", setup: func(h *lifecycleHostFake, _ *lifecycleContextFake, _ *lifecycleStateFake) {
			h.stopErr = errors.New("stop")
		}, want: "stop container"},
		{name: "container-remove", setup: func(h *lifecycleHostFake, _ *lifecycleContextFake, _ *lifecycleStateFake) {
			h.removeErr = errors.New("remove container")
		}, want: "remove container"},
		{name: "current", setup: func(_ *lifecycleHostFake, c *lifecycleContextFake, _ *lifecycleStateFake) {
			c.currentErr = errors.New("current")
		}, want: "read current context"},
		{name: "switch", setup: func(_ *lifecycleHostFake, c *lifecycleContextFake, _ *lifecycleStateFake) {
			c.useErr["default"] = errors.New("switch")
		}, want: "switch away"},
		{name: "context-remove", setup: func(_ *lifecycleHostFake, c *lifecycleContextFake, _ *lifecycleStateFake) {
			c.removeErr = errors.New("remove")
		}, want: "remove context"},
		{name: "data", setup: func(h *lifecycleHostFake, _ *lifecycleContextFake, _ *lifecycleStateFake) {
			h.removeDirErr = errors.New("data")
		}, want: "remove data directory"},
		{name: "write", setup: func(_ *lifecycleHostFake, _ *lifecycleContextFake, s *lifecycleStateFake) {
			s.writeErr = errors.New("write")
		}, want: "write removed environment"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clearLifecycleEnv(t)
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, "demo", "data"), 0o700); err != nil {
				t.Fatal(err)
			}
			opts, host, ctxOps, state, _ := removeOptions(registry.Env{Name: "demo", Status: "stopped"})
			ctxOps.current = "dcontext-demo"
			host.state.Running = false
			tc.setup(host, ctxOps, state)
			err := Remove(context.Background(), root, "demo", false, opts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q error, got %v", tc.want, err)
			}
			if tc.name != "data" && tc.name != "write" && (len(host.removeDirCalls) != 0 || len(state.writes) != 0) {
				t.Fatalf("failure crossed teardown boundary: dirs=%v writes=%d", host.removeDirCalls, len(state.writes))
			}
			if tc.name == "data" && len(state.writes) != 0 {
				t.Fatalf("data cleanup failure must preserve state: writes=%d", len(state.writes))
			}
		})
	}
}

func TestRemoveGuardRunsBeforeStateRead(t *testing.T) {
	t.Setenv("DOCKER_HOST", "unix:///tmp/secret.sock")
	opts, _, _, state, _ := removeOptions(registry.Env{Name: "demo"})

	err := Remove(context.Background(), t.TempDir(), "demo", true, opts)
	if err == nil || !strings.Contains(err.Error(), "DOCKER_HOST") {
		t.Fatalf("expected guard error, got %v", err)
	}
	if state.readCount != 0 {
		t.Fatalf("guard must run before state read, got %d reads", state.readCount)
	}
}

func TestRemoveDeletesLeftoverBootstrapContainer(t *testing.T) {
	clearLifecycleEnv(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "demo", "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	opts, host, _, state, _ := removeOptions(registry.Env{Name: "demo", Status: "creating"})
	host.state = dockerops.ContainerState{}
	host.perName = map[string]dockerops.ContainerState{
		"dcontext-demo" + dockerops.ContainerBootstrapSuffix: {Exists: true, Running: true},
	}

	if err := Remove(context.Background(), root, "demo", true, opts); err != nil {
		t.Fatalf("Remove failed: %v", err)
	}
	if got := strings.Join(host.removeCalls, ","); got != "dcontext-demo"+dockerops.ContainerBootstrapSuffix {
		t.Fatalf("leftover bootstrap must be removed, got remove calls %q", got)
	}
	if state.env.Status != "removed" {
		t.Fatalf("unexpected env state: %+v", state.env)
	}
}
