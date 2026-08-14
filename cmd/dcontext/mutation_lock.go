package main

import (
	"fmt"
	"os"
	"path/filepath"

	"dcontext/internal/dockerops"
	"dcontext/internal/registry"
)

// newPinnedHost is a command-level seam for proving lock ordering without
// constructing a Docker client. Production always uses the pinned host socket.
var newPinnedHost = dockerops.NewHost

func mutationRoots() (stateRoot, environmentsRoot string, err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	stateRoot = filepath.Join(home, ".dcontext")
	return stateRoot, filepath.Join(stateRoot, "environments"), nil
}

func acquireMutationLocks(stateRoot string, names ...string) (*registry.MutationLocks, error) {
	locks, err := registry.AcquireMutationLocks(stateRoot, names...)
	if err != nil {
		return nil, fmt.Errorf("acquire mutation lock: %w", err)
	}
	return locks, nil
}

func acquireCreateMutationLocks(stateRoot, name string) (*registry.MutationLocks, error) {
	locks, err := registry.AcquireCreateMutationLocks(stateRoot, name)
	if err != nil {
		return nil, fmt.Errorf("acquire mutation lock: %w", err)
	}
	return locks, nil
}
