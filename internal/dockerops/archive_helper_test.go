package dockerops

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

func TestHelperContainerConfigUsesReadOnlyScopedBinds(t *testing.T) {
	pack := helperContainerConfig([]string{"helper", "pack"}, []string{"/source:/dcontext-source:ro", "/bin/helper:/dcontext-archive-helper:ro"})
	if got := pack.HostConfig.Binds; len(got) != 2 || got[0] != "/source:/dcontext-source:ro" || got[1] != "/bin/helper:/dcontext-archive-helper:ro" {
		t.Fatalf("pack binds = %#v", got)
	}
	extract := helperContainerConfig([]string{"helper", "extract"}, []string{"/proc/1/fd/3:/dcontext-archive:ro", "/stage:/dcontext-stage:rw", "/bin/helper:/dcontext-archive-helper:ro"})
	if got := extract.HostConfig.Binds; len(got) != 3 || got[0] != "/proc/1/fd/3:/dcontext-archive:ro" || got[1] != "/stage:/dcontext-stage:rw" || got[2] != "/bin/helper:/dcontext-archive-helper:ro" {
		t.Fatalf("extract binds = %#v", got)
	}
	for _, bind := range extract.HostConfig.Binds {
		if bytes.Contains([]byte(bind), []byte("lock")) {
			t.Fatalf("environment lock path mounted: %q", bind)
		}
	}
	// trusted.* xattrs (overlay opaque markers) are invisible without
	// CAP_SYS_ADMIN; anything broader than that one capability is not needed.
	for _, cfg := range []client.ContainerCreateOptions{pack, extract} {
		hc := cfg.HostConfig
		if len(hc.CapAdd) != 1 || hc.CapAdd[0] != "SYS_ADMIN" {
			t.Fatalf("CapAdd = %#v, want exactly SYS_ADMIN", hc.CapAdd)
		}
		if hc.Privileged || !hc.ReadonlyRootfs || hc.NetworkMode != "none" {
			t.Fatalf("helper must be unprivileged, read-only and offline: privileged=%v readonly=%v network=%q", hc.Privileged, hc.ReadonlyRootfs, hc.NetworkMode)
		}
	}
}

func TestHelperDemuxesArchiveAndDiagnosticsAndCleansObservedID(t *testing.T) {
	fake := &fakeArchiveAPI{status: 0, stdout: []byte("zstd-bytes"), stderr: []byte("helper log\nDCTX-HELPER-OK\n")}
	host := &Host{api: fake}
	var archiveOut bytes.Buffer
	err := host.runArchiveHelper(context.Background(), helperContainerConfig(nil, nil), &archiveOut)
	if err != nil {
		t.Fatal(err)
	}
	if archiveOut.String() != "zstd-bytes" {
		t.Fatalf("archive output = %q", archiveOut.String())
	}
	if fake.removed != "observed-helper-id" {
		t.Fatalf("removed ID = %q", fake.removed)
	}
}

func TestHelperErrorsStillRemoveObservedID(t *testing.T) {
	tests := []struct {
		name   string
		attach error
		status int64
		stderr string
	}{
		{name: "attach", attach: errors.New("attach failed")},
		{name: "wait-status", status: 17, stderr: "DCTX-HELPER-ERR ARCHIVE\n"},
		{name: "missing-marker", status: 0, stderr: "diagnostic only\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeArchiveAPI{attachErr: tt.attach, status: tt.status, stdout: []byte("archive"), stderr: []byte(tt.stderr)}
			host := &Host{api: fake}
			if err := host.runArchiveHelper(context.Background(), helperContainerConfig(nil, nil), io.Discard); err == nil {
				t.Fatal("expected helper error")
			}
			if fake.removed != "observed-helper-id" {
				t.Fatalf("removed ID = %q", fake.removed)
			}
		})
	}
}

func TestHelperPathValidationRejectsRelativeAndSensitivePaths(t *testing.T) {
	for _, path := range []string{"relative", "/", "/proc/1/fd/1", "/sys/kernel"} {
		if err := validateHelperPath(path); err == nil {
			t.Fatalf("expected rejection for %q", path)
		}
	}
}

func TestExtractEnvironmentUsesOpenedSpoolDescriptor(t *testing.T) {
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "archive.tar.zst")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("immutable")); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	oldExecutable := helperExecutablePath
	helperExecutablePath = func() (string, error) { return "/bin/helper", nil }
	defer func() { helperExecutablePath = oldExecutable }()
	fake := &fakeArchiveAPI{status: 0, stderr: []byte("DCTX-HELPER-OK\n")}
	host := &Host{api: fake}
	if err := host.ExtractEnvironment(context.Background(), file, filepath.Join(dir, "stage")); err != nil {
		t.Fatal(err)
	}
	if len(fake.created.HostConfig.Binds) != 3 || fake.created.HostConfig.Binds[0] != file.Name()+":/dcontext-archive:ro" {
		t.Fatalf("spool bind = %#v", fake.created.HostConfig.Binds)
	}
}

type fakeArchiveAPI struct {
	created   client.ContainerCreateOptions
	removed   string
	attachErr error
	status    int64
	stdout    []byte
	stderr    []byte

	// stall/lateStdout model a helper that is still streaming when the
	// caller's context expires: the attach goroutine emits stdout, blocks on
	// stall, then tries one more frame and closes lateAttempted.
	stall         chan struct{}
	lateStdout    []byte
	lateAttempted chan struct{}
}

func (f *fakeArchiveAPI) ContainerCreate(_ context.Context, opts client.ContainerCreateOptions) (client.ContainerCreateResult, error) {
	f.created = opts
	return client.ContainerCreateResult{ID: "observed-helper-id"}, nil
}

