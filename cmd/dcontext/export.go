package main

import (
	"github.com/spf13/cobra"

	"dcontext/internal/create"
	"dcontext/internal/lifecycle"
)

func newExportCommand() *cobra.Command {
	var stdout bool
	cmd := &cobra.Command{
		Use:   "export <name>",
		Short: "Export a stopped dind environment",
		Long:  "Export stopped, non-current <name> to ./<name>-<UTC timestamp>.tar.zst. Use --stdout to keep archive bytes on stdout for a pipeline; diagnostics stay on stderr.\n\nExamples:\n  docker dcontext export demo\n  docker dcontext export --stdout demo > demo.tar.zst",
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
			opts := lifecycle.RunOptions{
				Stderr: cmd.ErrOrStderr(),
				Host:   host,
				Ctx:    cliLifecycleCtxOps{},
				Packer: host,
			}
			if stdout {
				return lifecycle.ExportToStdout(cmd.Context(), root, args[0], opts)
			}
			return lifecycle.Export(cmd.Context(), root, args[0], ".", opts)
		},
	}
	cmd.Flags().BoolVar(&stdout, "stdout", false, "write archive to stdout for piping")
	return cmd
}
