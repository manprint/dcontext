package registry

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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

func TestCreateMutationLocksIndependentNames(t *testing.T) {
	stateRoot := filepath.Join(t.TempDir(), "state")
	ready := filepath.Join(t.TempDir(), "ready")
	release := filepath.Join(t.TempDir(), "release")

	cmd := exec.Command(os.Args[0], "-test.run=TestLockSubprocessHelper$", "-test.v")
	cmd.Env = append(os.Environ(),
		"DCTX_LOCK_HELPER=create-hold",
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
	waitForLockMarker(t, ready)

	other, err := AcquireCreateMutationLocks(stateRoot, "env-b")
	if err != nil {
		t.Fatalf("independent create was rejected: %v", err)
	}
	if err := other.Unlock(); err != nil {
		t.Fatal(err)
	}

	started := time.Now()
	_, err = AcquireCreateMutationLocks(stateRoot, "env-a")
	if err == nil || err.Error() != "environment 'env-a' is busy" {
		t.Fatalf("same-name contention error = %v, want exact environment error", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("same-name contention waited %s, want fail-fast", elapsed)
	}
}

func TestCreateMutationLocksAbsentRootCreatesNoEnvironmentRoot(t *testing.T) {
	stateRoot := filepath.Join(t.TempDir(), "state")
	locks, err := AcquireCreateMutationLocks(stateRoot, "absent-root")
	if err != nil {
		t.Fatal(err)
	}
	if err := locks.Unlock(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(stateRoot, "environments")); !os.IsNotExist(err) {
		t.Fatalf("create lock setup created environments root: %v", err)
	}
}

func TestLockSubprocessHelper(t *testing.T) {
	helper := os.Getenv("DCTX_LOCK_HELPER")
	if helper == "" {
		return
	}
	name := "demo"
	acquire := AcquireMutationLocks
	if helper == "create-hold" {
		name = "env-a"
		acquire = func(stateRoot string, names ...string) (*MutationLocks, error) {
			if len(names) != 1 {
				return nil, errors.New("create helper requires one name")
			}
			return AcquireCreateMutationLocks(stateRoot, names[0])
		}
	} else if helper != "hold" {
		t.Fatal("unknown lock helper mode")
	}
	locks, err := acquire(os.Getenv("DCTX_LOCK_STATE"), name)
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

func waitForLockMarker(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("lock helper did not become ready")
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

func TestReservePortAcrossProcesses(t *testing.T) {
	stateRoot := filepath.Join(t.TempDir(), "state")
	ready := filepath.Join(t.TempDir(), "ready")
	release := filepath.Join(t.TempDir(), "release")
	portPath := filepath.Join(t.TempDir(), "port")

	cmd := exec.Command(os.Args[0], "-test.run=TestPortReservationSubprocessHelper$", "-test.v")
	cmd.Env = append(os.Environ(),
		"DCTX_PORT_HELPER=hold",
		"DCTX_PORT_STATE="+stateRoot,
		"DCTX_PORT_READY="+ready,
		"DCTX_PORT_RELEASE="+release,
		"DCTX_PORT_RESULT="+portPath,
	)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = os.WriteFile(release, nil, 0o600)
		_ = cmd.Wait()
	}()
	waitForLockMarker(t, ready)

	childPortBytes, err := os.ReadFile(portPath)
	if err != nil {
		t.Fatal(err)
	}
	childPort, err := strconv.Atoi(strings.TrimSpace(string(childPortBytes)))
	if err != nil {
		t.Fatal(err)
	}
	parentPort, releaseParent, err := ReservePort(stateRoot)
	if err != nil {
		t.Fatal(err)
	}
	if parentPort == childPort {
		releaseParent()
		t.Fatalf("cross-process reservations reused port %d", childPort)
	}
	releaseParent()
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}

	third, releaseThird, err := ReservePort(stateRoot)
	if err != nil {
		t.Fatal(err)
	}
	if third != childPort {
		releaseThird()
		t.Fatalf("released port = %d, want child port %d for reuse", third, childPort)
	}
	releaseThird()
}

// TestReservePortSkipsEnvClaimedPorts: a port recorded in an EXISTING
// environment's env.json must never be re-allocated, even when nothing is
// listening on it (the env is stopped). The env.json record is the persistent
// claim; the live socket probe alone would wrongly reuse it (the switch bug:
// two envs sharing 127.0.0.1:2375 collide under host networking).
func TestReservePortSkipsEnvClaimedPorts(t *testing.T) {
	stateRoot := t.TempDir()
	envRoot := filepath.Join(stateRoot, "environments")
	if err := os.MkdirAll(filepath.Join(envRoot, "alpha"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := WriteEnv(filepath.Join(envRoot, "alpha", "env.json"), Env{Name: "alpha", Port: 2375}); err != nil {
		t.Fatal(err)
	}

	port, release, err := ReservePort(stateRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if port == 2375 {
		t.Fatalf("ReservePort returned env-claimed port %d", port)
	}
	if port <= 2375 {
		t.Fatalf("ReservePort = %d, want the first port after the claimed 2375", port)
	}
}

// TestReservePortSkipsAllEnvClaimedPorts: consecutive claimed ports are all
// skipped, proving the exclusion set is built from the registry, not just the
// first conflict.
func TestReservePortSkipsAllEnvClaimedPorts(t *testing.T) {
	stateRoot := t.TempDir()
	envRoot := filepath.Join(stateRoot, "environments")
	for i, name := range []string{"a", "b", "c"} {
		if err := os.MkdirAll(filepath.Join(envRoot, name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := WriteEnv(filepath.Join(envRoot, name, "env.json"), Env{Name: name, Port: 2375 + i}); err != nil {
			t.Fatal(err)
		}
	}

	port, release, err := ReservePort(stateRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if port != 2378 {
		t.Fatalf("ReservePort = %d, want 2378 (first port after claimed 2375/2376/2377)", port)
	}
}

func TestPortReservationSubprocessHelper(t *testing.T) {
	if os.Getenv("DCTX_PORT_HELPER") != "hold" {
		return
	}
	port, release, err := ReservePort(os.Getenv("DCTX_PORT_STATE"))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := os.WriteFile(os.Getenv("DCTX_PORT_RESULT"), []byte(strconv.Itoa(port)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("DCTX_PORT_READY"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(os.Getenv("DCTX_PORT_RELEASE")); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("port helper release signal not received")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestTryLockEnvironmentIsExclusiveAndReleases(t *testing.T) {
	stateRoot := t.TempDir()
	held, err := AcquireMutationLocks(stateRoot, "rival")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := TryLockEnvironment(stateRoot, "rival"); err == nil || !strings.Contains(err.Error(), "busy") {
		t.Fatalf("expected busy error while held, got %v", err)
	}
	if err := held.Unlock(); err != nil {
		t.Fatal(err)
	}
	lock, err := TryLockEnvironment(stateRoot, "rival")
	if err != nil {
		t.Fatalf("lock after release: %v", err)
	}
	if err := lock.Unlock(); err != nil {
		t.Fatal(err)
	}
	if _, err := TryLockEnvironment(stateRoot, "../x"); err == nil {
		t.Fatal("path traversal must be rejected")
	}
}

func TestClaimPortHonorsClaimsLocksAndListeners(t *testing.T) {
	stateRoot := t.TempDir()
	envRoot := filepath.Join(stateRoot, "environments")
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	busy := ln.Addr().(*net.TCPAddr).Port
	defer ln.Close()
	free := busy + 1
	for free == busy || !portFree(free) {
		free++
	}
	for _, env := range []Env{{Name: "own", Port: free}, {Name: "other", Port: free + 1}} {
		if err := os.MkdirAll(filepath.Join(envRoot, env.Name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := WriteEnv(filepath.Join(envRoot, env.Name, "env.json"), env); err != nil {
			t.Fatal(err)
		}
	}

	if _, ok, err := ClaimPort(stateRoot, free+1, "own", true); err != nil || ok {
		t.Fatalf("port recorded by another env must not be claimed: ok=%v err=%v", ok, err)
	}
	release, ok, err := ClaimPort(stateRoot, free, "own", true)
	if err != nil || !ok {
		t.Fatalf("own free port must be claimable: ok=%v err=%v", ok, err)
	}
	if _, ok, _ := ClaimPort(stateRoot, free, "own", true); ok {
		t.Fatal("a held port lock must not be claimed twice")
	}
	release()
	if _, ok, _ := ClaimPort(stateRoot, busy, "x", true); ok {
		t.Fatal("a listening port must fail the probe")
	}
	release, ok, err = ClaimPort(stateRoot, busy, "x", false)
	if err != nil || !ok {
		t.Fatalf("probe-free claim of a listening port: ok=%v err=%v", ok, err)
	}
	release()
	if _, ok, _ := ClaimPort(stateRoot, 0, "x", true); ok {
		t.Fatal("port 0 must never be claimed")
	}
}

func portFree(port int) bool {
	ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}
