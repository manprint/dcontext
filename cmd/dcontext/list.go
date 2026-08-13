package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"dcontext/internal/list"
	"dcontext/internal/registry"
)

const (
	formatTable = "table"
	formatJSON  = "json"
)

// newListCommand builds the `dcontext list` command (D-07/D-09).
//
// The registry root is the fixed plugin-owned path ~/.dcontext/environments
// (D-01) — never derived from DOCKER_CONFIG. The zero-environment path prints
// the header only and exits 0 (LIFE-04). Diagnostics go to stderr; stdout is
// reserved for render output only (stdout purity, Pitfall 3).
func newListCommand() *cobra.Command {
	var format string
	var quiet bool

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List dcontext environments",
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

			rows := make([]list.Row, 0, len(entries))
			for _, e := range entries {
				// Local minimal mapping: valid entry → env.Status (fallback
				// "stopped"), entry with Err → "partial". The live-reconcile
				// Compose replaces this in plan 01-02.
				status := "stopped"
				if e.Err != nil {
					status = "partial"
				} else if e.Env != nil && e.Env.Status != "" {
					status = e.Env.Status
				}
				rows = append(rows, list.Row{
					Name:    e.Name,
					Status:  status,
					Version: envVersion(e),
				})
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

func envVersion(e registry.Entry) string {
	if e.Env == nil {
		return ""
	}
	return e.Env.Version
}
