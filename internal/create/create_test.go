package create

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/registry"
	"github.com/moby/moby/client"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"dcontext/internal/dockerops"
	dctxregistry "dcontext/internal/registry"
)

const testDigest2 = "sha256:aa79d0b69e435d12b88a4fcd0e76ce1375ab11a4e0c4a3f1d5c9c8d7e6b5a4c3"

// tWriter lets the fake write cert files without threading *testing.T through
// every HostOps method; the last test is recorded and reused.
var tWriter *testing.T

// ─── fakes (PATTERNS L283-299: error-injection maps) ───

type fakeHost struct {
	sv            client.ServerVersionResult
	svErr         error
	dist          client.DistributionInspectResult
	distErr       error
	pullErr       error
	coldImage     bool
	pullSeen      bool
	pullState     dockerops.ImageState
	pullStateSeen bool
	runErr        map[string]error // keyed by container name
	rmErr         error
	exists        map[string]bool
	pulled        []string
	created       []string
	removed       []string
	events        []string
}

func (f *fakeHost) ServerVersion(context.Context) (client.ServerVersionResult, error) {
	return f.sv, f.svErr
}

func (f *fakeHost) DistributionInspect(context.Context, string) (client.DistributionInspectResult, error) {
	return f.dist, f.distErr
}

func (f *fakeHost) PullImage(_ context.Context, ref string, _ io.Writer) error {
	f.events = append(f.events, "pull:"+ref)
	f.pulled = append(f.pulled, ref)
	if f.pullErr != nil {
		return f.pullErr
	}
	f.pullSeen = true
	return nil
}

// PullImageState mirrors PullImage plus the post-pull inspect: it appends a
// distinct event, records the ref, sets pullStateSeen, and returns the fake's
// pullState. pullSeen is also set on success for the coldImage bootstrap guard
// parity (TestRunMissingImagePullsBeforeBootstrap).
func (f *fakeHost) PullImageState(_ context.Context, ref string, _ io.Writer) (dockerops.ImageState, error) {
	f.events = append(f.events, "pullstate:"+ref)
	f.pulled = append(f.pulled, ref)
	f.pullStateSeen = true
	if f.pullErr != nil {
		return dockerops.ImageState{}, f.pullErr
	}
	f.pullSeen = true // coldImage bootstrap guard parity
	return f.pullState, nil
}

// RunContainer records the requested name and returns an ID derived from it
// (bootstrap vs env), so rollback assertions can check exactly which observed
// resources were removed. For the bootstrap it ALSO writes the three client
// cert files into the /certs bind — mirroring the real bootstrap container's
// entrypoint (D-22) — so WaitForCertFiles sees them exactly when the
// bootstrap would have generated them.
func (f *fakeHost) RunContainer(_ context.Context, cfg client.ContainerCreateOptions) (string, error) {
	if f.coldImage && !f.pullSeen {
		return "", errors.New("no such image: pull required before bootstrap")
	}
	f.events = append(f.events, "run:"+cfg.Name)
	f.created = append(f.created, cfg.Name)
	if err := f.runErr[cfg.Name]; err != nil {
		return "", err
	}
	if strings.HasSuffix(cfg.Name, dockerops.ContainerBootstrapSuffix) {
		for _, b := range cfg.HostConfig.Binds {
			parts := strings.SplitN(b, ":", 3)
			if len(parts) >= 2 && parts[1] == "/certs" {
				writeClientCerts(tWriter, parts[0])
			}
		}
		return "boot-1", nil
	}
	return "env-1", nil
}

func (f *fakeHost) RemoveContainer(_ context.Context, id string) error {
	f.removed = append(f.removed, id)
	return f.rmErr
}

func (f *fakeHost) ContainerExists(_ context.Context, name string) (bool, error) {
	return f.exists[name], nil
}

type fakeCtx struct {
	exists    map[string]bool
	createErr error
	removeErr error
	created   []string
	removed   []string
}

func (f *fakeCtx) Exists(_ context.Context, name string) (bool, error) {
	return f.exists[name], nil
}

func (f *fakeCtx) Create(_ context.Context, name string, _ int, _ string) error {
	f.created = append(f.created, name)
	return f.createErr
}

