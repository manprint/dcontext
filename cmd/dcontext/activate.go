package main

import (
	"context"

	"github.com/spf13/cobra"

	"dcontext/internal/contextops"
	"dcontext/internal/create"
	"dcontext/internal/lifecycle"
	"dcontext/internal/registry"
)

type cliLifecycleCtxOps struct{}

func (cliLifecycleCtxOps) Exists(ctx context.Context, name string) (bool, error) {
	return contextops.ContextExists(ctx, name)
}
func (cliLifecycleCtxOps) Create(ctx context.Context, name string, port int, certDir string) error {
	return contextops.Create(ctx, name, port, certDir)
}

func (cliLifecycleCtxOps) Current() (string, error) { return contextops.CurrentContext() }
func (cliLifecycleCtxOps) Use(ctx context.Context, name string) error {
	return contextops.Use(ctx, name)
}
func (cliLifecycleCtxOps) Remove(ctx context.Context, name string) error {
	return contextops.Remove(ctx, name)
}

func newActivateCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "activate <name>",
		Short: "Activate a dind environment",
		Long:  "Stop conflicting environments and select <name> as current Docker context. Requires a valid registered environment and no Docker endpoint overrides.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := lifecycle.Guard(cmd.Context(), true); err != nil {
				return err
			}
			if err := create.ValidateName(args[0]); err != nil {
				return err
			}
			stateRoot, root, err := mutationRoots()
			if err != nil {
				return err
			}
			locks, err := acquireMutationLocks(stateRoot, args[0])
			if err != nil {
				return err
			}
			defer locks.Unlock()
			host, err := newPinnedHost()
			if err != nil {
				return err
			}
			defer host.Close()
			return lifecycle.Activate(cmd.Context(), root, args[0], lifecycle.RunOptions{
				Stderr: cmd.ErrOrStderr(),
				Host:   host,
				Ctx:    cliLifecycleCtxOps{},
				LockEnv: func(name string) (func(), error) {
					lock, err := registry.TryLockEnvironment(stateRoot, name)
					if err != nil {
						return nil, err
					}
					return func() { _ = lock.Unlock() }, nil
				},
			})
		},
	}
}
