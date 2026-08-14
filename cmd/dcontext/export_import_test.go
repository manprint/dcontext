package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"dcontext/internal/dockerops"
)

func TestExportAndImportCommandsHaveExactArgumentsAndForceFlag(t *testing.T) {
	if err := newExportCommand().ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "accepts 1 arg") {
		t.Fatalf("export missing-argument error = %v", err)
	}
	// Import now accepts 0 args (stdin) or 1 arg (file); 2+ args rejected
	if err := newImportCommand().ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "stdin is a terminal") {
		t.Fatalf("import stdin-stdin error = %v", err)
	}
	cmd := newImportCommand()
	flag := cmd.Flags().Lookup("force")
	if flag == nil || flag.Shorthand != "f" {
		t.Fatalf("import force flag not wired: %#v", flag)
	}
	export := newExportCommand()
	stdout := export.Flags().Lookup("stdout")
	if stdout == nil || stdout.DefValue != "false" || stdout.Usage != "write archive to stdout for piping" {
		t.Fatalf("export stdout flag not wired correctly: %#v", stdout)
	}
}

func TestExportImportCommandsGuardWithoutLeakingOverrideValues(t *testing.T) {
	t.Setenv("DOCKER_HOST", "unix:///tmp/private.sock")
	t.Setenv("HOME", t.TempDir())
	for _, command := range []struct {
		name string
		new  func() *cobra.Command
		args []string
	}{
		{name: "export", new: newExportCommand, args: []string{"demo"}},
		{name: "import", new: newImportCommand, args: []string{"archive.tar.zst"}},
	} {
		t.Run(command.name, func(t *testing.T) {
			cmd := command.new()
			cmd.SetArgs(command.args)
			err := cmd.ExecuteContext(context.Background())
			if err == nil || !strings.Contains(err.Error(), "DOCKER_HOST") {
				t.Fatalf("guard error = %v", err)
			}
			if strings.Contains(err.Error(), "private.sock") {
				t.Fatalf("guard leaked override value: %v", err)
			}
		})
	}
}

func TestImportCommandRejectsDirectoriesBeforeHostConstruction(t *testing.T) {
	clearMutationEnv(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := t.TempDir()
	called := false
	old := newPinnedHost
	newPinnedHost = func() (*dockerops.Host, error) {
		called = true
		return nil, errors.New("host must not be constructed")
	}
	defer func() { newPinnedHost = old }()
	cmd := newImportCommand()
	cmd.SetArgs([]string{dir})
	err := cmd.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("directory import error = %v", err)
	}
	if called {
		t.Fatalf("invalid import touched mutation path: host=%t", called)
	}
	if _, statErr := os.Stat(filepath.Join(home, ".dcontext")); !os.IsNotExist(statErr) {
		t.Fatalf("invalid import created state root: %v", statErr)
	}
}

func TestExportImportCommandsRegisterOnRoot(t *testing.T) {
	root := newRootCmd()
	for _, name := range []string{"export", "import"} {
		if _, _, err := root.Find([]string{name}); err != nil {
			t.Fatalf("root missing %s: %v", name, err)
		}
	}
}

func TestImportCommandAcceptsZeroOrOneArgs(t *testing.T) {
	// 0 args: enters stdin path (hits TTY check on terminal, not an arg-count error)
	cmd := newImportCommand()
	cmd.SetArgs([]string{})
	err := cmd.ExecuteContext(context.Background())
	if err == nil || strings.Contains(err.Error(), "expected 0 or 1") {
		t.Fatalf("0 args should not produce arg-count error, got: %v", err)
	}
	// 1 arg: enters file path (fails at os.Open for non-existent file, not arg-count)
	cmd = newImportCommand()
	cmd.SetArgs([]string{"archive.tar.zst"})
	err = cmd.ExecuteContext(context.Background())
	if err == nil || strings.Contains(err.Error(), "expected 0 or 1") {
		t.Fatalf("1 arg should not produce arg-count error, got: %v", err)
	}
}

func TestImportCommandRejectsTwoArgs(t *testing.T) {
	cmd := newImportCommand()
	cmd.SetArgs([]string{"a", "b"})
	err := cmd.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "expected 0 or 1 arguments") {
		t.Fatalf("expected 2-arg error, got: %v", err)
	}
}

func TestImportCommandNameFlagExists(t *testing.T) {
	cmd := newImportCommand()
	flag := cmd.Flags().Lookup("name")
	if flag == nil {
		t.Fatal("--name flag not registered")
	}
	if flag.Usage != "override environment name on import" {
		t.Fatalf("--name usage = %q, want %q", flag.Usage, "override environment name on import")
	}
}
