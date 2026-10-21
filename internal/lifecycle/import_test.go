package lifecycle

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/moby/moby/client"

	"dcontext/internal/archive"
	"dcontext/internal/dockerops"
	"dcontext/internal/registry"
)

type importExtractorFake struct {
	calls int
	err   error
}

func (f *importExtractorFake) ExtractEnvironment(_ context.Context, _ *os.File, stage string) error {
	f.calls++
	if f.err != nil {
		return f.err
	}
	return os.MkdirAll(filepath.Join(stage, "demo"), 0o700)
}

type importHostFake struct {
	lifecycleHostFake
	images       []dockerops.ImageState
	pulled       dockerops.ImageState
	imageErr     error
	pullErr      error
	available    bool
	removedImage []string
	created      []string
	runErr       error
	onRun        func()
	// pulls overrides pulled per reference; pulledRefs and runImages record
	// which references were pulled and which image each container ran.
	pulls      map[string]dockerops.ImageState
	pulledRefs []string
	runImages  []string
}

func (f *importHostFake) InspectImage(context.Context, string) (dockerops.ImageState, error) {
	if len(f.images) == 0 {
		return dockerops.ImageState{}, f.imageErr
	}
	state := f.images[0]
	f.images = f.images[1:]
	return state, nil
}
func (f *importHostFake) PullImageState(_ context.Context, ref string, _ io.Writer) (dockerops.ImageState, error) {
	f.pulledRefs = append(f.pulledRefs, ref)
	if f.pullErr != nil {
		return dockerops.ImageState{}, f.pullErr
	}
	if state, ok := f.pulls[ref]; ok {
		return state, nil
	}
	return f.pulled, nil
}
func (f *importHostFake) ImageAvailable(context.Context, string) (bool, error) {
	return f.available, nil
}
func (f *importHostFake) RemoveImage(_ context.Context, id string) error {
	f.removedImage = append(f.removedImage, id)
	return nil
}
func (f *importHostFake) RunContainer(_ context.Context, cfg client.ContainerCreateOptions) (string, error) {
	f.created = append(f.created, cfg.Name)
	if cfg.Config != nil {
		f.runImages = append(f.runImages, cfg.Config.Image)
	}
	if f.onRun != nil {
		f.onRun()
	}
	if f.runErr != nil {
		return "", f.runErr
	}
	return "new-container", nil
}

type importCtxFake struct {
	lifecycleContextFake
	exists    bool
	createErr error
	created   []string
	ports     []int
	removeErr error
	// removeCtxErr records the context state each Remove ran under, proving
	// rollback is not handed an already-cancelled command context.
	removeCtxErr []error
}

func (f *importCtxFake) Exists(context.Context, string) (bool, error) { return f.exists, nil }
func (f *importCtxFake) Create(_ context.Context, name string, port int, _ string) error {
	f.created = append(f.created, name)
	f.ports = append(f.ports, port)
	return f.createErr
}
func (f *importCtxFake) Remove(ctx context.Context, name string) error {
	f.removeCalls = append(f.removeCalls, name)
	f.removeCtxErr = append(f.removeCtxErr, ctx.Err())
	return f.removeErr
}

type permissiveSpaceChecker struct{}

func (permissiveSpaceChecker) Check(string, int64) error { return nil }

func validImportSource(t *testing.T, name string) *ImportSource {
	t.Helper()
	return validImportSourceWithDigest(t, name, "sha256:good")
}

