package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"dcontext/internal/logging"
)

// newRootCmd builds the dcontext command tree. This package is the ONLY layer
// allowed to touch the plugin SDK; internal packages stay framework-free
// (D-17 rationale).
func newRootCmd() *cobra.Command {
	var logLevel string
	root := &cobra.Command{
		Use:   "dcontext",
		Short: "Manage dcontext environments",
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	root.PersistentFlags().StringVar(&logLevel, "log-level", "", "logging level: debug, info, warn, or error")
	root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		config, err := logging.Resolve(logLevel, os.Getenv(logging.EnvLevel))
		if err != nil {
			return err
		}
		logger, err := logging.New(cmd.ErrOrStderr(), config)
		if err != nil {
			return fmt.Errorf("configure logging: %w", err)
		}
		cmd.SetContext(logging.With(cmd.Context(), logger))
		return nil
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
