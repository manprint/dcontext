package dockerops

import (
	"context"
	"io"

	"github.com/moby/moby/client"
)

// Host is the concrete host-daemon accessor used by commands. It wraps the
// pinned host client and delegates to the package functions. Host is the
// production implementation of the consumer-side interfaces that
// internal/list defines; golden tests fake those interfaces, never Host
// (testability seam).
type Host struct {
	c *client.Client
	api archiveDockerAPI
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

// PullImage pulls a registry image through the pinned host client (SEC-03).
// Progress lines are written to w; the caller passes cmd.ErrOrStderr().
func (h *Host) PullImage(ctx context.Context, ref string, w io.Writer) error {
	return PullImage(ctx, h.c, ref, w)
}

// RunContainer creates and starts a container, returning its ID (ownership
// record for teardown, Pitfall 6).
func (h *Host) RunContainer(ctx context.Context, cfg client.ContainerCreateOptions) (string, error) {
	return RunContainer(ctx, h.c, cfg)
}

// RemoveContainer forcibly removes a container by observed ID (idempotent
// teardown, Pattern 4).
func (h *Host) RemoveContainer(ctx context.Context, id string) error {
	return RemoveContainer(ctx, h.c, id)
}

// ContainerExists reports whether a container with the exact name exists on
// the host (pre-check for D-31/A2 — no mutation on an existing name).
func (h *Host) ContainerExists(ctx context.Context, name string) (bool, error) {
	st, err := ContainerByName(ctx, h.c, name)
	return st.Exists, err
}

// StartContainer starts an existing environment container.
func (h *Host) StartContainer(ctx context.Context, name string) error {
	return StartContainer(ctx, h.c, name)
}

// StopContainer stops an environment container with the requested grace
// period. It is a no-op for an exited container (D-40).
func (h *Host) StopContainer(ctx context.Context, name string, timeoutSec int) error {
	return StopContainer(ctx, h.c, name, timeoutSec)
}

// RemoveDataDir removes root-owned dind data through a pinned host helper
// container (STATE-04).
func (h *Host) RemoveDataDir(ctx context.Context, path string) error {
	return RemoveDataDir(ctx, h.c, path)
}

// Close releases the underlying client connection.
func (h *Host) Close() error {
	return h.c.Close()
}
