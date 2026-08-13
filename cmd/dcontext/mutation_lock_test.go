package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"dcontext/internal/registry"
)

func TestMutationRootsDoNotCreateEnvironmentRoot(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	stateRoot, environmentsRoot, err := mutationRoots()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := stateRoot, filepath.Join(home, ".dcontext"); got != want {
		t.Fatalf("state root = %q, want %q", got, want)
	}
	if got, want := environmentsRoot, filepath.Join(stateRoot, "environments"); got != want {
		t.Fatalf("environment root = %q, want %q", got, want)
	}
	if _, err := os.Stat(environmentsRoot); !os.IsNotExist(err) {
		t.Fatalf("mutationRoots changed environments root: %v", err)
	}
}

func TestAcquireMutationLocksAdapterPreservesBusyText(t *testing.T) {
	stateRoot := t.TempDir()
	held, err := registry.AcquireMutationLocks(stateRoot, "demo")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Unlock()

	_, err = acquireMutationLocks(stateRoot, "demo")
	if err == nil || err.Error() != "acquire mutation lock: environment 'demo' is busy" {
		t.Fatalf("adapter busy error = %v", err)
	}
}

func TestRemoveBusyLockFailsBeforeHostConstruction(t *testing.T) {
	clearMutationEnv(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	stateRoot := filepath.Join(home, ".dcontext")
	held, err := registry.AcquireMutationLocks(stateRoot, "demo")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Unlock()

	result := filepath.Join(t.TempDir(), "result")
	cmd := exec.Command(os.Args[0], "-test.run=TestRemoveBusyLockSubprocessHelper$", "-test.v")
	cmd.Env = append(os.Environ(),
		"DCTX_REMOVE_HELPER=1",
		"DCTX_REMOVE_HOME="+home,
		"DCTX_REMOVE_RESULT="+result,
	)
	started := time.Now()
	if output, runErr := cmd.CombinedOutput(); runErr != nil {
		t.Fatalf("remove helper failed: %v\n%s", runErr, output)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("busy remove waited %s, want fail-fast", elapsed)
	}
	if got, err := os.ReadFile(result); err != nil || string(got) != "acquire mutation lock: environment 'demo' is busy" {
		t.Fatalf("remove helper result = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".dcontext", "environments")); !os.IsNotExist(err) {
		t.Fatalf("busy remove created environments root: %v", err)
	}
}

func TestRemoveBusyLockSubprocessHelper(t *testing.T) {
	if os.Getenv("DCTX_REMOVE_HELPER") != "1" {
		return
	}
	t.Setenv("HOME", os.Getenv("DCTX_REMOVE_HOME"))
	cmd := newRemoveCommand()
	cmd.SetArgs([]string{"demo", "--force"})
	err := cmd.ExecuteContext(context.Background())
	if err == nil {
		err = errors.New("remove unexpectedly succeeded")
	}
	if writeErr := os.WriteFile(os.Getenv("DCTX_REMOVE_RESULT"), []byte(err.Error()), 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
}

func clearMutationEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"DOCKER_HOST", "DOCKER_CONTEXT", "DOCKER_TLS_VERIFY", "DOCKER_CERT_PATH"} {
		t.Setenv(name, "")
	}
}
