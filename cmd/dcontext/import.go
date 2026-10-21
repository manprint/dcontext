package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"dcontext/internal/create"
	"dcontext/internal/lifecycle"
)

func newImportCommand() *cobra.Command {
	var force bool
	var nameOverride string
	cmd := &cobra.Command{
		Use:   "import [file]",
		Short: "Import an environment archive",
		Long:  "Import archive from [file], or from stdin when [file] is omitted. Terminal stdin is rejected. Use --name to override archive name and --force to replace an existing environment.\n\nExamples:\n  docker dcontext import demo.tar.zst\n  cat demo.tar.zst | docker dcontext import\n  docker dcontext import --name demo --force backup.tar.zst",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 1 {
				return fmt.Errorf("expected 0 or 1 arguments, got %d", len(args))
			}
			if err := lifecycle.Guard(cmd.Context(), true); err != nil {
				return err
			}
			// Reject a bad --name before spooling: the spool can be gigabytes.
			if nameOverride != "" {
				if err := create.ValidateName(nameOverride); err != nil {
					return err
				}
			}
			// TTY detection when no args (stdin mode)
			if len(args) == 0 {
				info, err := os.Stdin.Stat()
				if err != nil {
					return fmt.Errorf("check stdin: %w", err)
				}
				if info.Mode()&os.ModeCharDevice != 0 {
					fmt.Fprintln(cmd.ErrOrStderr(), "warning: reading from terminal, pipe a file instead")
					return errors.New("stdin is a terminal")
				}
			}
			stateRoot, root, err := mutationRoots()
			if err != nil {
				return err
			}
			spoolDir := lifecycle.ImportSpoolDir(stateRoot)
			// Branch input source: stdin or file
			var source *lifecycle.ImportSource
			if len(args) == 0 {
				s, err := lifecycle.SpoolFromReader(os.Stdin, spoolDir)
				if err != nil {
					return err
				}
				source = s
			} else {
				input, err := os.Open(args[0])
				if err != nil {
					return fmt.Errorf("open import archive: %w", err)
				}
				s, err := lifecycle.SpoolImport(input, spoolDir)
				_ = input.Close()
				if err != nil {
					return err
				}
				source = s
			}
			defer source.Close()
			// Apply --name override before lifecycle.Import
			if nameOverride != "" {
				source.OverrideName = nameOverride
			}
			// The mutation lock must cover the environment this import
			// actually writes, which is the override when one is given —
			// locking the archive's own root name would leave the real
			// target unprotected against a concurrent mutation.
			name := source.TargetName()
			locks, err := acquireMutationLocks(stateRoot, name)
			if err != nil {
				return err
			}
			defer locks.Unlock()
			// Skip SourcePathChanged for stdin (empty SourcePath)
			if source.SourcePath != "" {
				changed, err := lifecycle.SourcePathChanged(source.SourcePath, source)
				if err != nil {
					return fmt.Errorf("recheck import archive identity: %w", err)
				}
				if changed {
					return errors.New("import archive changed between validation and lock acquisition")
				}
			}
			host, err := newPinnedHost()
			if err != nil {
				return err
			}
			defer host.Close()
			return lifecycle.Import(cmd.Context(), root, source, force, lifecycle.RunOptions{
				Stderr:    cmd.ErrOrStderr(),
				Host:      host,
				Ctx:       cliLifecycleCtxOps{},
				Extractor: host,
			})
		},
	}
	cmd.Flags().BoolVarP(&force, "force", "f", false, "replace an existing environment")
	cmd.Flags().StringVar(&nameOverride, "name", "", "override environment name on import")
	return cmd
}
