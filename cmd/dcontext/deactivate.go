package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"dcontext/internal/dockerops"
	"dcontext/internal/lifecycle"
	"dcontext/internal/registry"
)

func newDeactivateCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "deactivate <name>",
		Short: "Deactivate a dind environment",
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
			return lifecycle.Deactivate(cmd.Context(), root, args[0], lifecycle.RunOptions{
				Stderr: cmd.ErrOrStderr(),
				Host:   host,
				Ctx:    cliLifecycleCtxOps{},
			})
		},
	}
}
