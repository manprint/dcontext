package contextops

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/docker/cli/cli-plugins/metadata"
	"github.com/docker/cli/cli/config"
)

// pinConfigDir points both the environment and the process-wide config dir
// (cached by config.Dir) at dir, so no fake CLI can touch the real ~/.docker.
// It deliberately does not restore the previous dir: that could be the real
// ~/.docker, and a later test that forgot to pin would then write into it.
func pinConfigDir(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("DOCKER_CONFIG", dir)
	config.SetDir(dir)
}

func TestUseAcceptsDefaultContextRepresentation(t *testing.T) {
	configDir := t.TempDir()
	command := filepath.Join(t.TempDir(), "fake-docker")
	if err := os.WriteFile(command, []byte("#!/bin/sh\nprintf '{}' > \"$DOCKER_CONFIG/config.json\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	pinConfigDir(t, configDir)
	t.Setenv(metadata.ReexecEnvvar, command)

	if err := Use(context.Background(), "default"); err != nil {
		t.Fatalf("default context should verify from empty currentContext: %v", err)
	}
}

// A global --config reaches the plugin as config.SetDir, not as environment;
// the re-exec'd CLI must still use that store.
func TestReexecPinsChildToPluginConfigDir(t *testing.T) {
	pluginDir := t.TempDir()
	pinConfigDir(t, pluginDir)
	t.Setenv("DOCKER_CONFIG", t.TempDir())
	command := filepath.Join(t.TempDir(), "fake-docker")
	if err := os.WriteFile(command, []byte("#!/bin/sh\nprintf '%s' \"$DOCKER_CONFIG\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(metadata.ReexecEnvvar, command)

	out, err := reexec(context.Background(), "context", "ls")
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != pluginDir {
		t.Fatalf("child DOCKER_CONFIG = %q, want %q", out, pluginDir)
	}
}

func TestReexecErrorCarriesStderrAndExitError(t *testing.T) {
	pinConfigDir(t, t.TempDir())
	command := filepath.Join(t.TempDir(), "fake-docker")
	if err := os.WriteFile(command, []byte("#!/bin/sh\necho 'context \"x\" does not exist' >&2\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(metadata.ReexecEnvvar, command)

	_, err := reexec(context.Background(), "context", "use", "x")
	if err == nil || !strings.Contains(err.Error(), `context "x" does not exist`) {
		t.Fatalf("error must carry child stderr, got %v", err)
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("error must wrap *exec.ExitError, got %T", err)
	}
	if err := Remove(context.Background(), "x"); err != nil {
		t.Fatalf("missing context removal must stay idempotent: %v", err)
	}
}
