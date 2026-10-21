package lifecycle

import (
	"context"
	"errors"
	"strings"
	"testing"

	"dcontext/internal/dockerops"
	"dcontext/internal/registry"
)

func TestDeactivateRestoresPreviousContextStopsAndWrites(t *testing.T) {
	clearLifecycleEnv(t)
	opts, host, ctxOps, state, _, stderr := activateOptions(registry.Env{Status: "running", PreviousContext: "work"})
	host.state = dockerops.ContainerState{Exists: true, Running: true}
	ctxOps.current = "dcontext-demo"

	if err := Deactivate(context.Background(), t.TempDir(), "demo", opts); err != nil {
		t.Fatalf("Deactivate failed: %v", err)
	}
	if got := strings.Join(ctxOps.useCalls, ","); got != "work" {
		t.Fatalf("must restore previous context, got %q", got)
	}
	if got := strings.Join(host.stopCalls, ","); got != "dcontext-demo" || len(host.stopTimeout) != 1 || host.stopTimeout[0] != 10 {
		t.Fatalf("unexpected stop calls: names=%v timeouts=%v", host.stopCalls, host.stopTimeout)
	}
	if state.env.Status != "stopped" || !strings.Contains(stderr.String(), "deactivated") {
		t.Fatalf("unexpected deactivate result: env=%+v stderr=%q", state.env, stderr.String())
	}
}

func TestDeactivateWarnsOnManualContextSwitch(t *testing.T) {
	clearLifecycleEnv(t)
	opts, _, ctxOps, _, _, stderr := activateOptions(registry.Env{Status: "running", PreviousContext: "work"})
	ctxOps.current = "other"

	if err := Deactivate(context.Background(), t.TempDir(), "demo", opts); err != nil {
		t.Fatalf("Deactivate failed: %v", err)
	}
	if !strings.Contains(stderr.String(), "manually changed") {
		t.Fatalf("missing manual-switch warning: %q", stderr.String())
	}
}

func TestDeactivateMissingPreviousContextWarnsAndFallsBack(t *testing.T) {
	clearLifecycleEnv(t)
	opts, _, ctxOps, state, _, stderr := activateOptions(registry.Env{Status: "running", PreviousContext: "gone"})
	ctxOps.useErr["gone"] = errors.New("context not found")

	if err := Deactivate(context.Background(), t.TempDir(), "demo", opts); err != nil {
		t.Fatalf("Deactivate fallback failed: %v", err)
	}
	if got := strings.Join(ctxOps.useCalls, ","); got != "gone,default" {
		t.Fatalf("unexpected restore calls: %q", got)
	}
	if !strings.Contains(stderr.String(), "falling back to default") || state.env.Status != "stopped" {
		t.Fatalf("missing fallback/status result: stderr=%q env=%+v", stderr.String(), state.env)
	}
}

func TestDeactivateStopFailurePreservesState(t *testing.T) {
	clearLifecycleEnv(t)
	opts, host, ctxOps, state, _, _ := activateOptions(registry.Env{Status: "running", PreviousContext: "work"})
	host.state = dockerops.ContainerState{Exists: true, Running: true}
	host.stopErr = errors.New("stop failed")
	ctxOps.current = "dcontext-demo"

	if err := Deactivate(context.Background(), t.TempDir(), "demo", opts); err == nil {
		t.Fatal("expected stop failure")
	}
	if state.env.Status != "running" || len(state.writes) != 0 {
		t.Fatalf("state mutated after stop failure: env=%+v writes=%d", state.env, len(state.writes))
	}
}

func TestDeactivateExitedOrMissingContainerIsNoOp(t *testing.T) {
	for _, tc := range []struct {
		name   string
		exists bool
	}{
		{name: "exited", exists: true},
		{name: "missing", exists: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearLifecycleEnv(t)
			opts, host, ctxOps, state, _, _ := activateOptions(registry.Env{Status: "running", PreviousContext: "work"})
			host.state = dockerops.ContainerState{Exists: tc.exists, Running: false}
			ctxOps.current = "dcontext-demo"
			if err := Deactivate(context.Background(), t.TempDir(), "demo", opts); err != nil {
				t.Fatalf("Deactivate failed: %v", err)
			}
			wantStops := 0
			if tc.exists {
				wantStops = 1
			}
			if len(host.stopCalls) != wantStops || state.env.Status != "stopped" {
				t.Fatalf("unexpected stop/status: calls=%v env=%+v", host.stopCalls, state.env)
			}
		})
	}
}

func TestDeactivateGuardRunsBeforeStateRead(t *testing.T) {
	t.Setenv("DOCKER_CONTEXT", "override")
	opts, _, _, state, _, _ := activateOptions(registry.Env{Status: "running"})

	err := Deactivate(context.Background(), t.TempDir(), "demo", opts)
	if err == nil || !strings.Contains(err.Error(), "DOCKER_CONTEXT") {
		t.Fatalf("expected DOCKER_CONTEXT guard error, got %v", err)
	}
	if state.readCount != 0 {
		t.Fatalf("guard must run before state read, got %d reads", state.readCount)
	}
}

func TestDeactivateSkipsRestoreToStoppedEnvironmentContext(t *testing.T) {
	clearLifecycleEnv(t)
	opts, host, ctxOps, state, _, stderr := activateOptions(registry.Env{Status: "running", PreviousContext: "dcontext-rival"})
	host.perName = map[string]dockerops.ContainerState{
		"dcontext-demo":  {Exists: true, Running: true},
		"dcontext-rival": {Exists: true, Running: false},
	}
	ctxOps.current = "dcontext-demo"

	if err := Deactivate(context.Background(), t.TempDir(), "demo", opts); err != nil {
		t.Fatalf("Deactivate failed: %v", err)
	}
	if got := strings.Join(ctxOps.useCalls, ","); got != "default" {
		t.Fatalf("must restore default instead of a stopped env context, uses=%q", got)
	}
	if state.env.Status != "stopped" || !strings.Contains(stderr.String(), "no running daemon") {
		t.Fatalf("unexpected state/output: %+v %q", state.env, stderr.String())
	}
}