func validImportSourceWithDigest(t *testing.T, name, digest string) *ImportSource {
	t.Helper()
	var compressed bytes.Buffer
	enc, err := zstd.NewWriter(&compressed)
	if err != nil {
		t.Fatal(err)
	}
	tarWriter := tar.NewWriter(enc)
	env := registry.Env{SchemaVersion: registry.EnvSchemaVersion, Name: name, Version: "29.7.2", Digest: digest, Port: 23999}
	envBytes, _ := json.Marshal(env)
	if err := tarWriter.WriteHeader(&tar.Header{Name: name + "/", Typeflag: tar.TypeDir, Mode: 0o700}); err != nil {
		t.Fatal(err)
	}
	if err := tarWriter.WriteHeader(&tar.Header{Name: name + "/env.json", Typeflag: tar.TypeReg, Mode: 0o600, Size: int64(len(envBytes))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tarWriter.Write(envBytes); err != nil {
		t.Fatal(err)
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	file, err := os.CreateTemp(t.TempDir(), "archive-*.tar.zst")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(compressed.Bytes()); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	source, err := SpoolImport(file, "")
	_ = file.Close()
	if err != nil {
		t.Fatal(err)
	}
	return source
}

func TestSpoolImportRejectsNonRegularAndBindsImmutableBytes(t *testing.T) {
	dir := t.TempDir()
	inputDir := filepath.Join(dir, "directory")
	if err := os.Mkdir(inputDir, 0o700); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(inputDir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = SpoolImport(file, "")
	_ = file.Close()
	if err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("expected regular-file error, got %v", err)
	}
}

func TestImportNormalCollisionDoesNotExtractOrMutate(t *testing.T) {
	clearLifecycleEnv(t)
	source := validImportSource(t, "demo")
	defer source.Close()
	root := t.TempDir()
	exportEnv(t, root, "demo", registry.Env{Name: "demo", SchemaVersion: registry.EnvSchemaVersion})
	extractor := &importExtractorFake{}
	host := &importHostFake{lifecycleHostFake: lifecycleHostFake{}, available: true}
	ctxOps := &importCtxFake{exists: true}
	err := Import(context.Background(), root, source, false, RunOptions{Host: host, Ctx: ctxOps, Extractor: extractor, Space: permissiveSpaceChecker{}})
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected collision error, got %v", err)
	}
	if extractor.calls != 0 || len(host.created) != 0 || len(ctxOps.created) != 0 {
		t.Fatalf("collision mutated resources: extract=%d containers=%v contexts=%v", extractor.calls, host.created, ctxOps.created)
	}
}

func TestImportNormalStagesAndRollsBackOwnedResources(t *testing.T) {
	clearLifecycleEnv(t)
	source := validImportSource(t, "demo")
	defer source.Close()
	root := t.TempDir()
	extractor := &importExtractorFake{}
	host := &importHostFake{lifecycleHostFake: lifecycleHostFake{}, available: true, images: []dockerops.ImageState{{Exists: true, ID: "image", RepoTags: []string{"docker:29.7.2-dind"}, RepoDigests: []string{"docker@sha256:good"}, Available: true}}, runErr: errors.New("start")}
	ctxOps := &importCtxFake{}
	err := Import(context.Background(), root, source, false, RunOptions{Host: host, Ctx: ctxOps, Extractor: extractor, Space: permissiveSpaceChecker{}})
	if err == nil || !strings.Contains(err.Error(), "rollback") {
		t.Fatalf("expected rollback error, got %v", err)
	}
	if len(host.created) != 1 || len(host.removeCalls) != 0 || len(ctxOps.created) != 1 {
		t.Fatalf("unexpected normal import journal: containers=%v removes=%v contexts=%v", host.created, host.removeCalls, ctxOps.created)
	}
	if pathExists(filepath.Join(root, "demo")) {
		t.Fatalf("normal import rollback must remove new live directory")
	}
}

func TestImportGuardPrecedesArchiveRead(t *testing.T) {
	t.Setenv("DOCKER_HOST", "unix:///tmp/secret.sock")
	root := t.TempDir()
	err := Import(context.Background(), root, &ImportSource{}, false, RunOptions{})
	if err == nil || !strings.Contains(err.Error(), "DOCKER_HOST") {
		t.Fatalf("expected guard error, got %v", err)
	}
}

func TestImportImageMismatchLeavesOldResourcesUntouched(t *testing.T) {
	clearLifecycleEnv(t)
	source := validImportSource(t, "demo")
	defer source.Close()
	root := t.TempDir()
	exportEnv(t, root, "demo", registry.Env{Name: "demo", SchemaVersion: registry.EnvSchemaVersion})
	host := &importHostFake{lifecycleHostFake: lifecycleHostFake{state: dockerops.ContainerState{Exists: true, Running: false}}, available: true, images: []dockerops.ImageState{{Exists: true, ID: "image", RepoTags: []string{"docker:29.7.2-dind"}, RepoDigests: []string{"docker@sha256:wrong"}, Available: true}}}
	ctxOps := &importCtxFake{}
	extractor := &importExtractorFake{}
	err := Import(context.Background(), root, source, true, RunOptions{Host: host, Ctx: ctxOps, Extractor: extractor, Space: permissiveSpaceChecker{}})
	if err == nil || !strings.Contains(err.Error(), "digest mismatch") {
		t.Fatalf("expected digest mismatch, got %v", err)
	}
	if len(host.stopCalls) != 0 || len(host.removeCalls) != 0 || len(ctxOps.removeCalls) != 0 || extractor.calls != 0 {
		t.Fatalf("image preflight mutated old resources: stops=%v removes=%v contexts=%v extract=%d", host.stopCalls, host.removeCalls, ctxOps.removeCalls, extractor.calls)
	}
}

func TestForceImportSwitchesAwayBeforeOldRemoval(t *testing.T) {
	clearLifecycleEnv(t)
	source := validImportSource(t, "demo")
	defer source.Close()
	root := t.TempDir()
	exportEnv(t, root, "demo", registry.Env{Name: "demo", SchemaVersion: registry.EnvSchemaVersion, Status: "stopped", PreviousContext: "default"})
	host := &importHostFake{lifecycleHostFake: lifecycleHostFake{state: dockerops.ContainerState{Exists: true, Running: false}}, available: true, images: []dockerops.ImageState{{Exists: true, ID: "image", RepoTags: []string{"docker:29.7.2-dind"}, RepoDigests: []string{"docker@sha256:good"}, Available: true}}}
	ctxOps := &importCtxFake{lifecycleContextFake: lifecycleContextFake{current: "dcontext-demo", useErr: map[string]error{}}}
	ctxOps.exists = true
	ctxOps.createErr = errors.New("new context")
	err := Import(context.Background(), root, source, true, RunOptions{Host: host, Ctx: ctxOps, Extractor: &importExtractorFake{}, Space: permissiveSpaceChecker{}})
	if err == nil || !strings.Contains(err.Error(), "new context") {
		t.Fatalf("expected forced context failure, got %v", err)
	}
	if len(ctxOps.useCalls) == 0 || ctxOps.useCalls[0] != "default" {
		t.Fatalf("target context was not switched away first: %v", ctxOps.useCalls)
	}
	if len(host.removeCalls) != 1 || host.removeCalls[0] != "dcontext-demo" {
		t.Fatalf("old container removal should follow switch-away: %v", host.removeCalls)
	}
}

func TestSourcePathReplacementDoesNotChangeSpoolBytes(t *testing.T) {
	source := validImportSource(t, "demo")
	defer source.Close()
	path := source.SourcePath
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("replacement"), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := SourcePathChanged(path, source)
	if err != nil || !changed {
		t.Fatalf("replacement identity = changed:%t err:%v", changed, err)
	}
	if err := reinspectSource(source); err != nil {
		t.Fatalf("immutable spool should remain valid after path replacement: %v", err)
	}
}

func TestSpoolFromReaderBuffersToTempAndReturnsEmptySourcePath(t *testing.T) {
	// Build archive bytes in memory
	var compressed bytes.Buffer
	enc, err := zstd.NewWriter(&compressed)
	if err != nil {
		t.Fatal(err)
	}
	tarWriter := tar.NewWriter(enc)
	env := registry.Env{SchemaVersion: registry.EnvSchemaVersion, Name: "reader-test", Version: "29.7.2", Digest: "sha256:good", Port: 23999}
	envBytes, _ := json.Marshal(env)
	if err := tarWriter.WriteHeader(&tar.Header{Name: "reader-test/", Typeflag: tar.TypeDir, Mode: 0o700}); err != nil {
		t.Fatal(err)
	}
	if err := tarWriter.WriteHeader(&tar.Header{Name: "reader-test/env.json", Typeflag: tar.TypeReg, Mode: 0o600, Size: int64(len(envBytes))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tarWriter.Write(envBytes); err != nil {
		t.Fatal(err)
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}

	// Pipe archive bytes through io.Pipe (simulates stdin)
	pr, pw := io.Pipe()
	go func() {
		_, _ = pw.Write(compressed.Bytes())
		pw.Close()
	}()

	spoolDir := ImportSpoolDir(filepath.Join(t.TempDir(), "state"))
	source, err := SpoolFromReader(pr, spoolDir)
	if err != nil {
		t.Fatalf("SpoolFromReader failed: %v", err)
	}
	defer source.Close()
	// The spool lives in the given private directory, never in $TMPDIR: the
	// archive helper bind-mounts it, and /tmp may be RAM-backed.
	if filepath.Dir(source.File.Name()) != spoolDir {
		t.Fatalf("spool %s not under %s", source.File.Name(), spoolDir)
	}
	if info, err := os.Stat(spoolDir); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("spool dir must be private: %v %v", info, err)
	}

	if source.SourcePath != "" {
		t.Fatalf("expected empty SourcePath for stdin, got %q", source.SourcePath)
	}
	if source.Inspection.RootName != "reader-test" {
		t.Fatalf("expected RootName 'reader-test', got %q", source.Inspection.RootName)
	}
	// Verify spool file is regular and seekable
	info, err := source.File.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("spool file should be regular, got mode %v", info.Mode())
	}
}

func TestSpoolFromReaderRejectsNilReader(t *testing.T) {
	_, err := SpoolFromReader(nil, "")
	if err == nil || !strings.Contains(err.Error(), "import archive is required") {
		t.Fatalf("expected nil-reader error, got %v", err)
	}
}

func TestImageReferenceHonorsRecordedImage(t *testing.T) {
	custom := registry.Env{Version: "29.7.2", Image: "ghcr.io/manprint/dind-official-full:1.0.3"}
	if got := imageReference(custom); got != "ghcr.io/manprint/dind-official-full:1.0.3" {
		t.Fatalf("Image must be honored verbatim (D-54), got %q", got)
	}
	legacy := registry.Env{Version: "29.7.2"} // no Image — pre-v1.3 archive
	if got := imageReference(legacy); got != "docker:29.7.2-dind" {
		t.Fatalf("legacy fallback required (D-37), got %q", got)
	}
}

func TestImportWithNameOverrideUsesOverriddenName(t *testing.T) {
	clearLifecycleEnv(t)
	source := validImportSource(t, "original")
	defer source.Close()
	// Simulate --name override
	source.OverrideName = "custom"
	root := t.TempDir()
	extractor := &importExtractorFake{}
	host := &importHostFake{
		lifecycleHostFake: lifecycleHostFake{},
		available:         true,
		images:            []dockerops.ImageState{{Exists: true, ID: "image", RepoTags: []string{"docker:29.7.2-dind"}, RepoDigests: []string{"docker@sha256:good"}, Available: true}},
	}
	ctxOps := &importCtxFake{}
	waiter := &lifecycleWaiterFake{}
	state := &lifecycleStateFake{}
	err := Import(context.Background(), root, source, false, RunOptions{
		Host:      host,
		Ctx:       ctxOps,
		Extractor: extractor,
		Space:     permissiveSpaceChecker{},
		Waiter:    waiter,
		State:     state,
	})
	if err != nil {
		t.Fatalf("import with name override failed: %v", err)
	}
	// Verify the overridden name was used for context and directory
	if len(ctxOps.created) != 1 || ctxOps.created[0] != "custom" {
		t.Fatalf("expected context created with name 'custom', got %v", ctxOps.created)
	}
	if len(host.created) != 1 || host.created[0] != "dcontext-custom" {
		t.Fatalf("expected container created with name 'dcontext-custom', got %v", host.created)
	}
	// Verify directory used overridden name
	if !pathExists(filepath.Join(root, "custom")) {
		t.Fatalf("expected directory at %s/custom, not found", root)
	}
}

// A forced import under --name used to persist the archive's own name in
// env.json: the registry entry then disagreed with its directory, container
// and context, breaking every later command on that environment.
func TestForceImportWithNameOverridePersistsOverriddenName(t *testing.T) {
	clearLifecycleEnv(t)
	source := validImportSource(t, "original")
	defer source.Close()
	source.OverrideName = "custom"
	root := t.TempDir()
	exportEnv(t, root, "custom", registry.Env{Name: "custom", SchemaVersion: registry.EnvSchemaVersion, Status: "stopped"})
	host := &importHostFake{
		lifecycleHostFake: lifecycleHostFake{state: dockerops.ContainerState{Exists: true}},
		available:         true,
		images:            []dockerops.ImageState{{Exists: true, ID: "image", RepoTags: []string{"docker:29.7.2-dind"}, RepoDigests: []string{"docker@sha256:good"}, Available: true}},
	}
	state := &lifecycleStateFake{env: registry.Env{Name: "custom", SchemaVersion: registry.EnvSchemaVersion, Status: "stopped"}}
	err := Import(context.Background(), root, source, true, RunOptions{
		Host:      host,
		Ctx:       &importCtxFake{exists: true},
		Extractor: &importExtractorFake{},
		Space:     permissiveSpaceChecker{},
		Waiter:    &lifecycleWaiterFake{},
		State:     state,
	})
	if err != nil {
		t.Fatalf("forced import with name override failed: %v", err)
	}
	if len(state.writes) == 0 {
		t.Fatal("forced import committed no env.json")
	}
	if got := state.writes[len(state.writes)-1].Name; got != "custom" {
		t.Fatalf("env.json name = %q, want the override %q", got, "custom")
	}
}

func TestVerifyImageStateAcceptsAnyMatchingTag(t *testing.T) {
	state := dockerops.ImageState{
		Exists: true, ID: "image", Available: true,
		// Sorted ahead of the requested tag: the old RepoTags[0] comparison
		// reported a false mismatch for exactly this shape.
		RepoTags:    []string{"docker:29.9-dind", "docker:29.9.1-dind"},
		RepoDigests: []string{"docker@sha256:good"},
	}
	for _, ref := range []string{"docker:29.9.1-dind", "docker.io/library/docker:29.9.1-dind"} {
		if err := verifyImageState(ref, "sha256:good", state); err != nil {
			t.Fatalf("ref %q rejected: %v", ref, err)
		}
	}
	if err := verifyImageState("docker:29.8-dind", "sha256:good", state); err == nil || !strings.Contains(err.Error(), "tag mismatch") {
		t.Fatalf("absent tag must be a mismatch, got %v", err)
	}
}

func TestImportRollbackUntagsPulledImageUnderLiveContext(t *testing.T) {
	clearLifecycleEnv(t)
	source := validImportSource(t, "demo")
	defer source.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	host := &importHostFake{
		imageErr:  dockerops.ErrImageNotFound,
		pulled:    dockerops.ImageState{Exists: true, ID: "shared-id", RepoTags: []string{"docker:29.7.2-dind"}, RepoDigests: []string{"docker@sha256:good"}, Available: true},
		available: true,
		runErr:    errors.New("start"),
	}
	ctxOps := &importCtxFake{}
	// The interrupt lands while the container starts: rollback must still
	// run with a live context.
	host.onRun = cancel
	err := Import(ctx, t.TempDir(), source, false, RunOptions{Host: host, Ctx: ctxOps, Extractor: &importExtractorFake{}, Space: permissiveSpaceChecker{}})
	if err == nil || !strings.Contains(err.Error(), "rollback: complete") {
		t.Fatalf("expected completed rollback, got %v", err)
	}
	// Untag by reference: removing by image ID would hit an image other
	// tags or containers still share.
	if len(host.removedImage) != 1 || host.removedImage[0] != "docker:29.7.2-dind" {
		t.Fatalf("removed images = %v, want the pulled reference", host.removedImage)
	}
	for i, ctxErr := range ctxOps.removeCtxErr {
		if ctxErr != nil {
			t.Fatalf("rollback context removal %d ran under a cancelled context: %v", i, ctxErr)
		}
	}
	if len(ctxOps.removeCtxErr) == 0 {
		t.Fatal("rollback did not remove the created context")
	}
}

// TestTargetNameIsTheLockedEnvironment pins the single definition of "which
// environment does this import write". Command and Import must agree on it:
// the lock is taken by the command, the directory is written by Import, and a
// disagreement means the write happens outside its own lock.
func TestTargetNameIsTheLockedEnvironment(t *testing.T) {
	for _, test := range []struct {
		name     string
		source   *ImportSource
		expected string
	}{
		{name: "nil", source: nil, expected: ""},
		{
			name:     "archive root",
			source:   &ImportSource{Inspection: archive.Inspection{RootName: "packaged"}},
			expected: "packaged",
		},
		{
			name:     "override wins",
			source:   &ImportSource{Inspection: archive.Inspection{RootName: "packaged"}, OverrideName: "renamed"},
			expected: "renamed",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.source.TargetName(); got != test.expected {
				t.Fatalf("TargetName() = %q, want %q", got, test.expected)
			}
		})
	}
}

// An archive whose port another environment records must not be imported onto
// that port: the two daemons would share one loopback address.
func TestImportReassignsPortClaimedByAnotherEnvironment(t *testing.T) {
	clearLifecycleEnv(t)
	source := validImportSource(t, "demo")
	defer source.Close()
	// Production layout: the registry scan for port claims reads
	// <stateRoot>/environments, which is the import root.
	root := filepath.Join(t.TempDir(), "environments")
	exportEnv(t, root, "other", registry.Env{Name: "other", SchemaVersion: registry.EnvSchemaVersion, Port: 23999})
	host := &importHostFake{lifecycleHostFake: lifecycleHostFake{}, available: true, images: []dockerops.ImageState{{Exists: true, ID: "image", RepoTags: []string{"docker:29.7.2-dind"}, RepoDigests: []string{"docker@sha256:good"}, Available: true}}, runErr: errors.New("start")}
	ctxOps := &importCtxFake{}
	var stderr strings.Builder
	_ = Import(context.Background(), root, source, false, RunOptions{Stderr: &stderr, Host: host, Ctx: ctxOps, Extractor: &importExtractorFake{}, Space: permissiveSpaceChecker{}})
	if len(ctxOps.ports) != 1 || ctxOps.ports[0] == 23999 || ctxOps.ports[0] == 0 {
		t.Fatalf("imported context must get a fresh port, got %v", ctxOps.ports)
	}
	if !strings.Contains(stderr.String(), "archived port 23999 is taken") {
		t.Fatalf("missing port reassignment warning: %q", stderr.String())
	}
}

func TestImportKeepsFreeArchivedPort(t *testing.T) {
	clearLifecycleEnv(t)
	source := validImportSource(t, "demo")
	defer source.Close()
	root := t.TempDir()
	host := &importHostFake{lifecycleHostFake: lifecycleHostFake{}, available: true, images: []dockerops.ImageState{{Exists: true, ID: "image", RepoTags: []string{"docker:29.7.2-dind"}, RepoDigests: []string{"docker@sha256:good"}, Available: true}}, runErr: errors.New("start")}
	ctxOps := &importCtxFake{}
	_ = Import(context.Background(), root, source, false, RunOptions{Host: host, Ctx: ctxOps, Extractor: &importExtractorFake{}, Space: permissiveSpaceChecker{}})
	if len(ctxOps.ports) != 1 || ctxOps.ports[0] != 23999 {
		t.Fatalf("a free archived port must be kept, got %v", ctxOps.ports)
	}
}

// archivedDigest is a well-formed digest: pinning by digest needs one.
const archivedDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// Regression: a tag that moved since export (upstream re-push, or a newer
// local pull) used to fail the import with "digest mismatch" although the
// archived build is still addressable. Import must pull it by digest, run the
// container on the pinned reference and release the pin on rollback.
func TestImportPullsArchivedDigestWhenTagMoved(t *testing.T) {
	clearLifecycleEnv(t)
	pinned := "docker@" + archivedDigest
	for _, test := range []struct {
		name    string
		runErr  error
		removed []string
	}{
		{name: "commit"},
		{name: "rollback", runErr: errors.New("start"), removed: []string{pinned}},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := validImportSourceWithDigest(t, "demo", archivedDigest)
			defer source.Close()
			host := &importHostFake{
				available: true,
				// The local tag now names another build; the pinned
				// reference is not on the host yet.
				images:   []dockerops.ImageState{{Exists: true, ID: "newer", RepoTags: []string{"docker:29.7.2-dind"}, RepoDigests: []string{"docker@sha256:moved"}, Available: true}},
				imageErr: dockerops.ErrImageNotFound,
				pulls:    map[string]dockerops.ImageState{pinned: {Exists: true, ID: "archived", RepoDigests: []string{pinned}, Available: true}},
				runErr:   test.runErr,
			}
			stderr := &strings.Builder{}
			err := Import(context.Background(), t.TempDir(), source, false, RunOptions{Host: host, Ctx: &importCtxFake{}, Extractor: &importExtractorFake{}, Space: permissiveSpaceChecker{}, Waiter: &lifecycleWaiterFake{}, State: &lifecycleStateFake{}, Stderr: stderr})
			if test.runErr == nil && err != nil {
				t.Fatalf("import over a moved tag failed: %v", err)
			}
			if test.runErr != nil && (err == nil || !strings.Contains(err.Error(), "rollback: complete")) {
				t.Fatalf("expected completed rollback, got %v", err)
			}
			if len(host.pulledRefs) != 1 || host.pulledRefs[0] != pinned {
				t.Fatalf("pulled = %v, want only %s", host.pulledRefs, pinned)
			}
			if len(host.runImages) != 1 || host.runImages[0] != pinned {
				t.Fatalf("container images = %v, want %s", host.runImages, pinned)
			}
			if !strings.Contains(stderr.String(), "no longer resolves to the archived build") {
				t.Fatalf("missing moved-tag warning: %q", stderr.String())
			}
			// The pre-existing local tag is never ours to remove.
			if fmt.Sprint(host.removedImage) != fmt.Sprint(test.removed) {
				t.Fatalf("removed images = %v, want %v", host.removedImage, test.removed)
			}
		})
	}
}

