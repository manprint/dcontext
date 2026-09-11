package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"dcontext/internal/dockerops"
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

func TestMutationAdapterReleasesGlobalAfterPerEnvironmentAcquire(t *testing.T) {
	stateRoot := t.TempDir()
	held, err := acquireMutationLocks(stateRoot, "demo")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Unlock()

	other, err := acquireMutationLocks(stateRoot, "other")
	if err != nil {
		t.Fatalf("global reservation was retained during mutation: %v", err)
	}
	if err := other.Unlock(); err != nil {
		t.Fatal(err)
	}
}

func TestCreateMutationAdapterIndependentNamesAndBusyText(t *testing.T) {
	stateRoot := t.TempDir()
	held, err := acquireCreateMutationLocks(stateRoot, "env-a")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Unlock()

	other, err := acquireCreateMutationLocks(stateRoot, "env-b")
	if err != nil {
		t.Fatalf("independent create adapter rejected: %v", err)
	}
	if err := other.Unlock(); err != nil {
		t.Fatal(err)
	}

	_, err = acquireCreateMutationLocks(stateRoot, "env-a")
	if err == nil || err.Error() != "acquire mutation lock: environment 'env-a' is busy" {
		t.Fatalf("create adapter busy error = %v", err)
	}
}

func TestMutatingCommandsGuardBeforePathsOrHost(t *testing.T) {
	for _, command := range []struct {
		name string
		new  func() *cobra.Command
	}{
		{name: "create", new: newCreateCommand},
		{name: "activate", new: newActivateCommand},
		{name: "deactivate", new: newDeactivateCommand},
		{name: "remove", new: newRemoveCommand},
	} {
		t.Run(command.name, func(t *testing.T) {
			t.Setenv("DOCKER_HOST", "unix:///secret/socket")
			home := t.TempDir()
			t.Setenv("HOME", home)
			called := false
			original := newPinnedHost
			newPinnedHost = func() (*dockerops.Host, error) {
				called = true
				return nil, errors.New("host must not be constructed")
			}
			defer func() { newPinnedHost = original }()

			cmd := command.new()
			cmd.SetArgs([]string{"demo"})
			err := cmd.ExecuteContext(context.Background())
			if err == nil || !strings.Contains(err.Error(), "DOCKER_HOST") {
				t.Fatalf("guard error = %v, want DOCKER_HOST", err)
			}
			if strings.Contains(err.Error(), "secret/socket") {
				t.Fatalf("guard leaked override value: %v", err)
			}
			if called {
				t.Fatal("mutator constructed host before guard completed")
			}
			if _, err := os.Stat(filepath.Join(home, ".dcontext")); !os.IsNotExist(err) {
				t.Fatalf("guard created state root: %v", err)
			}
		})
	}
}

func TestMutatingCommandsFailAtBusyEnvironmentBeforeHostConstruction(t *testing.T) {
	clearMutationEnv(t)
	for _, command := range []struct {
		name string
		new  func() *cobra.Command
	}{
		{name: "create", new: newCreateCommand},
		{name: "activate", new: newActivateCommand},
		{name: "deactivate", new: newDeactivateCommand},
		{name: "remove", new: newRemoveCommand},
	} {
		t.Run(command.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			stateRoot := filepath.Join(home, ".dcontext")
			held, err := registry.AcquireMutationLocks(stateRoot, "demo")
			if err != nil {
				t.Fatal(err)
			}
			defer held.Unlock()

			called := false
			original := newPinnedHost
			newPinnedHost = func() (*dockerops.Host, error) {
				called = true
				return nil, errors.New("host must not be constructed")
			}
			defer func() { newPinnedHost = original }()

			cmd := command.new()
			args := []string{"demo"}
			if command.name == "remove" {
				args = append(args, "--force")
			}
			cmd.SetArgs(args)
			err = cmd.ExecuteContext(context.Background())
			want := "acquire mutation lock: environment 'demo' is busy"
			if err == nil || err.Error() != want {
				t.Fatalf("busy error = %v, want %q", err, want)
			}
			if called {
				t.Fatal("mutator constructed host before acquiring environment lock")
			}
			if _, err := os.Stat(filepath.Join(home, ".dcontext", "environments")); !os.IsNotExist(err) {
				t.Fatalf("busy mutator created environments root: %v", err)
			}
		})
	}
}

