package main

import (
	"github.com/spf13/cobra"
)

// newRootCmd builds the dcontext command tree. This package is the ONLY layer
// allowed to touch the plugin SDK; internal packages stay framework-free
// (D-17 rationale).
func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "dcontext",
		Short: "Manage dcontext environments",
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	root.AddCommand(newListCommand())
	root.AddCommand(newCreateCommand())
	root.AddCommand(newActivateCommand())
	root.AddCommand(newDeactivateCommand())
	root.AddCommand(newRemoveCommand())
	root.AddCommand(newExportCommand())
	root.AddCommand(newImportCommand())
	return root
}
