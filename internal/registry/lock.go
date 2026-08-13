package registry

import (
	"path/filepath"

	"github.com/gofrs/flock"
)

// AcquireGlobalLock returns an exclusive flock on <root>/.lock, i.e.
// ~/.dcontext/.lock (D-05). Phase 1 has no mutating command, so there are no
// callers yet — enforcement lands in Phase 4 (STATE-02). Reads never lock;
// this helper is only for state-mutating commands. Lock() blocks until the
// lock is acquired; the busy-UX TryLock distinction is a Phase 4 concern.
func AcquireGlobalLock(root string) (*flock.Flock, error) {
	l := flock.New(filepath.Join(root, ".lock"))
	if err := l.Lock(); err != nil {
		return nil, err
	}
	return l, nil
}
