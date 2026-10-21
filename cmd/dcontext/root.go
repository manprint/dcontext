package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/docker/cli/cli-plugins/plugin"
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
	root.PersistentFlags().StringVar(&logLevel, "log-level", "", "logging level: debug, info, warn, or error")
	root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		// Cobra runs only the nearest PersistentPreRunE, so this hook shadows
		// the plugin framework's: chain it explicitly, or global flags such as
		// --config are never applied and CLI-socket cancellation never arms.
		// It is nil when the tree runs outside plugin.Run (tests).
		if plugin.PersistentPreRunE != nil {
			if err := plugin.PersistentPreRunE(cmd, args); err != nil {
				return err
			}
			signals := make(chan os.Signal, interruptLimit)
			signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
			cmd.SetContext(interruptContext(cmd.Context(), signals, cmd.ErrOrStderr(), os.Exit))
		}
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

// interruptLimit is the signal count that forces an exit. In a terminal the
// Docker CLI leaves signal handling to the plugin and expects this contract.
const interruptLimit = 3

// interruptContext cancels on the first SIGINT/SIGTERM so the running command
// rolls back what it created (rollback contexts outlive the cancellation);
// the interruptLimit-th signal exits at once for a wedged rollback.
func interruptContext(parent context.Context, signals <-chan os.Signal, stderr io.Writer, exit func(int)) context.Context {
	ctx, cancel := context.WithCancel(parent)
	go func() {
		<-signals
		cancel()
		for range interruptLimit - 1 {
			<-signals
		}
		fmt.Fprintf(stderr, "\ngot %d SIGTERM/SIGINTs, forcefully exiting\n", interruptLimit)
		exit(1)
	}()
	return ctx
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
