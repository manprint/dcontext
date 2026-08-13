package dockerops

import (
	"context"

	"github.com/moby/moby/client"
)

// Host is the concrete host-daemon accessor used by commands. It wraps the
// pinned host client and delegates to the package functions. Host is the
// production implementation of the consumer-side interfaces that
// internal/list defines; golden tests fake those interfaces, never Host
// (testability seam).
type Host struct {
	c *client.Client
}

// NewHost creates a Host backed by the pinned host-socket client (SEC-03).
// Construction makes no daemon traffic — API negotiation is lazy on the first
// request, so daemon unreachability surfaces at first use, not here
// (Pitfall 9).
func NewHost() (*Host, error) {
	c, err := HostClient()
	if err != nil {
		return nil, err
	}
	return &Host{c: c}, nil
}

// ContainerState reports the host container state by name (dcontext-<name>).
func (h *Host) ContainerState(ctx context.Context, name string) (ContainerState, error) {
	return ContainerByName(ctx, h.c, name)
}

// Size reports the humanized data size of a running container (D-08).
func (h *Host) Size(ctx context.Context, name string) (string, error) {
	return SizeViaExec(ctx, h.c, name)
}

// DistributionInspect reports the manifest digest for a registry reference
// (D-35). Errors are mapped by the package wrapper: manifest-unknown becomes
// ErrTagNotFound (Pitfall 4).
func (h *Host) DistributionInspect(ctx context.Context, ref string) (client.DistributionInspectResult, error) {
	return DistributionInspect(ctx, h.c, ref)
}

// ServerVersion reports the host daemon version (VER-01, D-35).
func (h *Host) ServerVersion(ctx context.Context) (client.ServerVersionResult, error) {
	return h.c.ServerVersion(ctx, client.ServerVersionOptions{})
}

// Close releases the underlying client connection.
func (h *Host) Close() error {
	return h.c.Close()
}
