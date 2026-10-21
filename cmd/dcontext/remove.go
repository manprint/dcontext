package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"dcontext/internal/create"
	"dcontext/internal/lifecycle"
)

const removeConfirmationError = lifecycle.RemoveConfirmationError

func newRemoveCommand() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "remove <name>",
		Short: "Remove a dind environment",
		Long:  "Remove <name>. Active or broken environments require --force; otherwise an interactive confirmation is required.",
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
			return lifecycle.Remove(cmd.Context(), root, args[0], force, lifecycle.RunOptions{
				Stderr: cmd.ErrOrStderr(),
				Host:   host,
				Ctx:    cliLifecycleCtxOps{},
				Confirm: func(name string) error {
					return confirmRemove(cmd.Context(), cmd.InOrStdin(), cmd.ErrOrStderr(), name)
				},
			})
		},
	}
	cmd.Flags().BoolVarP(&force, "force", "f", false, "force removal even if active or broken")
	return cmd
}

// confirmRemove prompts on stderr and reads one answer line. A final line
// without a newline still counts ("printf y | ..."). The read runs aside so an
// interrupt cancels the prompt instead of waiting for input that never comes.
func confirmRemove(ctx context.Context, in io.Reader, stderr io.Writer, name string) error {
	fmt.Fprintf(stderr, "Remove environment '%s'? [y/N] ", name)
	type answer struct {
		line string
		err  error
	}
	read := make(chan answer, 1)
	go func() {
		line, err := bufio.NewReader(in).ReadString('\n')
		read <- answer{line, err}
	}()
	var got answer
	select {
	case <-ctx.Done():
		fmt.Fprintln(stderr)
		return ctx.Err()
	case got = <-read:
	}
	if got.err != nil && (!errors.Is(got.err, io.EOF) || got.line == "") {
		return errors.New(removeConfirmationError)
	}
	reply := strings.TrimSpace(got.line)
	if !strings.EqualFold(reply, "y") && !strings.EqualFold(reply, "yes") {
		return errors.New(removeConfirmationError)
	}
	return nil
}
