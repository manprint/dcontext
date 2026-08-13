package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"dcontext/internal/contextops"
	"dcontext/internal/create"
	"dcontext/internal/dockerops"
	"dcontext/internal/registry"
)

// cliCreateCtxOps adapts the contextops package functions to the create
// CtxOps interface (re-exec, D-16). Only this command layer knows the plugin
// SDK; internal/create stays framework-free.
type cliCreateCtxOps struct{}

func (cliCreateCtxOps) Exists(ctx context.Context, name string) (bool, error) {
	return contextops.ContextExists(ctx, name)
}

func (cliCreateCtxOps) Create(ctx context.Context, name string, port int, certDir string) error {
	return contextops.Create(ctx, name, port, certDir)
}

func (cliCreateCtxOps) Remove(ctx context.Context, name string) error {
	return contextops.Remove(ctx, name)
}

// newCreateCommand builds the `dcontext create <name>` command: the full
// write-ahead pipeline (D-28) delivering a TLS-secured, host-network,
// host-version-paired dind environment.
//
// The command layer owns the global flock for the WHOLE pipeline (PATTERNS
// L71, RESEARCH L103): concurrent creates serialize their state writes and
// their port allocations, so two environments land on distinct ascending
// ports (D-20). Host daemon ops go through the pinned-socket Host (SEC-03).
// All diagnostics go to stderr; stdout stays pure.
func newCreateCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a dind environment",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			root := filepath.Join(home, ".dcontext", "environments")
			if err := os.MkdirAll(root, 0o700); err != nil {
				return fmt.Errorf("create registry root: %w", err)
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

			return create.Run(cmd.Context(), root, args[0], create.RunOptions{
				Stderr: cmd.ErrOrStderr(),
				Host:   host,
				Ctx:    cliCreateCtxOps{},
			})
		},
	}
	return cmd
}
