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

type lifecycleHostFake struct {
	state          dockerops.ContainerState
	stateErr       error
	startErr       error
	stopErr        error
	removeDirErr   error
	removeErr      error
	stateCalls     []string
	startCalls     []string
	stopCalls      []string
	stopTimeout    []int
	removeDirCalls []string
	removeCalls    []string
}

func (f *lifecycleHostFake) ContainerState(_ context.Context, name string) (dockerops.ContainerState, error) {
	f.stateCalls = append(f.stateCalls, name)
	return f.state, f.stateErr
}

func (f *lifecycleHostFake) StartContainer(_ context.Context, name string) error {
	f.startCalls = append(f.startCalls, name)
	if f.startErr == nil {
		f.state.Running = true
	}
	return f.startErr
}

func (f *lifecycleHostFake) StopContainer(_ context.Context, name string, timeoutSec int) error {
	f.stopCalls = append(f.stopCalls, name)
	f.stopTimeout = append(f.stopTimeout, timeoutSec)
	if f.stopErr == nil {
		f.state.Running = false
	}
	return f.stopErr
}

func (f *lifecycleHostFake) RemoveDataDir(_ context.Context, path string) error {
	f.removeDirCalls = append(f.removeDirCalls, path)
	for _, child := range []string{"data", "certs"} {
		_ = os.RemoveAll(filepath.Join(path, child))
	}
	return f.removeDirErr
}

func (f *lifecycleHostFake) RemoveContainer(_ context.Context, name string) error {
	f.removeCalls = append(f.removeCalls, name)
	return f.removeErr
}

type lifecycleContextFake struct {
	current     string
	currentErr  error
	useErr      map[string]error
	removeErr   error
	useCalls    []string
	removeCalls []string
}

func (f *lifecycleContextFake) Current() (string, error) {
	return f.current, f.currentErr
}

func (f *lifecycleContextFake) Use(_ context.Context, name string) error {
	f.useCalls = append(f.useCalls, name)
	if err := f.useErr[name]; err != nil {
		return err
	}
	f.current = name
	if name == "default" {
		f.current = ""
	}
	return nil
}

func (f *lifecycleContextFake) Remove(_ context.Context, name string) error {
	f.removeCalls = append(f.removeCalls, name)
	return f.removeErr
}

type lifecycleStateFake struct {
	env       registry.Env
	readErr   error
	writeErr  error
	readCount int
	writes    []registry.Env
}

func (f *lifecycleStateFake) Read(string) (registry.Env, error) {
	f.readCount++
	if f.readErr != nil {
		return registry.Env{}, f.readErr
	}
	return f.env, nil
}

func (f *lifecycleStateFake) Write(_ string, env registry.Env) error {
	if f.writeErr != nil {
		return f.writeErr
	}
	f.writes = append(f.writes, env)
	f.env = env
	return nil
}

type lifecycleWaiterFake struct {
	err   error
	calls int
}

func (f *lifecycleWaiterFake) WaitReady(context.Context, int, string) error {
	f.calls++
	return f.err
}

func activateOptions(env registry.Env) (RunOptions, *lifecycleHostFake, *lifecycleContextFake, *lifecycleStateFake, *lifecycleWaiterFake, *strings.Builder) {
	host := &lifecycleHostFake{state: dockerops.ContainerState{Exists: true}}
	ctxOps := &lifecycleContextFake{current: "", useErr: map[string]error{}}
	state := &lifecycleStateFake{env: env}
	waiter := &lifecycleWaiterFake{}
	var stderr strings.Builder
	return RunOptions{Stderr: &stderr, Host: host, Ctx: ctxOps, State: state, Waiter: waiter}, host, ctxOps, state, waiter, &stderr
}

func clearLifecycleEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"DOCKER_HOST", "DOCKER_CONTEXT", "DOCKER_TLS_VERIFY", "DOCKER_CERT_PATH"} {
		t.Setenv(name, "")
	}
}

func TestActivateSuccessStartsWaitsUsesAndWrites(t *testing.T) {
	clearLifecycleEnv(t)
	opts, host, ctxOps, state, waiter, _ := activateOptions(registry.Env{Status: "stopped", Port: 23999})

	if err := Activate(context.Background(), t.TempDir(), "demo", opts); err != nil {
		t.Fatalf("Activate failed: %v", err)
	}
	if got := strings.Join(host.startCalls, ","); got != "dcontext-demo" {
		t.Fatalf("unexpected start calls: %q", got)
	}
	if waiter.calls != 1 {
		t.Fatalf("WaitReady calls = %d, want 1", waiter.calls)
	}
	if got := strings.Join(ctxOps.useCalls, ","); got != "dcontext-demo" {
		t.Fatalf("unexpected context calls: %q", got)
	}
	if state.env.Status != "running" || state.env.PreviousContext != "default" {
		t.Fatalf("unexpected persisted env: %+v", state.env)
	}
}

func TestActivateAlreadyRunningAndCurrentIsNoOp(t *testing.T) {
	clearLifecycleEnv(t)
	opts, host, ctxOps, state, waiter, stderr := activateOptions(registry.Env{Status: "running", PreviousContext: "default"})
	host.state.Running = true
	ctxOps.current = "dcontext-demo"

	if err := Activate(context.Background(), t.TempDir(), "demo", opts); err != nil {
		t.Fatalf("Activate failed: %v", err)
	}
	if len(host.startCalls) != 0 || waiter.calls != 0 || len(ctxOps.useCalls) != 0 || len(state.writes) != 0 {
		t.Fatalf("already-active activate mutated resources: starts=%v waits=%d uses=%v writes=%d", host.startCalls, waiter.calls, ctxOps.useCalls, len(state.writes))
	}
	if !strings.Contains(stderr.String(), "already active") {
		t.Fatalf("missing no-op message: %q", stderr.String())
	}
}

