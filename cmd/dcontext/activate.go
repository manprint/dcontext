package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"dcontext/internal/contextops"
	"dcontext/internal/dockerops"
	"dcontext/internal/lifecycle"
	"dcontext/internal/registry"
)

type cliLifecycleCtxOps struct{}

func (cliLifecycleCtxOps) Current() (string, error) { return contextops.CurrentContext() }
func (cliLifecycleCtxOps) Use(ctx context.Context, name string) error {
	return contextops.Use(ctx, name)
}
func (cliLifecycleCtxOps) Remove(ctx context.Context, name string) error {
	return contextops.Remove(ctx, name)
}

func lifecycleRoot(cmd *cobra.Command) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	root := filepath.Join(home, ".dcontext", "environments")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", fmt.Errorf("create registry root: %w", err)
	}
	return root, nil
}

func newActivateCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "activate <name>",
		Short: "Activate a dind environment",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := lifecycle.Guard(cmd.Context(), true); err != nil {
				return err
			}
			root, err := lifecycleRoot(cmd)
			if err != nil {
				return err
			}
			lock, err := registry.AcquireGlobalLock(root)
			if err != nil {
				return fmt.Errorf("acquire global lock: %w", err)
			}
			defer lock.Unlock()
			host, err := dockerops.NewHost()
			if err != nil {
				return err
			}
			defer host.Close()
			return lifecycle.Activate(cmd.Context(), root, args[0], lifecycle.RunOptions{
				Stderr: cmd.ErrOrStderr(),
				Host:   host,
				Ctx:    cliLifecycleCtxOps{},
			})
		},
	}
}