func (f *fakeCtx) Remove(_ context.Context, name string) error {
	f.removed = append(f.removed, name)
	return f.removeErr
}

type fakeVerifier struct {
	version string
	driver  string
	err     error
}

func (f fakeVerifier) Verify(context.Context, int, string) (string, string, error) {
	return f.version, f.driver, f.err
}

// ─── helpers ───

// testOpts builds RunOptions with all fakes wired and defaults for the
// success path: host 29.7.2, tag docker:29.7.2-dind resolvable, waiter/verify
// pass, port fixed.
func testOpts(t *testing.T) (RunOptions, *fakeHost, *fakeCtx, *strings.Builder) {
	t.Helper()
	tWriter = t
	h := &fakeHost{
		sv:   client.ServerVersionResult{Version: "29.7.2"},
		dist: client.DistributionInspectResult{DistributionInspect: registry.DistributionInspect{Descriptor: ocispec.Descriptor{Digest: testDigest2}}},
		pullState: dockerops.ImageState{Exists: true, RepoDigests: []string{
			"ghcr.io/manprint/dind-official-full@sha256:bb80d0b69e435d12b88a4fcd0e76ce1375ab11a4e0c4a3f1d5c9c8d7e6b5a4c3",
		}},
		runErr: map[string]error{},
		exists: map[string]bool{},
	}
	c := &fakeCtx{exists: map[string]bool{}}
	var stderr strings.Builder
	opts := RunOptions{
		Stderr:    &stderr,
		Host:      h,
		Ctx:       c,
		Waiter:    waiterFunc(func(context.Context, int, string) error { return nil }),
		Verify:    fakeVerifier{version: "29.7.2", driver: "overlayfs"},
		PortAlloc: func() (int, error) { return 23999, nil },
	}
	return opts, h, c, &stderr
}

func readEnv(t *testing.T, path string) dctxregistry.Env {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read env.json: %v", err)
	}
	var env dctxregistry.Env
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatalf("parse env.json: %v", err)
	}
	return env
}

// assertRollbackState checks the D-29 contract after a failed create: env.json
// stays "creating" (never "running"), the env dir still exists, and the error
// carries the state hint.
func assertRollbackState(t *testing.T, err error, root, name string, created bool) {
	t.Helper()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "left in state 'creating'") {
		t.Fatalf("error must carry the state hint, got: %v", err)
	}
	ej := filepath.Join(root, name, "env.json")
	if created {
		if _, statErr := os.Stat(ej); statErr != nil {
			t.Fatalf("env.json must exist after write-ahead: %v", statErr)
		}
		if got := readEnv(t, ej).Status; got != "creating" {
			t.Fatalf("env.json must stay 'creating', got %q", got)
		}
	}
	if _, statErr := os.Stat(filepath.Join(root, name)); statErr != nil {
		t.Fatalf("env dir must never be deleted: %v", statErr)
	}
}

// ─── success path ───

func TestRunSuccess(t *testing.T) {
	root := t.TempDir()
	opts, h, _, stderr := testOpts(t)

	if err := Run(context.Background(), root, "testenv", opts); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	env := readEnv(t, filepath.Join(root, "testenv", "env.json"))
	if env.Status != "running" {
		t.Fatalf("status must be running, got %q", env.Status)
	}
	if env.Version != "29.7.2" {
		t.Fatalf("version must be the resolved tag, got %q", env.Version)
	}
	if env.Port != 23999 {
		t.Fatalf("port must be recorded, got %d", env.Port)
	}
	if env.Digest != testDigest2 {
		t.Fatalf("digest must be recorded, got %q", env.Digest)
	}
	// Pipeline order: resolved image pull, bootstrap (certs), then env container. The
	// bootstrap is removed NORMALLY right after cert generation (observed ID,
	// step 7) — only the env container survives.
	if got := strings.Join(h.created, ","); got != "dcontext-testenv-bootstrap,dcontext-testenv" {
		t.Fatalf("unexpected container creation order: %s", got)
	}
	if got := strings.Join(h.removed, ","); got != "boot-1" {
		t.Fatalf("only the normal bootstrap teardown expected, got %v", h.removed)
	}
	if got := strings.Join(h.pulled, ","); got != "docker:29.7.2-dind" {
		t.Fatalf("must pull the RESOLVED tag, got %v", h.pulled)
	}
	if got := strings.Join(h.events, ","); got != "pull:docker:29.7.2-dind,run:dcontext-testenv-bootstrap,run:dcontext-testenv" {
		t.Fatalf("must pull before bootstrap, got %v", got)
	}
	if !strings.Contains(stderr.String(), "environment 'testenv' ready on 127.0.0.1:23999") {
		t.Fatalf("missing success line, got: %s", stderr.String())
	}
}

