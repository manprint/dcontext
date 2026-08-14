package lifecycle

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"dcontext/internal/archive"
	"dcontext/internal/dockerops"
	"dcontext/internal/registry"
)

type exportArchiveFake struct {
	identities []archive.SourceIdentity
	reads      int
	packCalls  int
}

func (f *exportArchiveFake) CaptureSourceIdentity(string) (archive.SourceIdentity, error) {
	if len(f.identities) == 0 {
		return archive.SourceIdentity{}, errors.New("identity unavailable")
	}
	identity := f.identities[0]
	f.identities = f.identities[1:]
	return identity, nil
}

func (f *exportArchiveFake) Inspect(io.Reader) (archive.Inspection, error) {
	return archive.Inspection{}, errors.New("not used")
}

type exportPackerFake struct {
	called bool
	err    error
	writer io.Writer
	write  []byte
	signal func()
}

func (f *exportPackerFake) PackEnvironment(_ context.Context, _ string, _ string, _ archive.SourceIdentity, writer io.Writer) error {
	f.called = true
	f.writer = writer
	if f.write != nil {
		if _, err := writer.Write(f.write); err != nil {
			return err
		}
	}
	if f.signal != nil {
		f.signal()
	}
	return f.err
}

func exportEnv(t *testing.T, root, name string, env registry.Env) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := registry.WriteEnv(filepath.Join(dir, "env.json"), env); err != nil {
		t.Fatal(err)
	}
}

func exportOptions(host HostOps, ctx CtxOps, state StateOps, archiveOps ArchiveOps, packer ArchivePacker) RunOptions {
	return RunOptions{Host: host, Ctx: ctx, State: state, Archive: archiveOps, Packer: packer}
}

func TestExportGuardAndValidationRunBeforeOutput(t *testing.T) {
	t.Setenv("DOCKER_HOST", "unix:///tmp/secret.sock")
	root := t.TempDir()
	state := &lifecycleStateFake{env: registry.Env{SchemaVersion: registry.EnvSchemaVersion, Name: "demo", Status: "stopped"}}
	host := &lifecycleHostFake{}
	ctxOps := &lifecycleContextFake{}
	archiveOps := &exportArchiveFake{}
	packer := &exportPackerFake{}
	output := filepath.Join(t.TempDir(), "output")

	err := Export(context.Background(), root, "demo", output, exportOptions(host, ctxOps, state, archiveOps, packer))
	if err == nil || !strings.Contains(err.Error(), "DOCKER_HOST") {
		t.Fatalf("expected guarded export error, got %v", err)
	}
	if state.readCount != 0 || packer.called || pathExists(output) {
		t.Fatalf("guard must precede reads/output: reads=%d packed=%t output=%t", state.readCount, packer.called, pathExists(output))
	}
}

func TestExportRejectsRunningAndCurrentWithoutTemporaryOutput(t *testing.T) {
	clearLifecycleEnv(t)
	for _, test := range []struct {
		name    string
		running bool
		current string
		want    string
	}{
		{name: "running", running: true, want: "active"},
		{name: "current", current: "dcontext-demo", want: "current"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			exportEnv(t, root, "demo", registry.Env{SchemaVersion: registry.EnvSchemaVersion, Name: "demo", Status: "stopped"})
			host := &lifecycleHostFake{state: dockerops.ContainerState{Exists: true, Running: test.running}}
			ctxOps := &lifecycleContextFake{current: test.current}
			identity := archive.SourceIdentity{Device: 1, Inode: 2, Size: 3, ModTimeUnixNano: 4, EnvJSONSHA256: "hash"}
			archiveOps := &exportArchiveFake{identities: []archive.SourceIdentity{identity, identity, identity}}
			packer := &exportPackerFake{}
			output := filepath.Join(t.TempDir(), "output")
			err := Export(context.Background(), root, "demo", output, exportOptions(host, ctxOps, stateAdapter{}, archiveOps, packer))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected %s error, got %v", test.want, err)
			}
			if packer.called || pathExists(output) {
				t.Fatalf("precondition failure created output: packed=%t output=%t", packer.called, pathExists(output))
			}
		})
	}
}

