package main

import (
	"fmt"
	"log/slog"
	"os"
	"time"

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
		Short: "Manage isolated Docker-in-Docker environments",
		Long:  "dcontext manages private TLS-secured Docker-in-Docker environments.\n\nState is stored under ~/.dcontext. Mutating commands require the default\nDocker context and reject DOCKER_HOST, DOCKER_CONTEXT, and TLS overrides.",
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	root.SetHelpTemplate(root.HelpTemplate())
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
	for _, command := range root.Commands() {
		instrumentCommand(command)
	}
	return root
}

func instrumentCommand(cmd *cobra.Command) {
	run := cmd.RunE
	if run == nil {
		return
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		started := time.Now()
		err := run(cmd, args)
		result, level, class := "ok", slog.LevelInfo, ""
		if err != nil {
			result, level, class = "error", slog.LevelError, classifyCommandError(err)
		}
		environment := ""
		if len(args) > 0 && args[0] != "" && cmd.Name() != "import" {
			environment = args[0]
		}
		logging.Event(logging.FromContext(cmd.Context()), level, cmd.Name(), cmd.Name(), environment, result, time.Since(started).Milliseconds(), class)
		return err
	}
}

func classifyCommandError(err error) string {
	_ = err
	return "operation_failed"
}
