package create

import (
	"context"
	"dcontext/internal/dockerops"
	"errors"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/registry"
	"github.com/moby/moby/client"
	digest "github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
)

const testDigest = "sha256:12e683a161823b2a839aeea999b9d960e6e1f9a97b1679ad6b441982e2d9cf07"

// fakeDistributor implements Distributor over a ref-keyed result/error map.
// Missing refs yield ErrTagNotFound — the mapped semantics the production
// path gets from dockerops.DistributionInspect (Pitfall 4).
type fakeDistributor struct {
	results map[string]registry.DistributionInspect
	errs    map[string]error
	calls   []string // refs inspected, in order (chain-walk shape assertions)
}

func (f *fakeDistributor) DistributionInspect(ctx context.Context, ref string, opts client.DistributionInspectOptions) (client.DistributionInspectResult, error) {
	f.calls = append(f.calls, ref)
	if err := f.errs[ref]; err != nil {
		return client.DistributionInspectResult{}, err
	}
	res, ok := f.results[ref]
	if !ok {
		return client.DistributionInspectResult{}, dockerops.ErrTagNotFound
	}
	return client.DistributionInspectResult{DistributionInspect: res}, nil
}

func distResult(dig string) registry.DistributionInspect {
	return registry.DistributionInspect{
		Descriptor: ocispec.Descriptor{Digest: digest.Digest(dig)},
	}
}

// TestResolveTagFullVersion: host 29.7.2, all three chain tags exist → the
// exact-version tag wins with the fake's digest (D-35, Pattern 3).
func TestResolveTagFullVersion(t *testing.T) {
	f := &fakeDistributor{
		results: map[string]registry.DistributionInspect{
			"docker:29.7.2-dind": distResult(testDigest),
			"docker:29.7-dind":   distResult("sha256:other"),
			"docker:29-dind":     distResult("sha256:other2"),
		},
	}
	tag, dig, err := ResolveTag(context.Background(), f, "29.7.2")
	if err != nil {
		t.Fatalf("ResolveTag = error %v, want nil", err)
	}
	if tag != "29.7.2" {
		t.Fatalf("tag = %q, want %q", tag, "29.7.2")
	}
	if dig != testDigest {
		t.Fatalf("digest = %q, want %q", dig, testDigest)
	}
}

// TestResolveTagChainWalk: exact tag missing, minor tag exists → chain walk
// continues past ErrTagNotFound and resolves the next candidate (D-35).
func TestResolveTagChainWalk(t *testing.T) {
	f := &fakeDistributor{
		results: map[string]registry.DistributionInspect{
			"docker:29.7-dind": distResult(testDigest),
		},
	}
	tag, dig, err := ResolveTag(context.Background(), f, "29.7.2")
	if err != nil {
		t.Fatalf("ResolveTag = error %v, want nil", err)
	}
	if tag != "29.7" {
		t.Fatalf("tag = %q, want %q", tag, "29.7")
	}
	if dig != testDigest {
		t.Fatalf("digest = %q, want %q", dig, testDigest)
	}
	wantCalls := []string{"docker:29.7.2-dind", "docker:29.7-dind"}
	if !equalStrings(f.calls, wantCalls) {
		t.Fatalf("chain walk inspected %v, want %v", f.calls, wantCalls)
	}
}

// TestResolveTagNoneExists: whole chain missing → clear error naming the
// tried chain; no implicit latest fallback (D-35) — the error must state the
// failure, and no tag/digest may be returned.
func TestResolveTagNoneExists(t *testing.T) {
	f := &fakeDistributor{}
	tag, dig, err := ResolveTag(context.Background(), f, "29.7.2")
	if err == nil {
		t.Fatal("ResolveTag = nil error, want error (no tag in chain)")
	}
	if tag != "" || dig != "" {
		t.Fatalf("ResolveTag = (%q, %q), want empty results on failure — no implicit latest fallback (D-35)", tag, dig)
	}
	for _, cand := range []string{"docker:29.7.2-dind", "docker:29.7-dind", "docker:29-dind"} {
		if !strings.Contains(err.Error(), cand) {
			t.Errorf("error %q does not name tried candidate %q", err, cand)
		}
	}
}

// TestResolveTagPropagatesNetworkError: first two candidates missing, third
// fails with a non-manifest error → the error propagates, NOT treated as a
// missing tag (Pitfall 4: a registry outage must not skip the chain).
func TestResolveTagPropagatesNetworkError(t *testing.T) {
	f := &fakeDistributor{
		errs: map[string]error{
			"docker:29-dind": errors.New("Get \"https://registry-1.docker.io/v2/\": dial tcp: connection refused"),
		},
	}
	_, _, err := ResolveTag(context.Background(), f, "29.7.2")
	if err == nil {
		t.Fatal("ResolveTag = nil error, want propagated network error")
	}
	if !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("ResolveTag error = %v, want the original network error propagated", err)
	}
	if errors.Is(err, dockerops.ErrTagNotFound) {
		t.Fatal("network error must not map to dockerops.ErrTagNotFound (Pitfall 4)")
	}
}

// TestResolveTagShortVersion: host "29" (no minor/patch) → only the major
// candidate is tried (lenient split, no synthetic .0.0 expansion).
func TestResolveTagShortVersion(t *testing.T) {
	f := &fakeDistributor{
		results: map[string]registry.DistributionInspect{
			"docker:29-dind": distResult(testDigest),
		},
	}
	tag, dig, err := ResolveTag(context.Background(), f, "29")
	if err != nil {
		t.Fatalf("ResolveTag = error %v, want nil", err)
	}
	if tag != "29" || dig != testDigest {
		t.Fatalf("ResolveTag = (%q, %q), want (%q, %q)", tag, dig, "29", testDigest)
	}
	if !equalStrings(f.calls, []string{"docker:29-dind"}) {
		t.Fatalf("chain walk inspected %v, want only [docker:29-dind]", f.calls)
	}
}

// Compile-time assertion: the production client satisfies the Distributor
// seam (ServerVersion is a thin passthrough — covered by the build).
var _ Distributor = (*client.Client)(nil)

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
