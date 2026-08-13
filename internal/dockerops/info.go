package dockerops

import (
	"context"

	"github.com/moby/moby/api/types/system"
	"github.com/moby/moby/client"
)

// EnvInfo reports the environment daemon's system Info through an
// explicit TLS client (never re-exec — ambient DOCKER_HOST overrides even
// --context, RESEARCH Anti-Pattern). Callers use Info.Driver for the vfs
// performance warning (D-26/D-27, warn on "vfs" ONLY — Pitfall 5: 29.x
// reports "overlayfs"). This package never prints.
func EnvInfo(ctx context.Context, c *client.Client) (system.Info, error) {
	r, err := c.Info(ctx, client.InfoOptions{})
	if err != nil {
		return system.Info{}, err
	}
	return r.Info, nil
}

// EnvServerVersion reports the environment daemon's ServerVersion through an
// explicit TLS client (D-26 pairing re-verify — env-immune by construction).
// This package never prints.
func EnvServerVersion(ctx context.Context, c *client.Client) (string, error) {
	sv, err := c.ServerVersion(ctx, client.ServerVersionOptions{})
	if err != nil {
		return "", err
	}
	return sv.Version, nil
}
