package dockerops

import (
	"context"

	"github.com/moby/moby/client"
)

// ContainerState is the reconciled view of one host container as needed by
// the list command (reconcile core, D-11).
type ContainerState struct {
	// Exists reports whether a container with the requested name was found.
	Exists bool
	// Running reports whether the container is in the "running" state.
	Running bool
	// Image is the image reference the container was created from.
	Image string
	// CreatedAt is the container creation time in unix seconds.
	CreatedAt int64
}

// ContainerByName looks up a container by exact name on the host daemon.
//
// The name filter matches exact names; zero results mean the container does
// not exist and yield a zero-value state without error (verified live). The
// container name derivation (dcontext-<name>, A6) is caller-provided.
func ContainerByName(ctx context.Context, c *client.Client, name string) (ContainerState, error) {
	f := make(client.Filters).Add("name", name)
	res, err := c.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: f})
	if err != nil {
		return ContainerState{}, err
	}
	if len(res.Items) == 0 {
		return ContainerState{}, nil
	}
	item := res.Items[0]
	return ContainerState{
		Exists:    true,
		Running:   item.State == "running", // container.ContainerState string type
		Image:     item.Image,
		CreatedAt: item.Created,
	}, nil
}