// ─── custom-image path (CIM-04/CIM-05/CIM-06, D-48/D-49/D-53) ───

func TestRunCustomImageSuccess(t *testing.T) {
	root := t.TempDir()
	opts, h, _, stderr := testOpts(t)
	opts.CustomImage = "dind-official-full"
	opts.Verify = fakeVerifier{version: "29.7.2", driver: "overlayfs"}

	if err := Run(context.Background(), root, "testenv", opts); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	env := readEnv(t, filepath.Join(root, "testenv", "env.json"))
	if env.Status != "running" {
		t.Fatalf("status must be running, got %q", env.Status)
	}
	if env.Version != "29.7.2" {
		t.Fatalf("custom path must record ACTUAL env version (D-48), got %q", env.Version)
	}
	if want := "ghcr.io/manprint/dind-official-full:1.2.2"; env.Image != want {
		t.Fatalf("Image must record the full curated ref (D-53), got %q want %q", env.Image, want)
	}
	if env.Digest == "" || !strings.HasPrefix(env.Digest, "sha256:") {
		t.Fatalf("digest must be captured post-pull from RepoDigests (CIM-05), got %q", env.Digest)
	}
	// The custom pull goes through PullImageState with the FULL ref, never docker:*-dind.
	if got := strings.Join(h.pulled, ","); got != "ghcr.io/manprint/dind-official-full:1.2.2" {
		t.Fatalf("custom path must pull the curated ref as-is (CIM-04), got %v", h.pulled)
	}
	if h.pullStateSeen != true {
		t.Fatal("custom path must use PullImageState (post-pull digest)")
	}
	if !strings.Contains(stderr.String(), "environment 'testenv' ready on 127.0.0.1:23999") {
		t.Fatalf("missing success line, got: %s", stderr.String())
	}
}

// ─── custom-image regressions (D-41/D-50/D-51/D-52/D-56, CIM-07/10/14/15) ───

func TestRunDefaultPathNeverUsesPullImageState(t *testing.T) {
	root := t.TempDir()
	opts, h, _, _ := testOpts(t) // no CustomImage set

	if err := Run(context.Background(), root, "testenv", opts); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	env := readEnv(t, filepath.Join(root, "testenv", "env.json"))
	if env.Image != "" {
		t.Fatalf("default path must leave Image empty (D-53), got %q", env.Image)
	}
	if h.pullStateSeen {
		t.Fatal("default path must never call PullImageState (D-50 byte-identical)")
	}
	if env.Digest != testDigest2 {
		t.Fatalf("default digest must still come from DistributionInspect (D-50), got %q", env.Digest)
	}
	if got := strings.Join(h.pulled, ","); got != "docker:29.7.2-dind" {
		t.Fatalf("default pull must be the resolved tag (D-50), got %v", h.pulled)
	}
}

func TestRunCustomImageEmptyRepoDigestsFailsClosed(t *testing.T) {
	root := t.TempDir()
	opts, h, c, _ := testOpts(t)
	opts.CustomImage = "dind-official-full"
	h.pullState = dockerops.ImageState{Exists: true} // no RepoDigests

	err := Run(context.Background(), root, "testenv", opts)
	assertRollbackState(t, err, root, "testenv", true)
	if len(h.created) != 0 || len(c.created) != 0 {
		t.Fatalf("fail-closed must precede any container/context mutation (CIM-15), got %v %v", h.created, c.created)
	}
	ej := filepath.Join(root, "testenv", "env.json")
	if got := readEnv(t, ej); got.Status != "creating" {
		t.Fatalf("env.json must stay creating (D-29), got %q", got.Status)
	}
	if got := readEnv(t, ej); got.Digest != "" {
		t.Fatalf("no digest key may reach env.json (D-41), got %q", got.Digest)
	}
}

