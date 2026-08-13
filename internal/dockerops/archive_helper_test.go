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
	"strconv"
	"testing"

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
	if len(fake.created.HostConfig.Binds) != 3 || fake.created.HostConfig.Binds[0] != "/proc/"+itoa(os.Getpid())+"/fd/"+itoa(int(file.Fd()))+":/dcontext-archive:ro" {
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

func itoa(value int) string {
	return strconv.Itoa(value)
}
