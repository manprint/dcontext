package registry

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"syscall"
	"time"

	"github.com/gofrs/flock"
)

var ErrRegistryBusy = errors.New("registry is busy")

// MutationLocks owns the nonblocking per-environment locks for one mutation.
// The global reservation is intentionally not retained after construction.
type MutationLocks struct {
	locks []*flock.Flock
}

// AcquireMutationLocks reserves the registry briefly, then retains sorted
// per-environment locks for the caller's long-running mutation. It creates only
// stateRoot and stateRoot/locks; the environments root is owned by callers.
func AcquireMutationLocks(stateRoot string, names ...string) (*MutationLocks, error) {
	if err := ensureStateRoot(stateRoot); err != nil {
		return nil, err
	}

	global := flock.New(filepath.Join(stateRoot, ".lock"), flock.SetPermissions(0o600))
	ok, err := global.TryLock()
	if err != nil {
		_ = global.Close()
		return nil, err
	}
	if !ok {
		_ = global.Close()
		return nil, ErrRegistryBusy
	}
	if err := secureLockPath(global.Path()); err != nil {
		_ = global.Unlock()
		return nil, err
	}
	if err := ensureLocksRoot(stateRoot); err != nil {
		_ = global.Unlock()
		return nil, err
	}

	ordered, err := uniqueSortedLockNames(names)
	if err != nil {
		_ = global.Unlock()
		return nil, err
	}

	locks := make([]*flock.Flock, 0, len(ordered))
	release := func() {
		for i := len(locks) - 1; i >= 0; i-- {
			_ = locks[i].Unlock()
		}
		_ = global.Unlock()
	}
	for _, name := range ordered {
		lock := flock.New(filepath.Join(stateRoot, "locks", name+".lock"), flock.SetPermissions(0o600))
		ok, err := lock.TryLock()
		if err != nil {
			_ = lock.Close()
			release()
			return nil, err
		}
		if !ok {
			_ = lock.Close()
			release()
			return nil, fmt.Errorf("environment '%s' is busy", name)
		}
		if err := secureLockPath(lock.Path()); err != nil {
			_ = lock.Unlock()
			release()
			return nil, err
		}
		locks = append(locks, lock)
	}

	if err := global.Unlock(); err != nil {
		for i := len(locks) - 1; i >= 0; i-- {
			_ = locks[i].Unlock()
		}
		return nil, err
	}
	return &MutationLocks{locks: locks}, nil
}

// AcquireCreateMutationLocks reserves the registry for the short create lock
// handoff, then retains only the sorted per-environment locks. Create callers
// share the global reservation so independent creates can overlap; the global
// reservation is retried briefly only to let an exclusive non-create mutation
// finish its own short acquisition phase.
func AcquireCreateMutationLocks(stateRoot string, name string) (*MutationLocks, error) {
	ordered, err := uniqueSortedLockNames([]string{name})
	if err != nil {
		return nil, err
	}
	name = ordered[0]
	if err := ensureStateRoot(stateRoot); err != nil {
		return nil, err
	}
	global := flock.New(filepath.Join(stateRoot, ".lock"), flock.SetPermissions(0o600))
	ok, err := trySharedGlobal(global)
	if err != nil {
		_ = global.Close()
		return nil, err
	}
	if !ok {
		_ = global.Close()
		return nil, ErrRegistryBusy
	}
	if err := secureLockPath(global.Path()); err != nil {
		_ = global.Unlock()
		return nil, err
	}
	if err := ensureLocksRoot(stateRoot); err != nil {
		_ = global.Unlock()
		return nil, err
	}

	lock := flock.New(filepath.Join(stateRoot, "locks", name+".lock"), flock.SetPermissions(0o600))
	ok, err = lock.TryLock()
	if err != nil {
		_ = lock.Close()
		_ = global.Unlock()
		return nil, err
	}
	if !ok {
		_ = lock.Close()
		_ = global.Unlock()
		return nil, fmt.Errorf("environment '%s' is busy", name)
	}
	if err := secureLockPath(lock.Path()); err != nil {
		_ = lock.Unlock()
		_ = global.Unlock()
		return nil, err
	}
	if err := global.Unlock(); err != nil {
		_ = lock.Unlock()
		return nil, err
	}
	return &MutationLocks{locks: []*flock.Flock{lock}}, nil
}