func TestRunCustomImageHostVersionUnreadableOmitsWarning(t *testing.T) {
	root := t.TempDir()
	opts, h, _, stderr := testOpts(t)
	opts.CustomImage = "dind-official-full"
	h.svErr = errors.New("daemon gone") // best-effort read fails

	if err := Run(context.Background(), root, "testenv", opts); err != nil {
		t.Fatalf("host-version read failure must NOT abort custom create (D-52): %v", err)
	}
	if strings.Contains(stderr.String(), "warning: env daemon version") {
		t.Fatalf("warning must be omitted when host version is unreadable, got: %s", stderr.String())
	}
	if env := readEnv(t, filepath.Join(root, "testenv", "env.json")); env.Version != "29.7.2" {
		t.Fatalf("actual env version must still be recorded (D-48), got %q", env.Version)
	}
}

func TestRunCustomImageWarningOnMismatch(t *testing.T) {
	root := t.TempDir()
	opts, h, _, stderr := testOpts(t)
	opts.CustomImage = "dind-official-full"
	opts.Verify = fakeVerifier{version: "29.7.2", driver: "overlayfs"}
	h.sv = client.ServerVersionResult{Version: "20.10.0"}

	if err := Run(context.Background(), root, "testenv", opts); err != nil {
		t.Fatalf("mismatch must be a warning, not an error (D-51): %v", err)
	}
	if !strings.Contains(stderr.String(), "warning: env daemon version 29.7.2 does not match host 20.10.0 (recorded actual)") {
		t.Fatalf("missing mismatch warning, got: %s", stderr.String())
	}
	if env := readEnv(t, filepath.Join(root, "testenv", "env.json")); env.Version != "29.7.2" {
		t.Fatalf("custom env must record ACTUAL version (D-48), got %q", env.Version)
	}
}

func TestRunRevalidatesCustomImageAtTop(t *testing.T) {
	root := t.TempDir()
	opts, h, c, _ := testOpts(t)
	opts.CustomImage = "bogus-image"

	err := Run(context.Background(), root, "testenv", opts)
	if err == nil || !strings.Contains(err.Error(), "invalid custom image") {
		t.Fatalf("Run must re-validate CustomImage (D-56), got %v", err)
	}
	if len(h.events) != 0 || len(c.created) != 0 {
		t.Fatalf("no daemon/mutation before validation, got %v %v", h.events, c.created)
	}
}

// ─── failure injection per pipeline step (D-28..D-31) ───

func TestRunFailContextCreate(t *testing.T) {
	root := t.TempDir()
	opts, h, c, _ := testOpts(t)
	c.createErr = errors.New("boom")

	err := Run(context.Background(), root, "testenv", opts)
	assertRollbackState(t, err, root, "testenv", true)
	// Bootstrap succeeded (certs generated, torn down normally); context
	// create failed → only the context would need rollback, but it was never
	// created (ctxCreated=false) → nothing more to remove.
	if got := strings.Join(h.removed, ","); got != "boot-1" {
		t.Fatalf("only the normal bootstrap teardown expected, got %v", h.removed)
	}
	if len(c.removed) != 0 {
		t.Fatalf("no context removal expected (never created), got %v", c.removed)
	}
	if len(h.created) != 1 {
		t.Fatalf("only the bootstrap container expected, got %v", h.created)
	}
}

func TestRunFailPull(t *testing.T) {
	root := t.TempDir()
	opts, h, c, _ := testOpts(t)
	h.pullErr = errors.New("registry down")

	err := Run(context.Background(), root, "testenv", opts)
	assertRollbackState(t, err, root, "testenv", true)
	// Pull fails before bootstrap/context creation, so no observed resources
	// are eligible for rollback.
	if len(h.removed) != 0 {
		t.Fatalf("no container removals expected, got %v", h.removed)
	}
	if len(c.removed) != 0 {
		t.Fatalf("no context removal expected, got %v", c.removed)
	}
	if got := strings.Join(h.created, ","); got != "" {
		t.Fatalf("pull failure must precede bootstrap, got %v", h.created)
	}
	if got := strings.Join(h.pulled, ","); got != "docker:29.7.2-dind" || strings.Contains(got, "latest") {
		t.Fatalf("pull failure must use only resolved non-latest reference, got %v", h.pulled)
	}
	if env := readEnv(t, filepath.Join(root, "testenv", "env.json")); env.Version != "29.7.2" || env.Digest != testDigest2 {
		t.Fatalf("write-ahead must retain resolved pairing, got version=%q digest=%q", env.Version, env.Digest)
	}
}

