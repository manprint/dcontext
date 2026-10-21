package create

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/moby/moby/client"

	"dcontext/internal/dockerops"
	"dcontext/internal/registry"
)

// RunOptions carries the writer seam and the dependency interfaces of the
// create pipeline (consumer-side seams, PATTERNS L86): production wires
// dockerops.Host + the contextops package functions; tests inject fakes with
// error maps. Stderr is the ONLY output channel — stdout stays pure.
type RunOptions struct {
	// Stderr receives progress, warnings, hints and the success line.
	Stderr io.Writer
	// Host is the host-daemon surface: version, manifest inspect, pull,
	// container lifecycle, container existence.
	Host HostOps
	// Ctx is the docker context-store surface (re-exec).
	Ctx CtxOps
	// Waiter polls the env daemon until TLS-ready (D-25).
	Waiter Waiter
	// Verify performs the post-boot pairing + driver check over TLS (D-26).
	Verify Verifier
	// PortAlloc allocates the env loopback port (D-20); defaults to
	// AllocatePort.
	PortAlloc func() (int, error)
	// PortReserve optionally allocates and holds a cross-process port
	// reservation through the daemon bind handoff.
	PortReserve func() (int, func(), error)
	// CustomImage selects a curated image by name instead of the
	// host-version-paired dind image (D-55). Empty = default path.
	CustomImage string
}

// HostOps is the host-daemon surface the create pipeline needs. dockerops.Host
// implements it in production (pinned socket, SEC-03).
type HostOps interface {
	ServerVersion(ctx context.Context) (client.ServerVersionResult, error)
	DistributionInspect(ctx context.Context, ref string) (client.DistributionInspectResult, error)
	PullImage(ctx context.Context, ref string, w io.Writer) error
	PullImageState(ctx context.Context, ref string, w io.Writer) (dockerops.ImageState, error)
	RunContainer(ctx context.Context, cfg client.ContainerCreateOptions) (string, error)
	RemoveContainer(ctx context.Context, id string) error
	ContainerExists(ctx context.Context, name string) (bool, error)
}

// CtxOps is the docker context-store surface. Implemented over the
// contextops package functions by the command layer (re-exec, D-16).
type CtxOps interface {
	Exists(ctx context.Context, name string) (bool, error)
	Create(ctx context.Context, name string, port int, certDir string) error
	Remove(ctx context.Context, name string) error
}

// Waiter polls the env daemon endpoint until it answers (D-25). WaitReady is
// the production implementation.
type Waiter interface {
	WaitReady(ctx context.Context, port int, certDir string) error
}

// Verifier re-verifies pairing after boot (D-26, A4): the env daemon version
// and storage driver, read over an explicit TLS client (env-immune — never
// re-exec, RESEARCH Anti-Pattern).
type Verifier interface {
	Verify(ctx context.Context, port int, certDir string) (version string, driver string, err error)
}

// waiterFunc adapts a function to the Waiter interface.
type waiterFunc func(ctx context.Context, port int, certDir string) error

func (f waiterFunc) WaitReady(ctx context.Context, port int, certDir string) error {
	return f(ctx, port, certDir)
}

// tlsVerifier is the production Verifier: TLS client + EnvServerVersion +
// EnvInfo (dockerops, never prints).
type tlsVerifier struct{}

func (tlsVerifier) Verify(ctx context.Context, port int, certDir string) (string, string, error) {
	c, err := EnvClient(port, certDir)
	if err != nil {
		return "", "", err
	}
	// Close the per-verification TLS transport; the env client is not shared.
	defer c.Close()
	v, err := dockerops.EnvServerVersion(ctx, c)
	if err != nil {
		return "", "", err
	}
	info, err := dockerops.EnvInfo(ctx, c)
	if err != nil {
		return "", "", err
	}
	return v, info.Driver, nil
}

// resolverDistributor adapts HostOps (DistributionInspect(ctx, ref)) to the
// Distributor shape ResolveTag consumes (with options).
type resolverDistributor struct{ h HostOps }

func (d resolverDistributor) DistributionInspect(ctx context.Context, ref string, _ client.DistributionInspectOptions) (client.DistributionInspectResult, error) {
	return d.h.DistributionInspect(ctx, ref)
}

