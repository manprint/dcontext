package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"dcontext/internal/lifecycle"
)

func newImportCommand() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "import <file>",
		Short: "Import an environment archive",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := lifecycle.Guard(cmd.Context(), true); err != nil {
				return err
			}
			input, err := os.Open(args[0])
			if err != nil {
				return fmt.Errorf("open import archive: %w", err)
			}
			source, err := lifecycle.SpoolImport(input)
			_ = input.Close()
			if err != nil {
				return err
			}
			defer source.Close()
			name := source.Inspection.RootName
			stateRoot, root, err := mutationRoots()
			if err != nil {
				return err
			}
			locks, err := acquireMutationLocks(stateRoot, name)
			if err != nil {
				return err
			}
			defer locks.Unlock()
			changed, err := lifecycle.SourcePathChanged(source.SourcePath, source)
			if err != nil {
				return fmt.Errorf("recheck import archive identity: %w", err)
			}
			if changed {
				return errors.New("import archive changed between validation and lock acquisition")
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
	return cmd
}