func TestRunMissingImagePullsBeforeBootstrap(t *testing.T) {
	root := t.TempDir()
	opts, h, c, _ := testOpts(t)
	h.coldImage = true

	if err := Run(context.Background(), root, "testenv", opts); err != nil {
		t.Fatalf("cold-host create failed after pull: %v", err)
	}
	if got := strings.Join(h.events, ","); got != "pull:docker:29.7.2-dind,run:dcontext-testenv-bootstrap,run:dcontext-testenv" {
		t.Fatalf("cold-host image ordering must be deterministic, got %v", got)
	}
	if len(c.created) != 1 || c.created[0] != "testenv" {
		t.Fatalf("context creation must remain after bootstrap, got %v", c.created)
	}
	if len(c.removed) != 0 {
		t.Fatalf("successful cold-host create must not roll back context, got %v", c.removed)
	}
	if got := strings.Join(h.removed, ","); got != "boot-1" {
		t.Fatalf("bootstrap ownership cleanup mismatch, got %v", h.removed)
	}
	if env := readEnv(t, filepath.Join(root, "testenv", "env.json")); env.Status != "running" {
		t.Fatalf("cold-host create must reach running state, got %q", env.Status)
	}
}

func TestRunFailBootstrapCreate(t *testing.T) {
	root := t.TempDir()
	opts, h, c, _ := testOpts(t)
	h.runErr["dcontext-testenv-bootstrap"] = errors.New("name collision")

	err := Run(context.Background(), root, "testenv", opts)
	assertRollbackState(t, err, root, "testenv", true)
	// Bootstrap never started (no ID observed) and the context is only
	// created AFTER certs (step 8) — nothing owned this run, nothing removed.
	if len(h.removed) != 0 {
		t.Fatalf("no container removals expected, got %v", h.removed)
	}
	if len(c.removed) != 0 {
		t.Fatalf("no context removal expected (created after bootstrap), got %v", c.removed)
	}
}

func TestRunFailEnvContainerCreate(t *testing.T) {
	root := t.TempDir()
	opts, h, c, _ := testOpts(t)
	h.runErr["dcontext-testenv"] = errors.New("create conflict")

	err := Run(context.Background(), root, "testenv", opts)
	assertRollbackState(t, err, root, "testenv", true)
	// Bootstrap succeeded and was torn down normally; the env container
	// failed to start → no env ID observed → rollback removes the context.
	if got := strings.Join(h.removed, ","); got != "boot-1" {
		t.Fatalf("only the normal bootstrap teardown expected, got %v", h.removed)
	}
	if got := strings.Join(c.removed, ","); got != "dcontext-testenv" {
		t.Fatalf("context must be removed, got %v", c.removed)
	}
}

func TestRunFailWaitReady(t *testing.T) {
	root := t.TempDir()
	opts, h, c, _ := testOpts(t)
	opts.Waiter = waiterFunc(func(context.Context, int, string) error { return errors.New("tls handshake failed") })

	err := Run(context.Background(), root, "testenv", opts)
	assertRollbackState(t, err, root, "testenv", true)
	// Bootstrap torn down normally; env container OBSERVED then rolled back;
	// context rolled back.
	if got := strings.Join(h.removed, ","); got != "boot-1,env-1" {
		t.Fatalf("expected bootstrap teardown then env rollback, got %v", h.removed)
	}
	if got := strings.Join(c.removed, ","); got != "dcontext-testenv" {
		t.Fatalf("context must be removed, got %v", c.removed)
	}
}

// ─── pairing + driver paths (D-26/A4, Pitfall 5) ───

