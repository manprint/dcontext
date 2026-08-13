package dockerops

import (
	"context"

	"github.com/moby/moby/client"
)

// StartContainer starts an existing container by name. Docker accepts a
// running container as an idempotent start operation; lifecycle prechecks
// avoid calling this for the already-active no-op path.
func StartContainer(ctx context.Context, c *client.Client, name string) error {
	_, err := c.ContainerStart(ctx, name, client.ContainerStartOptions{})
	return err
}

// StopContainer stops a container with Docker's SIGTERM/SIGKILL grace period.
// ContainerStop is nil for an already-exited container (D-40); callers check
// existence first when a missing container should also be treated as success.
func StopContainer(ctx context.Context, c *client.Client, name string, timeoutSec int) error {
	state, err := ContainerByName(ctx, c, name)
	if err != nil {
		return err
	}
	if !state.Exists {
		return nil
	}
	_, err = c.ContainerStop(ctx, name, client.ContainerStopOptions{Timeout: &timeoutSec})
	return err
}