func (o RunOptions) withDefaults() RunOptions {
	if o.Stderr == nil {
		o.Stderr = io.Discard
	}
	if o.PortAlloc == nil {
		o.PortAlloc = AllocatePort
	}
	if o.Waiter == nil {
		o.Waiter = waiterFunc(WaitReady)
	}
	if o.Verify == nil {
		o.Verify = tlsVerifier{}
	}
	return o
}

// stateHint is the D-29 recovery hint carried by every rollback error: the
// env dir is never deleted (D-13/D-29 one-way) and env.json stays "creating".
const stateHint = "left in state 'creating' (data preserved — inspect with 'docker dcontext list', clean up with 'docker dcontext remove')"

// rollbackTimeout bounds the create teardown (container and context removal).
const rollbackTimeout = 2 * time.Minute

// Run executes the full create pipeline (RESEARCH architecture diagram,
// L139-195) in the locked D-28 write-ahead order. It returns an error on any
// failure; after the env.json(creating) write, every failure path rolls back
// ONLY the resources this run observed creating (ownership-aware, Pitfall 6).
func Run(ctx context.Context, root, name string, opts RunOptions) error {
	opts = opts.withDefaults()

	// 1. Validation first — before ANY state mutation (D-31). Custom-image
	// name first (D-57: cheap, no daemon), then env name.
	if opts.CustomImage != "" {
		if err := ValidateCustomImage(opts.CustomImage); err != nil {
			return err
		}
	}
	if err := ValidateName(name); err != nil {
		return err
	}

	envDir := filepath.Join(root, name)
	ctxName := "dcontext-" + name

	// 2. Pre-checks, no mutation (D-31/A2): existing env dir, container or
	// context → hard error before WriteEnv.
	if _, err := os.Stat(envDir); err == nil {
		return fmt.Errorf("environment '%s' already exists", name)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("check environment '%s': %w", name, err)
	}
	// The bootstrap name is checked too: an interrupted create can leave
	// dcontext-<name>-bootstrap behind, and finding it only at step 7 would
	// fail after the write-ahead record and the image pull.
	for _, container := range []string{ctxName, ctxName + dockerops.ContainerBootstrapSuffix} {
		exists, err := opts.Host.ContainerExists(ctx, container)
		if err != nil {
			return fmt.Errorf("check container '%s': %w", container, err)
		}
		if exists {
			return fmt.Errorf("container '%s' already exists (clean up with 'docker dcontext remove --force %s')", container, name)
		}
	}
	ok, err := opts.Ctx.Exists(ctx, ctxName)
	if err != nil {
		return fmt.Errorf("check context '%s': %w", ctxName, err)
	}
	if ok {
		return fmt.Errorf("context '%s' already exists", ctxName)
	}

	// 3. Resolution branch (D-49/D-50): custom path uses the curated ref
	// as-is (no host-version chain, no daemon contact at resolution);
	// default path keeps the host-version chain, byte-identical.
	var imageRef string
	digest := ""
	hostVersion := "" // default path only; custom path re-reads best-effort at step 11
	var tag string    // default path only; custom path records the actual env version
	custom := opts.CustomImage != ""
	if custom {
		ref, ok := CustomImageRef(opts.CustomImage)
		if !ok {
			return ValidateCustomImage(opts.CustomImage) // D-56 defense in depth; unreachable after top-of-Run check
		}
		imageRef = ref
	} else {
		sv, err := opts.Host.ServerVersion(ctx)
		if err != nil {
			return fmt.Errorf("read host version: %w", err)
		}
		hostVersion = sv.Version
		tag, digest, err = ResolveTag(ctx, resolverDistributor{opts.Host}, hostVersion)
		if err != nil {
			return err
		}
		imageRef = "docker:" + tag + "-dind"
	}

	// 4. Allocate the loopback port (D-20). Production callers hold a
	// cross-process reservation until the daemon has claimed the port.
	var port int
	var releasePort func()
	if opts.PortReserve != nil {
		port, releasePort, err = opts.PortReserve()
	} else {
		port, err = opts.PortAlloc()
	}
	if err != nil {
		return err
	}
	if releasePort != nil {
		defer releasePort()
	}

	certDir := filepath.Join(envDir, "certs")
	dataDir := filepath.Join(envDir, "data")

	// 5. Write-ahead (D-28): env.json(creating) precedes EVERY external
	// mutation. The env dir is created here and is NEVER deleted afterwards
	// (D-13/D-29 one-way). On the custom path the creating record intentionally
	// carries Image but not Version/Digest (D-53/D-41); recovery tooling must
	// treat a "creating" env with absent Version as a normal custom-path
	// transient, not a corrupted record (IN-06).
	if err := os.MkdirAll(envDir, 0o700); err != nil {
		return fmt.Errorf("create environment dir: %w", err)
	}
	env := registry.Env{
		SchemaVersion: registry.EnvSchemaVersion,
		Name:          name,
		CreatedAt:     time.Now().UTC(),
		Status:        "creating",
		Port:          port,
	}
	if custom {
		// D-53: the curated full ref is recorded at construction. Version and
		// Digest stay ABSENT in the transient creating write (omitempty; D-41
		// — no empty string, no placeholder; both are filled post-pull/
		// post-verify). JSON field order is defined by the struct, so the
		// default path below stays byte-identical to today.
		env.Image = imageRef
	} else {
		env.Version = tag
		env.Digest = digest
	}
	if err := registry.WriteEnv(filepath.Join(envDir, "env.json"), env); err != nil {
		return fmt.Errorf("write env.json: %w", err)
	}

	// Ownership records for rollback: only these may be torn down, and only
	// in reverse creation order (D-29/Pitfall 6).
	var bootID, envID string
	ctxCreated := false

	rollback := func(cause error) error {
		// Teardown must outlive an interrupted command (Ctrl-C cancels ctx):
		// a cancelled context would fail every removal and orphan the
		// privileged containers this run started.
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
		defer cancel()
		var teardown []string
		if envID != "" {
			if err := opts.Host.RemoveContainer(rctx, envID); err != nil {
				teardown = append(teardown, fmt.Sprintf("remove env container: %v", err))
			}
		}
		if bootID != "" {
			if err := opts.Host.RemoveContainer(rctx, bootID); err != nil {
				teardown = append(teardown, fmt.Sprintf("remove bootstrap container: %v", err))
			}
		}
		if ctxCreated {
			if err := opts.Ctx.Remove(rctx, ctxName); err != nil {
				teardown = append(teardown, fmt.Sprintf("remove context: %v", err))
			}
		}
		cleanup := "none"
		if len(teardown) > 0 {
			cleanup = strings.Join(teardown, "; ")
		}
		return fmt.Errorf("create failed: %v; cleanup: %s — environment '%s' %s", cause, cleanup, name, stateHint)
	}

	// 6. Pull the RESOLVED dind image before any container mutation (D-28,
	// D-35 — never latest). ContainerCreate does not pull absent images, so
	// this explicit pull must precede the bootstrap image use. Progress goes to
	// stderr to preserve stdout purity.
	if custom {
		// D-49: post-pull digest capture from the pulled artifact's
		// RepoDigests. PullImageState = PullImage + InspectImage (the extra
		// inspect stays off the default path — D-50). A pull yielding no
		// RepoDigests fails closed BEFORE any container mutation (D-41: an
		// empty digest must never reach env.json).
		state, err := opts.Host.PullImageState(ctx, imageRef, opts.Stderr)
		if err != nil {
			return rollback(fmt.Errorf("pull %s: %w", imageRef, err))
		}
		d, ok := repoDigestOf(state.RepoDigests)
		if !ok {
			// D-41: fail closed — empty digest must not reach env.json.
			return rollback(fmt.Errorf("pull %s: no sha256 digest captured (RepoDigests %v)", imageRef, state.RepoDigests))
		}
		digest = d
		env.Digest = digest
		// D-28/D-41 resolution: persist the digest immediately while still
		// "creating" — a crash after the pull leaves a digest-carrying record;
		// the empty-digest invariant never reaches env.json.
		if err := registry.WriteEnv(filepath.Join(envDir, "env.json"), env); err != nil {
			return rollback(fmt.Errorf("write env.json: %w", err))
		}
	} else {
		if err := opts.Host.PullImage(ctx, imageRef, opts.Stderr); err != nil {
			return rollback(fmt.Errorf("pull %s: %w", imageRef, err))
		}
	}

	// 7. Bootstrap certs FIRST (D-22, Pattern 1): the official entrypoint
	// generates the TLS material into <env>/certs (~1-2s). The CLI context
	// create (step 8) READS the cert files, so they must exist before it
	// (verified: dead endpoint ok, missing files fail) — the bootstrap is the
	// D-28 "context before real container" order with the D-22 mechanism
	// inserted ahead of it. Wait for all three client files (Pitfall 3), then
	// remove the bootstrap by its OBSERVED ID.
	bootID, err = opts.Host.RunContainer(ctx, dockerops.BootstrapContainerConfig(ctxName+dockerops.ContainerBootstrapSuffix, imageRef, certDir))
	if err != nil {
		return rollback(fmt.Errorf("start bootstrap container: %w", err))
	}
	if err := dockerops.WaitForCertFiles(ctx, certDir); err != nil {
		return rollback(fmt.Errorf("bootstrap cert generation: %w", err))
	}
	if err := opts.Host.RemoveContainer(ctx, bootID); err != nil {
		return rollback(fmt.Errorf("remove bootstrap container: %w", err))
	}
	bootID = "" // removed — no longer owned by this run

	// 8. Context create with TLS cert paths (D-23). The cert files now exist;
	// the endpoint may not be reachable yet (context create accepts dead
	// endpoints, verified); reachability is proven later by wait-ready (D-24).
	if err := opts.Ctx.Create(ctx, name, port, certDir); err != nil {
		return rollback(fmt.Errorf("context create: %w", err))
	}
	ctxCreated = true

	// 9. Real env container: privileged, host network, data+certs binds,
	// explicit dockerd CMD on 127.0.0.1:<port> ONLY (SEC-02).
	envID, err = opts.Host.RunContainer(ctx, dockerops.EnvContainerConfig(ctxName, imageRef, dataDir, certDir, port))
	if err != nil {
		return rollback(fmt.Errorf("start environment container: %w", err))
	}

	// 10. Wait-ready (D-25): TLS ping until the daemon answers or 60s pass.
	if err := opts.Waiter.WaitReady(ctx, port, certDir); err != nil {
		return rollback(err)
	}

	// 11. Pairing re-verify + storage driver + commit (D-26, A4).
	envVersion, driver, err := opts.Verify.Verify(ctx, port, certDir)
	if err != nil {
		return rollback(fmt.Errorf("verify environment: %w", err))
	}
	recordedVersion := envVersion
	if !custom {
		recordedVersion = tag
	}
	if custom {
		// D-52: best-effort host read — failure omits the warning, never aborts.
		if sv, err := opts.Host.ServerVersion(ctx); err == nil {
			if sv.Version != envVersion {
				fmt.Fprintf(opts.Stderr, "warning: env daemon version %s does not match host %s (recorded actual)\n", envVersion, sv.Version)
			}
		}
	} else if envVersion != hostVersion {
		fmt.Fprintf(opts.Stderr, "warning: env daemon version %s does not match host %s (recorded actual)\n", envVersion, hostVersion)
		recordedVersion = envVersion
	}
	if driver == "vfs" {
		// D-26/D-27: warn on vfs ONLY — never assert overlay2 (Pitfall 5).
		fmt.Fprintln(opts.Stderr, "warning: storage driver is vfs — degraded performance")
	}
	env.Version = recordedVersion
	env.Status = "running"
	if err := registry.WriteEnv(filepath.Join(envDir, "env.json"), env); err != nil {
		return rollback(fmt.Errorf("write env.json: %w", err))
	}

	// 12. Success line (stderr; stdout stays pure).
	fmt.Fprintf(opts.Stderr, "environment '%s' ready on 127.0.0.1:%d (version %s, digest %.12s…)\n", name, port, recordedVersion, digest)
	return nil
}

// repoDigestOf returns the first RepoDigests entry's digest suffix
// ("ref@sha256:…" → "sha256:…"). ok=false when no entry carries a digest.
// The suffix form matches import's verifyImageState contract
// (candidate == digest || strings.HasSuffix(candidate, "@"+digest)).
// Only sha256 digests are accepted (CIM-05: RepoDigests carry the OCI
// digest format); a bare digest (no "@") or a non-sha256 prefix fails
// closed rather than persisting a bogus digest.
func repoDigestOf(rd []string) (string, bool) {
	for _, candidate := range rd {
		if _, d, ok := strings.Cut(candidate, "@"); ok && d != "" && strings.HasPrefix(d, "sha256:") {
			return d, true
		}
	}
	return "", false
}
