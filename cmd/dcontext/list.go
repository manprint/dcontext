package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"dcontext/internal/contextops"
	"dcontext/internal/dockerops"
	"dcontext/internal/list"
	"dcontext/internal/registry"
)

const (
	formatTable = "table"
	formatJSON  = "json"
)

// cliContextOps adapts the contextops package functions to the list
// ContextOps interface: context existence via CLI re-exec (D-16), ACTIVE via
// the docker config file (D-10). The package stays framework-free; only this
// command layer knows the plugin SDK.
type cliContextOps struct{}

func (cliContextOps) Exists(ctx context.Context, name string) (bool, error) {
	return contextops.ContextExists(ctx, name)
}

func (cliContextOps) Current() (string, error) {
	return contextops.CurrentContext()
}

// newListCommand builds the `dcontext list` command (D-07/D-09): full live
// reconcile of registry entries against host container state (dockerops,
// pinned socket — SEC-03) and context state (contextops re-exec).
//
// The registry root is the fixed plugin-owned path ~/.dcontext/environments
// (D-01). The zero-environment path renders header/[]/nothing without any
// daemon contact (Open Question 3); with environments present, a daemon
// failure is a hard error (stderr + non-zero exit, no degraded table).
// Diagnostics and hints go to stderr; stdout is reserved for render output
// only (Pitfall 3).
func newListCommand() *cobra.Command {
	var format string
	var quiet bool

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List dcontext environments",
		Long:  "Reconcile registered environments with Docker and render table, JSON, or names. With no environments, no daemon is contacted. --quiet takes precedence over --format.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if format != formatTable && format != formatJSON {
				return fmt.Errorf("unsupported format %q (supported: table, json)", format)
			}

			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			root := filepath.Join(home, ".dcontext", "environments")

			entries, err := registry.Scan(root)
			if err != nil {
				return err
			}

			var rows []list.Row
			var hints []string
			if len(entries) > 0 {
				// Host is constructed only when environments exist (Open
				// Question 3: zero envs → no daemon contact at all).
				host, err := dockerops.NewHost()
				if err != nil {
					return err
				}
				defer host.Close()

				rows, hints, err = list.Compose(cmd.Context(), entries, host, cliContextOps{})
				if err != nil {
					// Daemon unreachable with envs present: cobra prints the
					// error to stderr and exits non-zero (Open Question 3).
					return err
				}
			} else {
				rows = []list.Row{}
			}

			for _, h := range hints {
				fmt.Fprintln(cmd.ErrOrStderr(), h)
			}

			out := cmd.OutOrStdout() // output ONLY via the render path
			switch {
			case quiet: // -q wins over --format (docker convention, A7)
				return list.RenderQuiet(out, rows)
			case format == formatJSON:
				return list.RenderJSON(out, rows)
			default:
				return list.RenderTable(out, rows)
			}
		},
	}

	cmd.Flags().StringVar(&format, "format", formatTable, "output format: table or json")
	cmd.Flags().BoolVarP(&quiet, "quiet", "q", false, "print only environment names")

	return cmd
}
