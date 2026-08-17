package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"dcontext/internal/contextops"
	"dcontext/internal/create"
	"dcontext/internal/lifecycle"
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
// The command layer retains only the per-environment lock for the whole
// pipeline. Host daemon ops go through the pinned-socket Host (SEC-03).
// All diagnostics go to stderr; stdout stays pure.
func newCreateCommand() *cobra.Command {
	var customImage string
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a dind environment",
		Long:  "Create environment with automatically allocated port and host-version-matched image (or a curated custom image via --custom-image). Name must use lowercase letters, digits, '.', '_' or '-' and be at most 63 characters.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := lifecycle.Guard(cmd.Context(), true); err != nil {
				return err
			}
			// D-57: custom-image validated first (cheap, no daemon), then env
			// name — pre-lock, pre-mutation, pre-host-construction (D-56).
			if customImage != "" {
				if err := create.ValidateCustomImage(customImage); err != nil {
					return err
				}
			}
			if err := create.ValidateName(args[0]); err != nil {
				return err
			}
			stateRoot, root, err := mutationRoots()
			if err != nil {
				return err
			}
			locks, err := acquireCreateMutationLocks(stateRoot, args[0])
			if err != nil {
				return err
			}
			defer locks.Unlock()

			host, err := newPinnedHost()
			if err != nil {
				return err
			}
			defer host.Close()

			return create.Run(cmd.Context(), root, args[0], create.RunOptions{
				Stderr:      cmd.ErrOrStderr(),
				Host:        host,
				Ctx:         cliCreateCtxOps{},
				CustomImage: customImage,
				PortReserve: func() (int, func(), error) {
					return registry.ReservePort(stateRoot)
				},
			})
		},
	}
	// D-58: usage lists the curated names from the SAME map (no drift, CIM-02);
	// built at command construction as a pure map read — side-effect-free help
	// (HLP-06, no daemon/locks/mutation). No shorthand; no completion function
	// (FUT-CIM-01 deferred).
	usage := fmt.Sprintf("use a curated custom dind image instead of the host-version-paired one (choices: %s)", strings.Join(create.CustomImageNames(), ", "))
	cmd.Flags().StringVar(&customImage, "custom-image", "", usage)
	return cmd
}