func TestExportChangedSourceImmediatelyBeforePackLeavesNoArchive(t *testing.T) {
	clearLifecycleEnv(t)
	root := t.TempDir()
	exportEnv(t, root, "demo", registry.Env{SchemaVersion: registry.EnvSchemaVersion, Name: "demo", Status: "stopped"})
	identity := archive.SourceIdentity{Device: 1, Inode: 2, Size: 3, ModTimeUnixNano: 4, EnvJSONSHA256: "hash"}
	changed := identity
	changed.Inode++
	archiveOps := &exportArchiveFake{identities: []archive.SourceIdentity{identity, identity, changed}}
	packer := &exportPackerFake{}
	host := &lifecycleHostFake{state: dockerops.ContainerState{Exists: true, Running: false}}
	ctxOps := &lifecycleContextFake{current: "default"}
	output := filepath.Join(t.TempDir(), "output")
	err := Export(context.Background(), root, "demo", output, exportOptions(host, ctxOps, stateAdapter{}, archiveOps, packer))
	if !errors.Is(err, archive.ErrSourceChanged) {
		t.Fatalf("expected stable source-changed error, got %v", err)
	}
	if packer.called || pathExists(output) {
		t.Fatalf("changed source must not pack or leave output: packed=%t output=%t", packer.called, pathExists(output))
	}
}

func stdoutExportOptions(host HostOps, ctx CtxOps, state StateOps, archiveOps ArchiveOps, packer ArchivePacker, stdout, stderr io.Writer) RunOptions {
	opts := exportOptions(host, ctx, state, archiveOps, packer)
	opts.Stdout = stdout
	opts.Stderr = stderr
	return opts
}

func TestExportToStdoutUsesConfiguredWritersAndNoFile(t *testing.T) {
	clearLifecycleEnv(t)
	root := t.TempDir()
	exportEnv(t, root, "demo", registry.Env{SchemaVersion: registry.EnvSchemaVersion, Name: "demo", Status: "stopped"})
	identity := archive.SourceIdentity{Device: 1, Inode: 2, Size: 3, ModTimeUnixNano: 4, EnvJSONSHA256: "hash"}
	archiveOps := &exportArchiveFake{identities: []archive.SourceIdentity{identity, identity, identity}}
	packer := &exportPackerFake{write: []byte("archive")}
	stdout, stderr := &strings.Builder{}, &strings.Builder{}
	err := ExportToStdout(context.Background(), root, "demo", stdoutExportOptions(&lifecycleHostFake{state: dockerops.ContainerState{Exists: true}}, &lifecycleContextFake{current: "default"}, stateAdapter{}, archiveOps, packer, stdout, stderr))
	if err != nil {
		t.Fatal(err)
	}
	if stdout.String() != "archive" || !strings.Contains(stderr.String(), "exported to stdout") {
		t.Fatalf("stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if pathExists(filepath.Join(root, "demo-archive.tar.zst")) {
		t.Fatal("stdout export created archive path")
	}
	if packer.writer != stdout {
		t.Fatal("packer did not receive configured stdout")
	}
}

func TestPackWithSIGPIPEClassificationAndCleanup(t *testing.T) {
	channelFactory := func() chan os.Signal { return make(chan os.Signal, 1) }
	if err := packWithSIGPIPE(func() error { return syscall.EPIPE }, func(chan<- os.Signal, ...os.Signal) {}, channelFactory); err != nil {
		t.Fatalf("EPIPE = %v", err)
	}
	if err := packWithSIGPIPE(func() error { return errors.New("sentinel") }, func(ch chan<- os.Signal, _ ...os.Signal) { ch <- syscall.SIGPIPE }, channelFactory); err == nil || err.Error() != "sentinel" {
		t.Fatalf("non-EPIPE = %v", err)
	}
}