// TryLockEnvironment takes one more per-environment lock for a caller that
// already holds its own mutation locks (activate stopping a rival). It skips
// the global reservation: a single nonblocking TryLock cannot deadlock.
func TryLockEnvironment(stateRoot, name string) (*MutationLocks, error) {
	ordered, err := uniqueSortedLockNames([]string{name})
	if err != nil {
		return nil, err
	}
	if err := ensureLocksRoot(stateRoot); err != nil {
		return nil, err
	}
	lock := flock.New(filepath.Join(stateRoot, "locks", ordered[0]+".lock"), flock.SetPermissions(0o600))
	ok, err := lock.TryLock()
	if err != nil {
		_ = lock.Close()
		return nil, err
	}
	if !ok {
		_ = lock.Close()
		return nil, fmt.Errorf("environment '%s' is busy", ordered[0])
	}
	if err := secureLockPath(lock.Path()); err != nil {
		_ = lock.Unlock()
		return nil, err
	}
	return &MutationLocks{locks: []*flock.Flock{lock}}, nil
}

func trySharedGlobal(global *flock.Flock) (bool, error) {
	deadline := time.Now().Add(2 * time.Second)
	for {
		ok, err := global.TryRLock()
		if err != nil || ok {
			return ok, err
		}
		if !time.Now().Before(deadline) {
			return false, nil
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Unlock releases per-environment locks in reverse acquisition order.
func (l *MutationLocks) Unlock() error {
	if l == nil {
		return nil
	}
	var firstErr error
	for i := len(l.locks) - 1; i >= 0; i-- {
		if err := l.locks[i].Unlock(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	l.locks = nil
	return firstErr
}

func ensureStateRoot(stateRoot string) error {
	if err := os.MkdirAll(stateRoot, 0o700); err != nil {
		return fmt.Errorf("create state root: %w", err)
	}
	if err := os.Chmod(stateRoot, 0o700); err != nil {
		return fmt.Errorf("secure state root: %w", err)
	}
	return nil
}

func ensureLocksRoot(stateRoot string) error {
	locksRoot := filepath.Join(stateRoot, "locks")
	if err := os.MkdirAll(locksRoot, 0o700); err != nil {
		return fmt.Errorf("create lock root: %w", err)
	}
	if err := os.Chmod(locksRoot, 0o700); err != nil {
		return fmt.Errorf("secure lock root: %w", err)
	}
	return nil
}

func secureLockPath(path string) error {
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("secure lock file: %w", err)
	}
	return nil
}

func uniqueSortedLockNames(names []string) ([]string, error) {
	seen := make(map[string]struct{}, len(names))
	ordered := make([]string, 0, len(names))
	for _, name := range names {
		if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
			return nil, fmt.Errorf("invalid environment lock name %q", name)
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		ordered = append(ordered, name)
	}
	sort.Strings(ordered)
	return ordered, nil
}

// ReservePort reserves one loopback port across processes AND across
// registered environments. The socket probe is closed before returning, but
// the per-port flock remains held until release, covering the create
// pipeline's handoff from allocation to daemon bind. Ports already recorded
// in any existing environment's env.json are skipped even when nothing is
// listening (a stopped environment still owns its port — the env.json record
// is the persistent claim that outlives the transient create flock). Without
// this, a second env created while the first is stopped would reuse its port;
// under host networking the two dind daemons then collide on the same
// loopback address (the activate-env-switch-fail root cause).
func ReservePort(stateRoot string) (port int, release func(), err error) {
	portsRoot, err := ensurePortsRoot(stateRoot)
	if err != nil {
		return 0, nil, err
	}
	claimed := claimedPorts(filepath.Join(stateRoot, "environments"))
	for candidate := 2375; candidate < 3375; candidate++ {
		if _, taken := claimed[candidate]; taken {
			continue // port recorded in an existing env.json (persistent claim)
		}
		lock := flock.New(filepath.Join(portsRoot, fmt.Sprintf("%d.lock", candidate)), flock.SetPermissions(0o600))
		ok, lockErr := lock.TryLock()
		if lockErr != nil {
			_ = lock.Close()
			return 0, nil, lockErr
		}
		if !ok {
			_ = lock.Close()
			continue
		}
		if err := secureLockPath(lock.Path()); err != nil {
			_ = lock.Unlock()
			return 0, nil, err
		}
		ln, listenErr := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", candidate))
		if listenErr != nil {
			_ = lock.Unlock()
			if errors.Is(listenErr, syscall.EADDRINUSE) {
				continue
			}
			return 0, nil, fmt.Errorf("port probe 127.0.0.1:%d: %w", candidate, listenErr)
		}
		_ = ln.Close()
		return candidate, func() { _ = lock.Unlock() }, nil
	}
	return 0, nil, errors.New("no free loopback port in range 2375-3374")
}

// ClaimPort reserves one specific loopback port for environment name, as
// import does to keep an archive's recorded port. It reports ok=false, with no
// error, when another environment records the port, another process holds its
// lock, or — when probe is set — the port cannot be bound; the caller then
// falls back to ReservePort. The flock is held until release.
func ClaimPort(stateRoot string, port int, name string, probe bool) (release func(), ok bool, err error) {
	if port < 1 || port > 65535 {
		return nil, false, nil
	}
	portsRoot, err := ensurePortsRoot(stateRoot)
	if err != nil {
		return nil, false, err
	}
	if portClaimedByOther(filepath.Join(stateRoot, "environments"), port, name) {
		return nil, false, nil
	}
	lock := flock.New(filepath.Join(portsRoot, fmt.Sprintf("%d.lock", port)), flock.SetPermissions(0o600))
	locked, err := lock.TryLock()
	if err != nil {
		_ = lock.Close()
		return nil, false, err
	}
	if !locked {
		_ = lock.Close()
		return nil, false, nil
	}
	if err := secureLockPath(lock.Path()); err != nil {
		_ = lock.Unlock()
		return nil, false, err
	}
	if probe {
		ln, listenErr := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
		if listenErr != nil {
			_ = lock.Unlock()
			return nil, false, nil
		}
		_ = ln.Close()
	}
	return func() { _ = lock.Unlock() }, true, nil
}

func ensurePortsRoot(stateRoot string) (string, error) {
	portsRoot := filepath.Join(stateRoot, "ports")
	if err := os.MkdirAll(portsRoot, 0o700); err != nil {
		return "", fmt.Errorf("create port lock root: %w", err)
	}
	if err := os.Chmod(portsRoot, 0o700); err != nil {
		return "", fmt.Errorf("secure port lock root: %w", err)
	}
	return portsRoot, nil
}

// portClaimedByOther reports whether an environment other than name records
// port in its env.json (best-effort, like claimedPorts).
func portClaimedByOther(envRoot string, port int, name string) bool {
	entries, err := Scan(envRoot)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.Name != name && e.Env != nil && e.Env.Port == port {
			return true
		}
	}
	return false
}

// claimedPorts returns the set of loopback ports recorded in existing
// environments' env.json files under envRoot. A missing/unreadable root
// yields an empty set (best-effort: the live probe still applies).
func claimedPorts(envRoot string) map[int]struct{} {
	claimed := make(map[int]struct{})
	entries, err := Scan(envRoot)
	if err != nil {
		return claimed
	}
	for _, e := range entries {
		if e.Env != nil && e.Env.Port > 0 {
			claimed[e.Env.Port] = struct{}{}
		}
	}
	return claimed
}
