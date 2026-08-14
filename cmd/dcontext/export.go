package main

import (
	"github.com/spf13/cobra"

	"dcontext/internal/create"
	"dcontext/internal/lifecycle"
)

func newExportCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "export <name>",
		Short: "Export a stopped dind environment",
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
			return lifecycle.Export(cmd.Context(), root, args[0], ".", lifecycle.RunOptions{
				Stderr: cmd.ErrOrStderr(),
				Host:   host,
				Ctx:    cliLifecycleCtxOps{},
				Packer: host,
			})
		},
	}
}