// A tag this run pulled that turns out to name another build is released
// before the digest pull, and a digest pull that still mismatches fails the
// import before anything is extracted.
func TestImportDigestPinReleasesOwnedTagAndFailsClosed(t *testing.T) {
	clearLifecycleEnv(t)
	pinned := "docker@" + archivedDigest
	source := validImportSourceWithDigest(t, "demo", archivedDigest)
	defer source.Close()
	host := &importHostFake{
		available: true,
		imageErr:  dockerops.ErrImageNotFound,
		pulls: map[string]dockerops.ImageState{
			"docker:29.7.2-dind": {Exists: true, ID: "newer", RepoTags: []string{"docker:29.7.2-dind"}, RepoDigests: []string{"docker@sha256:moved"}, Available: true},
			pinned:               {Exists: true, ID: "other", RepoDigests: []string{"docker@sha256:other"}, Available: true},
		},
	}
	extractor := &importExtractorFake{}
	err := Import(context.Background(), t.TempDir(), source, false, RunOptions{Host: host, Ctx: &importCtxFake{}, Extractor: extractor, Space: permissiveSpaceChecker{}, Stderr: io.Discard})
	if err == nil || !strings.Contains(err.Error(), "digest mismatch") {
		t.Fatalf("expected digest mismatch, got %v", err)
	}
	if fmt.Sprint(host.pulledRefs) != fmt.Sprint([]string{"docker:29.7.2-dind", pinned}) {
		t.Fatalf("pulled = %v", host.pulledRefs)
	}
	if fmt.Sprint(host.removedImage) != fmt.Sprint([]string{"docker:29.7.2-dind", pinned}) {
		t.Fatalf("owned pulls not released: %v", host.removedImage)
	}
	if extractor.calls != 0 || len(host.created) != 0 {
		t.Fatalf("failed preflight mutated state: extract=%d containers=%v", extractor.calls, host.created)
	}
}