func (f *fakeArchiveAPI) ContainerStart(context.Context, string, client.ContainerStartOptions) (client.ContainerStartResult, error) {
	return client.ContainerStartResult{}, nil
}

func (f *fakeArchiveAPI) ContainerAttach(_ context.Context, _ string, _ client.ContainerAttachOptions) (client.ContainerAttachResult, error) {
	if f.attachErr != nil {
		return client.ContainerAttachResult{}, f.attachErr
	}
	server, clientConn := net.Pipe()
	go func() {
		defer server.Close()
		writeFrame(server, stdcopy.Stdout, f.stdout)
		if f.stall != nil {
			<-f.stall
			// The caller has already given up; a write into a closed pipe
			// must not hang the fake, so bound it.
			_ = server.SetWriteDeadline(time.Now().Add(2 * time.Second))
			writeFrame(server, stdcopy.Stdout, f.lateStdout)
			close(f.lateAttempted)
			return
		}
		writeFrame(server, stdcopy.Stderr, f.stderr)
	}()
	return client.ContainerAttachResult{HijackedResponse: client.NewHijackedResponse(clientConn, "")}, nil
}

func (f *fakeArchiveAPI) ContainerWait(context.Context, string, client.ContainerWaitOptions) client.ContainerWaitResult {
	result := make(chan container.WaitResponse, 1)
	result <- container.WaitResponse{StatusCode: f.status}
	return client.ContainerWaitResult{Result: result, Error: make(chan error)}
}

func (f *fakeArchiveAPI) ContainerRemove(context.Context, string, client.ContainerRemoveOptions) (client.ContainerRemoveResult, error) {
	f.removed = "observed-helper-id"
	return client.ContainerRemoveResult{}, nil
}

func writeFrame(w io.Writer, typ stdcopy.StdType, data []byte) {
	header := make([]byte, 8)
	header[0] = byte(typ)
	binary.BigEndian.PutUint32(header[4:], uint32(len(data)))
	_, _ = w.Write(header)
	_, _ = w.Write(data)
}

// signalWriter records everything written and announces the first write.
type signalWriter struct {
	mu    sync.Mutex
	data  []byte
	first chan struct{}
	once  sync.Once
}

func (w *signalWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	w.data = append(w.data, p...)
	w.mu.Unlock()
	w.once.Do(func() { close(w.first) })
	return len(p), nil
}

func (w *signalWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return string(w.data)
}

// TestHelperTimeoutStopsWritingToCallerArchiveWriter pins the cancellation
// contract of the stream demux.
//
// The demux runs in its own goroutine and can outlive runArchiveHelper: on a
// context deadline the function returns while that goroutine is still holding
// the caller's archive writer. For `export --stdout` the writer IS stdout and
// for a file export it is a temp file the caller closes and removes on the way
// out — so a post-return write is either corruption of a reported-failed
// command's output or a write into a closed descriptor. Nothing may reach the
// caller's writer after the timeout error is returned.
func TestHelperTimeoutStopsWritingToCallerArchiveWriter(t *testing.T) {
	fake := &fakeArchiveAPI{
		status:        0,
		stdout:        []byte("early-archive-bytes"),
		stall:         make(chan struct{}),
		lateStdout:    []byte("late-archive-bytes"),
		lateAttempted: make(chan struct{}),
	}
	host := &Host{api: fake}
	sink := &signalWriter{first: make(chan struct{})}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- host.runArchiveHelper(ctx, helperContainerConfig(nil, nil), sink) }()

	<-sink.first // the demux is streaming into the caller's writer
	cancel()

	err := <-done
	if err == nil || !strings.Contains(err.Error(), "archive helper timeout") {
		t.Fatalf("cancelled helper error = %v, want an archive helper timeout", err)
	}
	if fake.removed != "observed-helper-id" {
		t.Fatalf("cancelled helper left the observed container: removed = %q", fake.removed)
	}

	close(fake.stall) // the helper keeps streaming after the caller gave up
	<-fake.lateAttempted

	if got := sink.String(); strings.Contains(got, "late-archive-bytes") {
		t.Fatalf("demux wrote to the caller's archive writer after the timeout: %q", got)
	}
}

// TestHaltableWriterDropsWritesAndNeverBlocksHalt pins both halves of the
// backstop: after Halt nothing reaches the wrapped sink, and Halt itself
// returns even while a write is stuck — a mutex-guarded variant would
// deadlock on exactly the wedged writer it is meant to abandon.
func TestHaltableWriterDropsWritesAndNeverBlocksHalt(t *testing.T) {
	var sink bytes.Buffer
	w := &haltableWriter{w: &sink}
	if n, err := w.Write([]byte("before")); n != 6 || err != nil {
		t.Fatalf("pre-halt write = %d, %v", n, err)
	}
	w.Halt()
	// A dropped write still reports the full length: the demux must see
	// success and unwind, not an error it would report as a stream failure.
	if n, err := w.Write([]byte("after")); n != 5 || err != nil {
		t.Fatalf("post-halt write = %d, %v", n, err)
	}
	if sink.String() != "before" {
		t.Fatalf("sink = %q, want only the pre-halt bytes", sink.String())
	}

	release := make(chan struct{})
	blocked := &haltableWriter{w: blockingWriter{release: release}}
	writing := make(chan struct{})
	go func() {
		close(writing)
		_, _ = blocked.Write([]byte("stuck"))
	}()
	<-writing
	halted := make(chan struct{})
	go func() { blocked.Halt(); close(halted) }()
	select {
	case <-halted:
	case <-time.After(5 * time.Second):
		t.Fatal("Halt blocked behind an in-flight write")
	}
	close(release)
}

type blockingWriter struct{ release chan struct{} }

func (b blockingWriter) Write(p []byte) (int, error) {
	<-b.release
	return len(p), nil
}