func TestActivateRejectsRunningContainerWithStaleState(t *testing.T) {
	clearLifecycleEnv(t)
	opts, host, ctxOps, state, waiter, _ := activateOptions(registry.Env{Status: "stopped", Port: 23999})
	host.state.Running = true
	ctxOps.current = "dcontext-demo"

	err := Activate(context.Background(), t.TempDir(), "demo", opts)
	if err == nil || !strings.Contains(err.Error(), "inconsistent state") {
		t.Fatalf("expected inconsistent-state error, got %v", err)
	}
	if len(host.startCalls) != 0 || waiter.calls != 0 || len(ctxOps.useCalls) != 0 || len(state.writes) != 0 {
		t.Fatalf("stale-state activate mutated resources: starts=%v waits=%d uses=%v writes=%d", host.startCalls, waiter.calls, ctxOps.useCalls, len(state.writes))
	}
}

func TestActivate_FailAt(t *testing.T) {
	clearLifecycleEnv(t)
	tests := []struct {
		name  string
		setup func(*lifecycleHostFake, *lifecycleContextFake, *lifecycleWaiterFake, *lifecycleStateFake)
		check func(*testing.T, *lifecycleHostFake, *lifecycleContextFake, *lifecycleWaiterFake)
	}{
		{name: "start", setup: func(h *lifecycleHostFake, _ *lifecycleContextFake, _ *lifecycleWaiterFake, _ *lifecycleStateFake) {
			h.startErr = errors.New("start failed")
		}, check: func(t *testing.T, h *lifecycleHostFake, c *lifecycleContextFake, w *lifecycleWaiterFake) {
			t.Helper()
			if len(h.startCalls) != 1 || w.calls != 0 || len(c.useCalls) != 0 {
				t.Fatalf("unexpected calls after start failure: starts=%v waits=%d uses=%v", h.startCalls, w.calls, c.useCalls)
			}
		}},
		{name: "wait-ready", setup: func(_ *lifecycleHostFake, _ *lifecycleContextFake, w *lifecycleWaiterFake, _ *lifecycleStateFake) {
			w.err = errors.New("wait failed")
		}, check: func(t *testing.T, h *lifecycleHostFake, c *lifecycleContextFake, w *lifecycleWaiterFake) {
			t.Helper()
			if len(h.startCalls) != 1 || w.calls != 1 || len(c.useCalls) != 0 {
				t.Fatalf("unexpected calls after wait failure: starts=%v waits=%d uses=%v", h.startCalls, w.calls, c.useCalls)
			}
		}},
		{name: "context-use", setup: func(_ *lifecycleHostFake, c *lifecycleContextFake, _ *lifecycleWaiterFake, _ *lifecycleStateFake) {
			c.useErr["dcontext-demo"] = errors.New("use failed")
		}, check: func(t *testing.T, h *lifecycleHostFake, c *lifecycleContextFake, w *lifecycleWaiterFake) {
			t.Helper()
			if len(h.startCalls) != 1 || w.calls != 1 || len(c.useCalls) != 1 {
				t.Fatalf("unexpected calls after use failure: starts=%v waits=%d uses=%v", h.startCalls, w.calls, c.useCalls)
			}
		}},
		{name: "write-env", setup: func(_ *lifecycleHostFake, _ *lifecycleContextFake, _ *lifecycleWaiterFake, s *lifecycleStateFake) {
			s.writeErr = errors.New("write failed")
		}, check: func(t *testing.T, h *lifecycleHostFake, c *lifecycleContextFake, w *lifecycleWaiterFake) {
			t.Helper()
			if len(h.startCalls) != 1 || w.calls != 1 || len(c.useCalls) != 1 {
				t.Fatalf("unexpected calls after write failure: starts=%v waits=%d uses=%v", h.startCalls, w.calls, c.useCalls)
			}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts, host, ctxOps, state, waiter, _ := activateOptions(registry.Env{Status: "stopped", Port: 23999})
			tt.setup(host, ctxOps, waiter, state)
			if err := Activate(context.Background(), t.TempDir(), "demo", opts); err == nil {
				t.Fatal("expected Activate error")
			}
			if state.env.Status != "stopped" || len(state.writes) != 0 {
				t.Fatalf("env state changed on failed activate: %+v writes=%d", state.env, len(state.writes))
			}
			tt.check(t, host, ctxOps, waiter)
		})
	}
}

func TestActivateGuardRunsBeforeStateRead(t *testing.T) {
	t.Setenv("DOCKER_HOST", "unix:///tmp/secret.sock")
	opts, _, _, state, _, _ := activateOptions(registry.Env{Status: "stopped"})

	err := Activate(context.Background(), t.TempDir(), "demo", opts)
	if err == nil || !strings.Contains(err.Error(), "DOCKER_HOST") {
		t.Fatalf("expected DOCKER_HOST guard error, got %v", err)
	}
	if state.readCount != 0 {
		t.Fatalf("guard must run before state read, got %d reads", state.readCount)
	}
}
