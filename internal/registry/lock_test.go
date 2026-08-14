package registry

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gofrs/flock"
)

func TestAcquireMutationLocksCreatesExactParentsAndModes(t *testing.T) {
	stateRoot := filepath.Join(t.TempDir(), "state")
	locks, err := AcquireMutationLocks(stateRoot, "zeta", "alpha", "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if err := locks.Unlock(); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{stateRoot, filepath.Join(stateRoot, "locks")} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != 0o700 {
			t.Fatalf("%s mode = %o, want 700", path, got)
		}
	}
	for _, name := range []string{".lock", "locks/alpha.lock", "locks/zeta.lock"} {
		info, err := os.Stat(filepath.Join(stateRoot, name))
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Fatalf("%s mode = %o, want 600", name, got)
		}
	}
	if _, err := os.Stat(filepath.Join(stateRoot, "environments")); !os.IsNotExist(err) {
		t.Fatalf("lock setup created environments root: %v", err)
	}
}

func TestAcquireMutationLocksRepairsExistingLockFileMode(t *testing.T) {
	stateRoot := t.TempDir()
	if err := ensureStateRoot(stateRoot); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateRoot, ".lock"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	locks, err := AcquireMutationLocks(stateRoot, "demo")
	if err != nil {
		t.Fatal(err)
	}
	defer locks.Unlock()
	info, err := os.Stat(filepath.Join(stateRoot, ".lock"))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("existing global lock mode = %o, want 600", got)
	}
}

func TestAcquireMutationLocksRejectsBusyEnvironmentAndCleansPartialLocks(t *testing.T) {
	stateRoot := t.TempDir()
	held, err := AcquireMutationLocks(stateRoot, "zeta")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Unlock()

	_, err = AcquireMutationLocks(stateRoot, "zeta", "alpha")
	if err == nil || err.Error() != "environment 'zeta' is busy" {
		t.Fatalf("busy error = %v, want exact environment error", err)
	}

	// alpha sorts before zeta and was acquired before contention; it must be
	// available immediately after the failed partial acquisition.
	probe, err := AcquireMutationLocks(stateRoot, "alpha")
	if err != nil {
		t.Fatalf("partial acquisition leaked alpha lock: %v", err)
	}
	if err := probe.Unlock(); err != nil {
		t.Fatal(err)
	}
}

func TestAcquireMutationLocksUsesLexicalOrder(t *testing.T) {
	stateRoot := t.TempDir()
	a, err := AcquireMutationLocks(stateRoot, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Unlock()
	b, err := AcquireMutationLocks(stateRoot, "beta")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Unlock()

	_, err = AcquireMutationLocks(stateRoot, "beta", "alpha")
	if err == nil || err.Error() != "environment 'alpha' is busy" {
		t.Fatalf("acquisition error = %v, want lexical first lock alpha", err)
	}
}

func TestAcquireMutationLocksGlobalBusyIsStable(t *testing.T) {
	stateRoot := t.TempDir()
	if err := ensureStateRoot(stateRoot); err != nil {
		t.Fatal(err)
	}
	held := flock.New(filepath.Join(stateRoot, ".lock"), flock.SetPermissions(0o600))
	if err := held.Lock(); err != nil {
		t.Fatal(err)
	}
	defer held.Unlock()

	if _, err := AcquireMutationLocks(stateRoot, "demo"); !errors.Is(err, ErrRegistryBusy) || err.Error() != "registry is busy" {
		t.Fatalf("global busy error = %v, want registry is busy", err)
	}
}

func TestAcquireMutationLocksSubprocessReleasesGlobalBeforeEnvironmentLock(t *testing.T) {
	stateRoot := filepath.Join(t.TempDir(), "state")
	ready := filepath.Join(t.TempDir(), "ready")
	release := filepath.Join(t.TempDir(), "release")

	cmd := exec.Command(os.Args[0], "-test.run=TestLockSubprocessHelper$", "-test.v")
	cmd.Env = append(os.Environ(),
		"DCTX_LOCK_HELPER=hold",
		"DCTX_LOCK_STATE="+stateRoot,
		"DCTX_LOCK_READY="+ready,
		"DCTX_LOCK_RELEASE="+release,
	)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = os.WriteFile(release, nil, 0o600)
		_ = cmd.Wait()
	}()

	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("lock helper did not become ready")
		}
		time.Sleep(10 * time.Millisecond)
	}

	other, err := AcquireMutationLocks(stateRoot, "other")
	if err != nil {
		t.Fatalf("global reservation remained held: %v", err)
	}
	if err := other.Unlock(); err != nil {
		t.Fatal(err)
	}

	started := time.Now()
	_, err = AcquireMutationLocks(stateRoot, "demo")
	if err == nil || err.Error() != "environment 'demo' is busy" {
		t.Fatalf("same-name contention error = %v", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("same-name contention waited %s, want fail-fast", elapsed)
	}
}

func TestLockSubprocessHelper(t *testing.T) {
	if os.Getenv("DCTX_LOCK_HELPER") != "hold" {
		return
	}
	locks, err := AcquireMutationLocks(os.Getenv("DCTX_LOCK_STATE"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	defer locks.Unlock()
	if err := os.WriteFile(os.Getenv("DCTX_LOCK_READY"), []byte("ready"), 0o600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(os.Getenv("DCTX_LOCK_RELEASE")); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("parent did not release helper")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestAcquireMutationLocksRejectsPathTraversal(t *testing.T) {
	_, err := AcquireMutationLocks(t.TempDir(), "../escape")
	if err == nil || !strings.Contains(err.Error(), "invalid environment lock name") {
		t.Fatalf("path traversal error = %v", err)
	}
}

func TestReservePortUsesDistinctLocksAndReleases(t *testing.T) {
	stateRoot := t.TempDir()
	first, releaseFirst, err := ReservePort(stateRoot)
	if err != nil {
		t.Fatal(err)
	}
	second, releaseSecond, err := ReservePort(stateRoot)
	if err != nil {
		releaseFirst()
		t.Fatal(err)
	}
	if first == second {
		releaseFirst()
		releaseSecond()
		t.Fatalf("concurrent reservations reused port %d", first)
	}
	releaseFirst()
	releaseSecond()

	third, releaseThird, err := ReservePort(stateRoot)
	if err != nil {
		t.Fatal(err)
	}
	if third != first {
		t.Logf("released port %d was not first reusable candidate; reserved %d", first, third)
	}
	releaseThird()
}
