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
	// perName overrides ContainerState per container name (multi-env tests);
	// nil keeps the single-state behavior of single-env tests.
	perName map[string]dockerops.ContainerState
}

func (f *lifecycleHostFake) ContainerState(_ context.Context, name string) (dockerops.ContainerState, error) {
	f.stateCalls = append(f.stateCalls, name)
	if f.perName != nil {
		if st, ok := f.perName[name]; ok {
			return st, f.stateErr
		}
	}
	// Bootstrap containers are absent unless a test names one in perName.
	if strings.HasSuffix(name, dockerops.ContainerBootstrapSuffix) {
		return dockerops.ContainerState{}, f.stateErr
	}
	return f.state, f.stateErr
}

func (f *lifecycleHostFake) StartContainer(_ context.Context, name string) error {
	f.startCalls = append(f.startCalls, name)
	if f.startErr == nil {
		f.state.Running = true
		if f.perName != nil {
			if st, ok := f.perName[name]; ok {
				st.Running = true
				f.perName[name] = st
			}
		}
	}
	return f.startErr
}

func (f *lifecycleHostFake) StopContainer(_ context.Context, name string, timeoutSec int) error {
	f.stopCalls = append(f.stopCalls, name)
	f.stopTimeout = append(f.stopTimeout, timeoutSec)
	if f.stopErr == nil {
		f.state.Running = false
		if f.perName != nil {
			if st, ok := f.perName[name]; ok {
				st.Running = false
				f.perName[name] = st
			}
		}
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
			if got := strings.Join(h.stopCalls, ","); got != "dcontext-demo" || h.state.Running {
				t.Fatalf("container started by a failed activate must be stopped again, stops=%q running=%v", got, h.state.Running)
			}
		}},
		{name: "context-use", setup: func(_ *lifecycleHostFake, c *lifecycleContextFake, _ *lifecycleWaiterFake, _ *lifecycleStateFake) {
			c.useErr["dcontext-demo"] = errors.New("use failed")
		}, check: func(t *testing.T, h *lifecycleHostFake, c *lifecycleContextFake, w *lifecycleWaiterFake) {
			t.Helper()
			// The attempted switch is undone: a failed `context use` may
			// still have switched.
			if len(h.startCalls) != 1 || w.calls != 1 || strings.Join(c.useCalls, ",") != "dcontext-demo,default" {
				t.Fatalf("unexpected calls after use failure: starts=%v waits=%d uses=%v", h.startCalls, w.calls, c.useCalls)
			}
			if got := strings.Join(h.stopCalls, ","); got != "dcontext-demo" || h.state.Running {
				t.Fatalf("container started by a failed activate must be stopped again, stops=%q running=%v", got, h.state.Running)
			}
		}},
		{name: "write-env", setup: func(_ *lifecycleHostFake, _ *lifecycleContextFake, _ *lifecycleWaiterFake, s *lifecycleStateFake) {
			s.writeErr = errors.New("write failed")
		}, check: func(t *testing.T, h *lifecycleHostFake, c *lifecycleContextFake, w *lifecycleWaiterFake) {
			t.Helper()
			// Regression: a failed env.json commit used to leave the
			// container running and the context switched beside a
			// "stopped" record.
			if len(h.startCalls) != 1 || w.calls != 1 || strings.Join(c.useCalls, ",") != "dcontext-demo,default" || c.current != "" {
				t.Fatalf("unexpected calls after write failure: starts=%v waits=%d uses=%v current=%q", h.startCalls, w.calls, c.useCalls, c.current)
			}
			if got := strings.Join(h.stopCalls, ","); got != "dcontext-demo" || h.state.Running {
				t.Fatalf("container started by a failed activate must be stopped again, stops=%q running=%v", got, h.state.Running)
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

// writeEnvFile materializes a real env.json under root (the registry scan in
// Activate reads real files; the state fake remains the Read/Write seam).
func writeEnvFile(t *testing.T, root, name string, env registry.Env) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := registry.WriteEnv(filepath.Join(dir, "env.json"), env); err != nil {
		t.Fatal(err)
	}
}

// TestActivateStopsConflictingPortEnv: activating a stopped env whose port is
// claimed by a RUNNING other env must auto-deactivate the rival first (host
// networking: one dind daemon per loopback port) — the switch scenario from
// the activate-env-switch-fail debug session. The rival container is stopped
// and its env.json persisted as stopped; the target then starts, waits and
// takes the context.
func TestActivateStopsConflictingPortEnv(t *testing.T) {
	clearLifecycleEnv(t)
	root := t.TempDir()
	demo := registry.Env{Name: "demo", Status: "stopped", Port: 23999}
	rival := registry.Env{Name: "rival", Status: "running", Port: 23999}
	writeEnvFile(t, root, "demo", demo)
	writeEnvFile(t, root, "rival", rival)

	opts, host, ctxOps, state, waiter, stderr := activateOptions(demo)
	host.perName = map[string]dockerops.ContainerState{
		"dcontext-demo":  {Exists: true, Running: false},
		"dcontext-rival": {Exists: true, Running: true},
	}
	ctxOps.current = "dcontext-rival"

	if err := Activate(context.Background(), root, "demo", opts); err != nil {
		t.Fatalf("Activate failed: %v", err)
	}
	if got := strings.Join(host.stopCalls, ","); got != "dcontext-rival" {
		t.Fatalf("stop calls = %q, want dcontext-rival", got)
	}
	if got := strings.Join(host.startCalls, ","); got != "dcontext-demo" {
		t.Fatalf("start calls = %q, want dcontext-demo", got)
	}
	if got := strings.Join(ctxOps.useCalls, ","); got != "dcontext-demo" {
		t.Fatalf("use calls = %q, want dcontext-demo", got)
	}
	if waiter.calls != 1 {
		t.Fatalf("WaitReady calls = %d, want 1", waiter.calls)
	}
	var rivalWrite *registry.Env
	for i := range state.writes {
		if state.writes[i].Name == "rival" {
			rivalWrite = &state.writes[i]
		}
	}
	if rivalWrite == nil || rivalWrite.Status != "stopped" {
		t.Fatalf("rival env not persisted stopped: %+v", state.writes)
	}
	if !strings.Contains(stderr.String(), "rival") || !strings.Contains(stderr.String(), "stopped") {
		t.Fatalf("missing rival stop message: %q", stderr.String())
	}
}

// TestActivateStopsDifferentPortCurrentEnv: activating an env while a
// different-port env is the CURRENT context is a true switch — the current
// env is auto-deactivated even though port uniqueness gives them different
// ports (the port-collision fix made same-port collision impossible, so the
// switch case must be context-driven).
func TestActivateStopsDifferentPortCurrentEnv(t *testing.T) {
	clearLifecycleEnv(t)
	root := t.TempDir()
	demo := registry.Env{Name: "demo", Status: "stopped", Port: 23999}
	other := registry.Env{Name: "other", Status: "running", Port: 24000}
	writeEnvFile(t, root, "demo", demo)
	writeEnvFile(t, root, "other", other)

	opts, host, ctxOps, state, waiter, stderr := activateOptions(demo)
	host.perName = map[string]dockerops.ContainerState{
		"dcontext-demo":  {Exists: true, Running: false},
		"dcontext-other": {Exists: true, Running: true},
	}
	ctxOps.current = "dcontext-other"

	if err := Activate(context.Background(), root, "demo", opts); err != nil {
		t.Fatalf("Activate failed: %v", err)
	}
	if got := strings.Join(host.stopCalls, ","); got != "dcontext-other" {
		t.Fatalf("stop calls = %q, want dcontext-other (current env)", got)
	}
	if got := strings.Join(host.startCalls, ","); got != "dcontext-demo" {
		t.Fatalf("start calls = %q, want dcontext-demo", got)
	}
	if got := strings.Join(ctxOps.useCalls, ","); got != "dcontext-demo" {
		t.Fatalf("use calls = %q, want dcontext-demo", got)
	}
	if waiter.calls != 1 {
		t.Fatalf("WaitReady calls = %d, want 1", waiter.calls)
	}
	var otherWrite *registry.Env
	for i := range state.writes {
		if state.writes[i].Name == "other" {
			otherWrite = &state.writes[i]
		}
	}
	if otherWrite == nil || otherWrite.Status != "stopped" {
		t.Fatalf("current env not persisted stopped: %+v", state.writes)
	}
	if !strings.Contains(stderr.String(), "context switch") {
		t.Fatalf("missing context-switch stop message: %q", stderr.String())
	}
}

// TestActivateLeavesIdleDifferentPortEnvRunning: an env running on a
// DIFFERENT port that is NOT the current context is never touched by
// activate (concurrent environments remain possible — only same-port rivals
// and the current-context env are auto-deactivated).
func TestActivateLeavesIdleDifferentPortEnvRunning(t *testing.T) {
	clearLifecycleEnv(t)
	root := t.TempDir()
	demo := registry.Env{Name: "demo", Status: "stopped", Port: 23999}
	other := registry.Env{Name: "other", Status: "running", Port: 24000}
	writeEnvFile(t, root, "demo", demo)
	writeEnvFile(t, root, "other", other)

	opts, host, ctxOps, state, waiter, _ := activateOptions(demo)
	host.perName = map[string]dockerops.ContainerState{
		"dcontext-demo":  {Exists: true, Running: false},
		"dcontext-other": {Exists: true, Running: true},
	}

	if err := Activate(context.Background(), root, "demo", opts); err != nil {
		t.Fatalf("Activate failed: %v", err)
	}
	if len(host.stopCalls) != 0 {
		t.Fatalf("idle different-port env was stopped: %v", host.stopCalls)
	}
	if got := strings.Join(host.startCalls, ","); got != "dcontext-demo" {
		t.Fatalf("start calls = %q, want dcontext-demo", got)
	}
	if got := strings.Join(ctxOps.useCalls, ","); got != "dcontext-demo" {
		t.Fatalf("use calls = %q, want dcontext-demo", got)
	}
	if waiter.calls != 1 {
		t.Fatalf("WaitReady calls = %d, want 1", waiter.calls)
	}
	for _, w := range state.writes {
		if w.Name == "other" {
			t.Fatalf("idle different-port env state was written: %+v", w)
		}
	}
}

// TestActivateStopConflictFailurePreservesTargetState: a rival stop failure
// aborts before the target container is started or the context is used.
func TestActivateStopConflictFailurePreservesTargetState(t *testing.T) {
	clearLifecycleEnv(t)
	root := t.TempDir()
	demo := registry.Env{Name: "demo", Status: "stopped", Port: 23999}
	rival := registry.Env{Name: "rival", Status: "running", Port: 23999}
	writeEnvFile(t, root, "demo", demo)
	writeEnvFile(t, root, "rival", rival)

	opts, host, ctxOps, state, waiter, _ := activateOptions(demo)
	host.perName = map[string]dockerops.ContainerState{
		"dcontext-demo":  {Exists: true, Running: false},
		"dcontext-rival": {Exists: true, Running: true},
	}
	host.stopErr = errors.New("stop failed")

	err := Activate(context.Background(), root, "demo", opts)
	if err == nil || !strings.Contains(err.Error(), "stop conflicting environment") {
		t.Fatalf("expected rival-stop error, got %v", err)
	}
	// The rival is put back (a failed stop may still have stopped it); the
	// target is never touched.
	if got := strings.Join(host.startCalls, ","); got != "dcontext-rival" || len(ctxOps.useCalls) != 0 {
		t.Fatalf("rival-stop failure mutated target: starts=%v uses=%v", host.startCalls, ctxOps.useCalls)
	}
	if waiter.calls != 1 {
		t.Fatalf("restarted rival must be waited for, waits=%d", waiter.calls)
	}
	for _, w := range state.writes {
		if w.Name != "rival" || w.Status != "running" {
			t.Fatalf("failed activate wrote %+v; only the rival's original record may be restored", w)
		}
	}
}

// Regression: a failure after a rival was stopped used to leave it stopped —
// the user's working environment gone and its context taken away. Rollback
// restarts it under its lock, restores its env.json and the context.
func TestActivateFailureRestartsStoppedRivalAndRestoresContext(t *testing.T) {
	clearLifecycleEnv(t)
	root := t.TempDir()
	demo := registry.Env{Name: "demo", Status: "stopped", Port: 23999}
	other := registry.Env{Name: "other", Status: "running", Port: 24000, PreviousContext: "desktop-linux"}
	writeEnvFile(t, root, "demo", demo)
	writeEnvFile(t, root, "other", other)

	opts, host, ctxOps, state, waiter, _ := activateOptions(demo)
	host.perName = map[string]dockerops.ContainerState{
		"dcontext-demo":  {Exists: true, Running: false},
		"dcontext-other": {Exists: true, Running: true},
	}
	ctxOps.current = "dcontext-other"
	var locks []string
	opts.LockEnv = func(name string) (func(), error) {
		locks = append(locks, name)
		return func() {}, nil
	}
	waiter.err = errors.New("wait failed")

	err := Activate(context.Background(), root, "demo", opts)
	if err == nil || !strings.Contains(err.Error(), "wait for environment 'demo'") {
		t.Fatalf("expected wait failure, got %v", err)
	}
	// The rival restart's own wait fails too here (shared fake): it must be
	// reported, never swallowed.
	if !strings.Contains(err.Error(), "restart conflicting environment 'other'") {
		t.Fatalf("rival restart failure not reported: %v", err)
	}
	if got := strings.Join(host.stopCalls, ","); got != "dcontext-other,dcontext-demo" {
		t.Fatalf("stop calls = %q", got)
	}
	if got := strings.Join(host.startCalls, ","); got != "dcontext-demo,dcontext-other" {
		t.Fatalf("start calls = %q", got)
	}
	if !host.perName["dcontext-other"].Running || host.perName["dcontext-demo"].Running {
		t.Fatalf("host not restored: %+v", host.perName)
	}
	if strings.Join(locks, ",") != "other,other" {
		t.Fatalf("rival stop and restart must both hold its lock: %v", locks)
	}
	if len(ctxOps.useCalls) != 0 || ctxOps.current != "dcontext-other" {
		t.Fatalf("context never switched, so it must stay: uses=%v current=%q", ctxOps.useCalls, ctxOps.current)
	}
	// Even with the rival's daemon slow to answer, its record matches the
	// running container again.
	if last := state.writes[len(state.writes)-1]; last.Name != "other" || last.Status != "running" {
		t.Fatalf("restarted rival left beside a stale record: %+v", state.writes)
	}

	// Clean wait on the rival: full restore, env.json back to running.
	host.stopCalls, host.startCalls, state.writes = nil, nil, nil
	host.perName["dcontext-other"] = dockerops.ContainerState{Exists: true, Running: true}
	// The shared state fake serves one record for every path: hand the
	// target's back before the second activation.
	state.env = demo
	waiter.err = nil
	ctxOps.useErr["dcontext-demo"] = errors.New("use failed")
	err = Activate(context.Background(), root, "demo", opts)
	if err == nil || strings.Contains(err.Error(), "restart conflicting") || strings.Contains(err.Error(), "restore context") {
		t.Fatalf("expected a clean rollback of the use failure, got %v", err)
	}
	if got := strings.Join(ctxOps.useCalls, ","); got != "dcontext-demo,dcontext-other" || ctxOps.current != "dcontext-other" {
		t.Fatalf("context not restored: uses=%q current=%q", got, ctxOps.current)
	}
	if !host.perName["dcontext-other"].Running || host.perName["dcontext-demo"].Running {
		t.Fatalf("host not restored: %+v", host.perName)
	}
	last := state.writes[len(state.writes)-1]
	if last.Name != "other" || last.Status != "running" || last.PreviousContext != "desktop-linux" {
		t.Fatalf("rival env.json not restored to its original record: %+v", state.writes)
	}
}

// TestActivatePortlessEnvStillSwitchesAwayFromCurrent covers the legacy
// record: an env.json written before automatic port allocation carries port 0.
//
// A zero port is not a port claim, so it must not "collide" with every other
// port-less environment — but it must not disable the context-switch class
// either. Skipping the rival scan entirely for a port-less target left the
// previously-current environment running while its context was taken away,
// which is exactly the split state activate exists to prevent.
func TestActivatePortlessEnvStillSwitchesAwayFromCurrent(t *testing.T) {
	clearLifecycleEnv(t)
	root := t.TempDir()
	legacy := registry.Env{Name: "legacy", Status: "stopped"} // no Port field
	other := registry.Env{Name: "other", Status: "running", Port: 24000}
	alsoPortless := registry.Env{Name: "bystander", Status: "running"} // also port 0
	writeEnvFile(t, root, "legacy", legacy)
	writeEnvFile(t, root, "other", other)
	writeEnvFile(t, root, "bystander", alsoPortless)

	opts, host, ctxOps, _, _, _ := activateOptions(legacy)
	host.perName = map[string]dockerops.ContainerState{
		"dcontext-legacy":    {Exists: true, Running: false},
		"dcontext-other":     {Exists: true, Running: true},
		"dcontext-bystander": {Exists: true, Running: true},
	}
	ctxOps.current = "dcontext-other"

	if err := Activate(context.Background(), root, "legacy", opts); err != nil {
		t.Fatalf("Activate failed: %v", err)
	}
	// The current context is stopped; the other port-less environment is NOT
	// a rival — port 0 never matches port 0.
	if got := strings.Join(host.stopCalls, ","); got != "dcontext-other" {
		t.Fatalf("stop calls = %q, want only dcontext-other", got)
	}
	if got := strings.Join(ctxOps.useCalls, ","); got != "dcontext-legacy" {
		t.Fatalf("use calls = %q, want dcontext-legacy", got)
	}
}

// A container that was already running is not this run's to stop.
func TestActivateUseFailureKeepsPreRunningContainer(t *testing.T) {
	clearLifecycleEnv(t)
	opts, host, ctxOps, _, _, _ := activateOptions(registry.Env{Status: "running", Port: 23999})
	host.state.Running = true
	ctxOps.useErr["dcontext-demo"] = errors.New("use failed")

	if err := Activate(context.Background(), t.TempDir(), "demo", opts); err == nil {
		t.Fatal("expected Activate error")
	}
	if len(host.stopCalls) != 0 {
		t.Fatalf("pre-running container must not be stopped, stops=%v", host.stopCalls)
	}
}

func TestRestoreTargetNeverPointsAtStoppedEnvironment(t *testing.T) {
	root := t.TempDir()
	writeEnvFile(t, root, "rival", registry.Env{Name: "rival", PreviousContext: "desktop-linux"})
	writeEnvFile(t, root, "chained", registry.Env{Name: "chained", PreviousContext: "dcontext-rival"})
	opts := RunOptions{State: stateAdapter{}}
	for current, want := range map[string]string{
		"":                 "default",
		"desktop-linux":    "desktop-linux",
		"dcontext-rival":   "desktop-linux",
		"dcontext-chained": "default",
		"dcontext-missing": "default",
		"dcontext-..":      "default",
	} {
		if got := restoreTarget(root, current, opts); got != want {
			t.Errorf("restoreTarget(%q) = %q, want %q", current, got, want)
		}
	}
}

// A rival busy with its own command must not be stopped underneath it.
func TestActivateBusyRivalAbortsBeforeMutation(t *testing.T) {
	clearLifecycleEnv(t)
	root := t.TempDir()
	demo := registry.Env{Name: "demo", Status: "stopped", Port: 23999}
	other := registry.Env{Name: "other", Status: "running", Port: 24000}
	writeEnvFile(t, root, "demo", demo)
	writeEnvFile(t, root, "other", other)

	opts, host, ctxOps, state, _, _ := activateOptions(demo)
	host.perName = map[string]dockerops.ContainerState{
		"dcontext-demo":  {Exists: true, Running: false},
		"dcontext-other": {Exists: true, Running: true},
	}
	ctxOps.current = "dcontext-other"
	var locked, unlocked []string
	opts.LockEnv = func(name string) (func(), error) {
		locked = append(locked, name)
		return nil, errors.New("environment 'other' is busy")
	}

	err := Activate(context.Background(), root, "demo", opts)
	if err == nil || !strings.Contains(err.Error(), "busy") {
		t.Fatalf("expected busy rival error, got %v", err)
	}
	if strings.Join(locked, ",") != "other" || len(unlocked) != 0 {
		t.Fatalf("lock calls = %v", locked)
	}
	if len(host.stopCalls) != 0 || len(host.startCalls) != 0 || len(ctxOps.useCalls) != 0 || len(state.writes) != 0 {
		t.Fatalf("busy rival must abort before mutation: stops=%v starts=%v uses=%v writes=%d", host.stopCalls, host.startCalls, ctxOps.useCalls, len(state.writes))
	}

	opts.LockEnv = func(name string) (func(), error) {
		return func() { unlocked = append(unlocked, name) }, nil
	}
	if err := Activate(context.Background(), root, "demo", opts); err != nil {
		t.Fatalf("Activate failed: %v", err)
	}
	if strings.Join(unlocked, ",") != "other" || strings.Join(host.stopCalls, ",") != "dcontext-other" {
		t.Fatalf("rival must be stopped under its lock: unlocked=%v stops=%v", unlocked, host.stopCalls)
	}
}

// A port-less legacy rival has no daemon port to wait on: restarting it on
// rollback must not report a spurious readiness failure.
func TestActivateRollbackRestartsPortlessRivalWithoutWaiting(t *testing.T) {
	clearLifecycleEnv(t)
	root := t.TempDir()
	demo := registry.Env{Name: "demo", Status: "stopped", Port: 23999}
	legacy := registry.Env{Name: "legacy", Status: "running"} // no Port field
	writeEnvFile(t, root, "demo", demo)
	writeEnvFile(t, root, "legacy", legacy)

	opts, host, ctxOps, state, waiter, _ := activateOptions(demo)
	host.perName = map[string]dockerops.ContainerState{
		"dcontext-demo":   {Exists: true, Running: false},
		"dcontext-legacy": {Exists: true, Running: true},
	}
	ctxOps.current = "dcontext-legacy"
	waiter.err = errors.New("wait failed")

	err := Activate(context.Background(), root, "demo", opts)
	if err == nil || strings.Contains(err.Error(), "restart conflicting") {
		t.Fatalf("want only the target's wait failure, got %v", err)
	}
	if waiter.calls != 1 {
		t.Fatalf("WaitReady calls = %d, want 1 (target only)", waiter.calls)
	}
	if !host.perName["dcontext-legacy"].Running {
		t.Fatal("port-less rival not restarted")
	}
	if last := state.writes[len(state.writes)-1]; last.Name != "legacy" || last.Status != "running" {
		t.Fatalf("port-less rival record not restored: %+v", state.writes)
	}
}
