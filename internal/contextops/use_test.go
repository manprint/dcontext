package contextops

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/docker/cli/cli-plugins/metadata"
)

func TestUseAcceptsDefaultContextRepresentation(t *testing.T) {
	configDir := t.TempDir()
	command := filepath.Join(t.TempDir(), "fake-docker")
	if err := os.WriteFile(command, []byte("#!/bin/sh\nprintf '{}' > \"$DOCKER_CONFIG/config.json\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DOCKER_CONFIG", configDir)
	t.Setenv(metadata.ReexecEnvvar, command)

	if err := Use(context.Background(), "default"); err != nil {
		t.Fatalf("default context should verify from empty currentContext: %v", err)
	}
}