func TestVerifyImageStateDigestReferenceSkipsTagCheck(t *testing.T) {
	state := dockerops.ImageState{Exists: true, ID: "id", Available: true, RepoTags: []string{"docker:29.9-dind"}, RepoDigests: []string{"docker@" + archivedDigest}}
	if err := verifyImageState("docker@"+archivedDigest, archivedDigest, state); err != nil {
		t.Fatalf("digest reference must be verified by digest alone: %v", err)
	}
	if err := verifyImageState("docker:29.8-dind", archivedDigest, state); err == nil || !strings.Contains(err.Error(), "tag mismatch") {
		t.Fatalf("tag reference must still check tags, got %v", err)
	}
	other := state
	other.RepoDigests = []string{"docker@sha256:other"}
	if err := verifyImageState("docker@"+archivedDigest, archivedDigest, other); !errors.Is(err, errImageDigestMismatch) {
		t.Fatalf("want digest mismatch, got %v", err)
	}
}

func TestPinnedReference(t *testing.T) {
	for ref, want := range map[string]string{
		"docker:29.9-dind":                          "docker@" + archivedDigest,
		"ghcr.io/manprint/dind-official-full:1.2.2": "ghcr.io/manprint/dind-official-full@" + archivedDigest,
	} {
		got, err := pinnedReference(ref, archivedDigest)
		if err != nil || got != want {
			t.Fatalf("pinnedReference(%q) = %q, %v; want %q", ref, got, err, want)
		}
	}
	if _, err := pinnedReference("docker:29.9-dind", "sha256:short"); err == nil {
		t.Fatal("malformed digest must not pin")
	}
}

// Regression: with the spool under the state root, a hard-killed import
// (third Ctrl-C, SIGKILL) left a possibly multi-gigabyte file nothing would
// ever reclaim. The next spool sweeps orphans, never a live import's spool
// (held under flock) nor one too fresh to have taken its lock yet.
func TestCreateSpoolSweepsOnlyOrphanedSpools(t *testing.T) {
	dir := ImportSpoolDir(t.TempDir())
	live, err := createSpool(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	orphan := filepath.Join(dir, ".dcontext-import-orphan.spool")
	fresh := filepath.Join(dir, ".dcontext-import-fresh.spool")
	other := filepath.Join(dir, "unrelated.spool")
	for _, path := range []string{orphan, fresh, other} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-time.Hour)
	for _, path := range []string{live.Name(), orphan, other} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}

	next, err := createSpool(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if pathExists(orphan) {
		t.Fatal("orphaned spool not swept")
	}
	for _, path := range []string{live.Name(), fresh, other, next.Name()} {
		if !pathExists(path) {
			t.Fatalf("sweep removed %s", path)
		}
	}
}