func TestListDoesNotAcquireMutationLock(t *testing.T) {
	clearMutationEnv(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	stateRoot := filepath.Join(home, ".dcontext")
	held, err := registry.AcquireMutationLocks(stateRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Unlock()

	cmd := newListCommand()
	cmd.SetArgs(nil)
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("list was blocked by mutation lock: %v", err)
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
	if output, runErr := cmd.CombinedOutput(); runErr != nil {
		t.Fatalf("remove helper failed: %v\n%s", runErr, output)
	}
	got, err := os.ReadFile(result)
	if err != nil {
		t.Fatalf("read remove helper result: %v", err)
	}
	// The helper reports how long the command itself took. Timing the whole
	// subprocess instead would measure test-binary startup, which under -race
	// alone exceeds the fail-fast budget and turns a real assertion into a
	// toolchain-dependent flake.
	elapsedText, message, found := strings.Cut(string(got), "\n")
	if !found {
		t.Fatalf("remove helper result is not '<elapsed-ns>\\n<error>': %q", got)
	}
	elapsedNS, convErr := strconv.ParseInt(elapsedText, 10, 64)
	if convErr != nil {
		t.Fatalf("remove helper elapsed %q: %v", elapsedText, convErr)
	}
	if elapsed := time.Duration(elapsedNS); elapsed > time.Second {
		t.Fatalf("busy remove waited %s, want fail-fast", elapsed)
	}
	if message != "acquire mutation lock: environment 'demo' is busy" {
		t.Fatalf("remove helper result = %q", message)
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
	started := time.Now()
	err := cmd.ExecuteContext(context.Background())
	elapsed := time.Since(started)
	if err == nil {
		err = errors.New("remove unexpectedly succeeded")
	}
	// "<elapsed-ns>\n<error message>": the parent asserts on the command's own
	// duration, not on process startup.
	payload := strconv.FormatInt(elapsed.Nanoseconds(), 10) + "\n" + err.Error()
	if writeErr := os.WriteFile(os.Getenv("DCTX_REMOVE_RESULT"), []byte(payload), 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
}

func TestCreateValidatesCustomImageBeforeHostConstruction(t *testing.T) {
	// CIM-10/D-56/D-57: --custom-image is validated (cheap, no daemon) BEFORE
	// ValidateName, locks, and host construction — an unknown name must fail
	// with the choices-listing error and never build the pinned host.
	clearMutationEnv(t)
	home := t.TempDir()
	t.Setenv("HOME", home)

	called := false
	original := newPinnedHost
	newPinnedHost = func() (*dockerops.Host, error) {
		called = true
		return nil, errors.New("host must not be constructed")
	}
	defer func() { newPinnedHost = original }()

	cmd := newCreateCommand()
	cmd.SetArgs([]string{"--custom-image", "bogus", "demo"})
	err := cmd.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "invalid custom image") {
		t.Fatalf("validation error = %v, want 'invalid custom image'", err)
	}
	if called {
		t.Fatal("custom-image validation must precede host construction (D-56)")
	}
	if _, err := os.Stat(filepath.Join(home, ".dcontext", "environments")); !os.IsNotExist(err) {
		t.Fatalf("validation created environments root: %v", err)
	}
}

func clearMutationEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"DOCKER_HOST", "DOCKER_CONTEXT", "DOCKER_TLS_VERIFY", "DOCKER_CERT_PATH"} {
		t.Setenv(name, "")
	}
}

func TestCreateCustomImageErrorWinsOverNameError(t *testing.T) {
	// D-57/IN-02: when BOTH --custom-image and the env name are invalid, the
	// custom-image error must surface (validation order custom-image first).
	// Guards against a future swap that passes a both-invalid case.
	clearMutationEnv(t)
	home := t.TempDir()
	t.Setenv("HOME", home)

	cmd := newCreateCommand()
	cmd.SetArgs([]string{"--custom-image", "bogus", "UPPER_invalid"})
	err := cmd.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "invalid custom image") {
		t.Fatalf("both-invalid: got %v, want custom-image error (D-57 ordering)", err)
	}
}
