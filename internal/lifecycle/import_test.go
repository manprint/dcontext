package lifecycle

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/moby/moby/client"

	"dcontext/internal/archive"
	"dcontext/internal/dockerops"
	"dcontext/internal/registry"
)

type importArchiveOpsFake struct {
	inspection archive.Inspection
}

func (f importArchiveOpsFake) CaptureSourceIdentity(string) (archive.SourceIdentity, error) {
	return archive.SourceIdentity{}, nil
}
func (f importArchiveOpsFake) Inspect(io.Reader) (archive.Inspection, error) {
	return f.inspection, nil
}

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
}

func (f *importHostFake) InspectImage(context.Context, string) (dockerops.ImageState, error) {
	if len(f.images) == 0 {
		return dockerops.ImageState{}, f.imageErr
	}
	state := f.images[0]
	f.images = f.images[1:]
	return state, nil
}
func (f *importHostFake) PullImageState(context.Context, string, io.Writer) (dockerops.ImageState, error) {
	if f.pullErr != nil {
		return dockerops.ImageState{}, f.pullErr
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
	removeErr error
}

func (f *importCtxFake) Exists(context.Context, string) (bool, error) { return f.exists, nil }
func (f *importCtxFake) Create(_ context.Context, name string, _ int, _ string) error {
	f.created = append(f.created, name)
	return f.createErr
}
func (f *importCtxFake) Remove(ctx context.Context, name string) error {
	f.removeCalls = append(f.removeCalls, name)
	return f.removeErr
}

type permissiveSpaceChecker struct{}

func (permissiveSpaceChecker) Check(string, int64) error { return nil }

func validImportSource(t *testing.T, name string) *ImportSource {
	t.Helper()
	var compressed bytes.Buffer
	enc, err := zstd.NewWriter(&compressed)
	if err != nil {
		t.Fatal(err)
	}
	tarWriter := tar.NewWriter(enc)
	env := registry.Env{SchemaVersion: registry.EnvSchemaVersion, Name: name, Version: "29.7.2", Digest: "sha256:good", Port: 23999}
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
	source, err := SpoolImport(file)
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
	_, err = SpoolImport(file)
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
	host := &importHostFake{lifecycleHostFake: lifecycleHostFake{}, available: true, images: []dockerops.ImageState{{Exists: true, ID: "image", CanonicalTag: "docker:29.7.2-dind", RepoDigests: []string{"docker@sha256:good"}, Available: true}}, runErr: errors.New("start")}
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
	host := &importHostFake{lifecycleHostFake: lifecycleHostFake{state: dockerops.ContainerState{Exists: true, Running: false}}, available: true, images: []dockerops.ImageState{{Exists: true, ID: "image", CanonicalTag: "docker:29.7.2-dind", RepoDigests: []string{"docker@sha256:wrong"}, Available: true}}}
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
	host := &importHostFake{lifecycleHostFake: lifecycleHostFake{state: dockerops.ContainerState{Exists: true, Running: false}}, available: true, images: []dockerops.ImageState{{Exists: true, ID: "image", CanonicalTag: "docker:29.7.2-dind", RepoDigests: []string{"docker@sha256:good"}, Available: true}}}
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

	source, err := SpoolFromReader(pr)
	if err != nil {
		t.Fatalf("SpoolFromReader failed: %v", err)
	}
	defer source.Close()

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
	_, err := SpoolFromReader(nil)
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
		images:            []dockerops.ImageState{{Exists: true, ID: "image", CanonicalTag: "docker:29.7.2-dind", RepoDigests: []string{"docker@sha256:good"}, Available: true}},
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