func TestRunPairingMismatchWarnsAndRecordsActual(t *testing.T) {
	root := t.TempDir()
	opts, _, _, stderr := testOpts(t)
	opts.Verify = fakeVerifier{version: "28.0.0", driver: "overlayfs"}

	if err := Run(context.Background(), root, "testenv", opts); err != nil {
		t.Fatalf("mismatch must be a warning, not an error: %v", err)
	}
	env := readEnv(t, filepath.Join(root, "testenv", "env.json"))
	if env.Status != "running" {
		t.Fatalf("status must be running, got %q", env.Status)
	}
	if env.Version != "28.0.0" {
		t.Fatalf("ACTUAL env version must be recorded on mismatch (A4), got %q", env.Version)
	}
	if !strings.Contains(stderr.String(), "warning: env daemon version 28.0.0 does not match host 29.7.2 (recorded actual)") {
		t.Fatalf("missing mismatch warning, got: %s", stderr.String())
	}
}

func TestRunVfsWarning(t *testing.T) {
	root := t.TempDir()
	opts, _, _, stderr := testOpts(t)
	opts.Verify = fakeVerifier{version: "29.7.2", driver: "vfs"}

	if err := Run(context.Background(), root, "testenv", opts); err != nil {
		t.Fatalf("vfs must be a warning, not an error: %v", err)
	}
	if !strings.Contains(stderr.String(), "warning: storage driver is vfs — degraded performance") {
		t.Fatalf("missing vfs warning, got: %s", stderr.String())
	}
}

// ─── pre-checks: no mutation on existing resources (D-31/A2) ───

func TestRunPrecheckEnvDirExists(t *testing.T) {
	root := t.TempDir()
	opts, h, c, _ := testOpts(t)
	if err := os.MkdirAll(filepath.Join(root, "testenv"), 0o700); err != nil {
		t.Fatal(err)
	}

	err := Run(context.Background(), root, "testenv", opts)
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected already-exists error, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "testenv", "env.json")); !os.IsNotExist(statErr) {
		t.Fatal("env.json must NOT be written before pre-checks pass")
	}
	if len(h.created) != 0 || len(h.pulled) != 0 || len(c.created) != 0 {
		t.Fatalf("no mutation expected, got containers=%v pulls=%v contexts=%v", h.created, h.pulled, c.created)
	}
}

func TestRunPrecheckContainerExists(t *testing.T) {
	root := t.TempDir()
	opts, h, c, _ := testOpts(t)
	h.exists["dcontext-testenv"] = true

	err := Run(context.Background(), root, "testenv", opts)
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected already-exists error, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "testenv", "env.json")); !os.IsNotExist(statErr) {
		t.Fatal("env.json must NOT be written before pre-checks pass")
	}
	if len(c.created) != 0 {
		t.Fatalf("no context create expected, got %v", c.created)
	}
}

// A bootstrap container left by an interrupted custom-image create would make
// the later bootstrap RunContainer fail after the env dir and pull happened.
func TestRunPrecheckBootstrapContainerExists(t *testing.T) {
	root := t.TempDir()
	opts, h, c, _ := testOpts(t)
	h.exists["dcontext-testenv"+dockerops.ContainerBootstrapSuffix] = true

	err := Run(context.Background(), root, "testenv", opts)
	if err == nil || !strings.Contains(err.Error(), "already exists") ||
		!strings.Contains(err.Error(), "dcontext-testenv"+dockerops.ContainerBootstrapSuffix) {
		t.Fatalf("expected bootstrap already-exists error, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "testenv")); !os.IsNotExist(statErr) {
		t.Fatal("env dir must NOT be created before pre-checks pass")
	}
	if len(h.created) != 0 || len(h.pulled) != 0 || len(c.created) != 0 {
		t.Fatalf("no mutation expected, got containers=%v pulls=%v contexts=%v", h.created, h.pulled, c.created)
	}
}

func TestRunPrecheckContextExists(t *testing.T) {
	root := t.TempDir()
	opts, h, c, _ := testOpts(t)
	c.exists["dcontext-testenv"] = true

	err := Run(context.Background(), root, "testenv", opts)
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected already-exists error, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "testenv", "env.json")); !os.IsNotExist(statErr) {
		t.Fatal("env.json must NOT be written before pre-checks pass")
	}
	if len(h.created) != 0 || len(h.pulled) != 0 {
		t.Fatalf("no container/pull mutation expected, got %v %v", h.created, h.pulled)
	}
}
