package create

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/moby/moby/client"

	"dcontext/internal/dockerops"
)

// Distributor is the manifest-inspection seam (consumer-side interface,
// PATTERNS L86): the narrow slice of *client.Client that version pairing
// needs. Production passes the pinned host client; tests fake it.
//
// The Distributor's DistributionInspect must return dockerops.ErrTagNotFound
// for absent tags (the mapped semantics of dockerops.DistributionInspect,
// Pitfall 4) — ResolveTag relies on that sentinel to continue the chain walk.
type Distributor interface {
	DistributionInspect(ctx context.Context, ref string, opts client.DistributionInspectOptions) (client.DistributionInspectResult, error)
}

// HostVersion reads the host daemon version from the pinned client
// (VER-01, D-35), e.g. "29.7.2". All daemon traffic stays on the pinned host
// client (SEC-03 — never an ambient client).
func HostVersion(ctx context.Context, c *client.Client) (string, error) {
	sv, err := c.ServerVersion(ctx, client.ServerVersionOptions{})
	if err != nil {
		return "", err
	}
	return sv.Version, nil
}

// ResolveTag resolves the dind image tag paired to a host version (D-35,
// Pattern 3): it walks the chain docker:<X.Y.Z>-dind → docker:<X.Y>-dind →
// docker:<X>-dind, verifying each candidate's manifest via DistributionInspect.
// The first existing tag wins and its index digest is captured.
//
// A missing tag (dockerops.ErrTagNotFound) continues the walk; any other
// error is a daemon/registry failure and propagates immediately — a network
// outage must not be mistaken for a missing tag (Pitfall 4). If the whole
// chain is missing the error names every tried candidate; there is never an
// implicit "latest" fallback (D-35).
func ResolveTag(ctx context.Context, d Distributor, hostVersion string) (tag string, digest string, err error) {
	candidates := chainCandidates(hostVersion)
	tried := make([]string, 0, len(candidates))
	for _, cand := range candidates {
		tried = append(tried, cand)
		dist, err := d.DistributionInspect(ctx, cand, client.DistributionInspectOptions{})
		if err == nil {
			return strings.TrimSuffix(strings.TrimPrefix(cand, "docker:"), "-dind"), string(dist.Descriptor.Digest), nil
		}
		if !errors.Is(err, dockerops.ErrTagNotFound) {
			return "", "", err // daemon/registry failure — NOT a missing tag
		}
	}
	return "", "", fmt.Errorf("no matching dind image tag for host version %q (tried %s) — no implicit latest fallback", hostVersion, strings.Join(tried, ", "))
}

// chainCandidates builds the tag chain for a host version. The split is
// lenient: a missing minor/patch simply skips the finer-grained candidates
// (no synthetic ".0" expansion).
func chainCandidates(hostVersion string) []string {
	parts := strings.Split(hostVersion, ".")
	var candidates []string
	if len(parts) >= 3 {
		candidates = append(candidates, fmt.Sprintf("docker:%s.%s.%s-dind", parts[0], parts[1], parts[2]))
	}
	if len(parts) >= 2 {
		candidates = append(candidates, fmt.Sprintf("docker:%s.%s-dind", parts[0], parts[1]))
	}
	if len(parts) >= 1 {
		candidates = append(candidates, fmt.Sprintf("docker:%s-dind", parts[0]))
	}
	return candidates
}
