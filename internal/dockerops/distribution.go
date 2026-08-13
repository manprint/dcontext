package dockerops

import (
	"context"
	"errors"
	"strings"

	"github.com/moby/moby/client"
)

// ErrTagNotFound is the sentinel for "the image tag does not exist on the
// registry", as distinct from a daemon/network failure (D-35, Pitfall 4).
var ErrTagNotFound = errors.New("image tag not found")

// DistributionInspect reports the manifest digest and platforms for a
// registry reference through the pinned host client.
//
// A missing tag is indistinguishable from a network error by error text
// alone; only the daemon's "manifest unknown" substring is authoritative, so
// exactly that maps to ErrTagNotFound and everything else propagates
// unchanged (Pitfall 4). The caller decides what a missing tag means — the
// chain walk in internal/create continues past it; nobody may fall back to
// "latest" (D-35).
func DistributionInspect(ctx context.Context, c *client.Client, ref string) (client.DistributionInspectResult, error) {
	dist, err := c.DistributionInspect(ctx, ref, client.DistributionInspectOptions{})
	if err != nil {
		return client.DistributionInspectResult{}, mapDistributionError(err)
	}
	return dist, nil
}

// mapDistributionError maps a daemon registry error to ErrTagNotFound when
// the manifest is absent. Every other error propagates unchanged — a
// transient registry outage is NOT a missing tag (Pitfall 4). Extracted as a
// pure function so both error classes are unit-testable without a daemon.
func mapDistributionError(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(err.Error(), "manifest unknown") {
		return ErrTagNotFound
	}
	return err
}
