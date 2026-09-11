package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dcontext/internal/archive"
	"dcontext/internal/dockerops"
	"dcontext/internal/registry"
)

// writeImportArchive packs a minimal valid environment tree named root and
// returns the archive path. Pack is pure Go — no daemon, no helper container.
func writeImportArchive(t *testing.T, root string) string {
	t.Helper()
	source := t.TempDir()
	env := registry.Env{SchemaVersion: registry.EnvSchemaVersion, Name: root, Version: "29.7.2", Status: "stopped", Port: 2375}
	if err := registry.WriteEnv(filepath.Join(source, "env.json"), env); err != nil {
		t.Fatal(err)
	}
	identity, err := archive.CaptureSourceIdentity(source)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), root+".tar.zst")
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := archive.Pack(source, root, identity, out); err != nil {
		_ = out.Close()
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestImportLocksTheOverriddenTargetName pins the lock target for --name.
//
// The mutation lock has to cover the environment import actually writes. With
// --name, that is the override, NOT the archive's own root name: locking the
// root name would let `import --name demo` and any other mutation of 'demo'
// run concurrently against the same directory, context, and container.
func TestImportLocksTheOverriddenTargetName(t *testing.T) {
	clearMutationEnv(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	stateRoot := filepath.Join(home, ".dcontext")

	// Busy: the OVERRIDE name. The archive root name is deliberately free.
	held, err := registry.AcquireMutationLocks(stateRoot, "renamed")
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

	cmd := newImportCommand()
	cmd.SetArgs([]string{"--name", "renamed", writeImportArchive(t, "packaged")})
	err = cmd.ExecuteContext(context.Background())
	want := "acquire mutation lock: environment 'renamed' is busy"
	if err == nil || err.Error() != want {
		t.Fatalf("busy error = %v, want %q", err, want)
	}
	if called {
		t.Fatal("import constructed the host before acquiring the target environment lock")
	}
}

// TestImportIgnoresArchiveRootLockWhenRenamed is the mirror image: a lock on
// the archive's own root name must NOT block an import that writes elsewhere,
// otherwise --name would serialize against an unrelated environment.
func TestImportIgnoresArchiveRootLockWhenRenamed(t *testing.T) {
	clearMutationEnv(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	stateRoot := filepath.Join(home, ".dcontext")

	held, err := registry.AcquireMutationLocks(stateRoot, "packaged")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Unlock()

	// The host is the first thing import reaches once the lock is taken, so a
	// sentinel failure here proves the lock phase was passed.
	original := newPinnedHost
	newPinnedHost = func() (*dockerops.Host, error) { return nil, errors.New("host sentinel") }
	defer func() { newPinnedHost = original }()

	cmd := newImportCommand()
	cmd.SetArgs([]string{"--name", "renamed", writeImportArchive(t, "packaged")})
	err = cmd.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "host sentinel") {
		t.Fatalf("error = %v, want the post-lock host sentinel", err)
	}
}
