package dockerops

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"dcontext/internal/archive"
)

const (
	helperExecutable     = "/dcontext-archive-helper"
	helperSourceMount    = "/dcontext-source"
	helperArchiveMount   = "/dcontext-archive"
	helperStageMount     = "/dcontext-stage"
	helperMarkerOK       = "DCTX-HELPER-OK"
	helperMarkerError    = "DCTX-HELPER-ERR"
	maxHelperDiagnostics = 64 << 10
	// helperDrainTimeout bounds the post-cancellation wait for the stream
	// demux goroutine after the attachment has been closed.
	helperDrainTimeout = 5 * time.Second
)

// archiveDockerAPI is the narrow Docker seam used by helper transport. It
// keeps protocol and ownership tests independent from a live daemon while
// production Host still uses the pinned moby client.
type archiveDockerAPI interface {
	ContainerCreate(context.Context, client.ContainerCreateOptions) (client.ContainerCreateResult, error)
	ContainerStart(context.Context, string, client.ContainerStartOptions) (client.ContainerStartResult, error)
	ContainerAttach(context.Context, string, client.ContainerAttachOptions) (client.ContainerAttachResult, error)
	ContainerWait(context.Context, string, client.ContainerWaitOptions) client.ContainerWaitResult
	ContainerRemove(context.Context, string, client.ContainerRemoveOptions) (client.ContainerRemoveResult, error)
}

// helperExecutablePath is injectable for tests and resolves to the current
// statically-built plugin binary in production.
var helperExecutablePath = os.Executable

// PackEnvironment streams a complete root-owned environment through a short
// lived helper. Source and helper executable are read-only binds; archive
// bytes are stdout and helper protocol/diagnostics are stderr.
func (h *Host) PackEnvironment(ctx context.Context, sourceDir, rootName string, expected archive.SourceIdentity, archiveOut io.Writer) error {
	if err := validateHelperPath(sourceDir); err != nil {
		return err
	}
	executable, err := helperExecutablePath()
	if err != nil {
		return fmt.Errorf("resolve archive helper executable: %w", err)
	}
	if err := validateHelperPath(executable); err != nil {
		return fmt.Errorf("archive helper executable: %w", err)
	}
	if err := validateExpectedSource(sourceDir, expected); err != nil {
		return err
	}
	identity, err := archive.CaptureSourceIdentity(sourceDir)
	if err != nil {
		return err
	}
	if identity != expected {
		return archive.ErrSourceChanged
	}
	args := []string{
		helperExecutable, "--archive-helper", "pack",
		"--source", helperSourceMount,
		"--name", rootName,
		"--expected-device", strconv.FormatUint(expected.Device, 10),
		"--expected-inode", strconv.FormatUint(expected.Inode, 10),
		"--expected-size", strconv.FormatInt(expected.Size, 10),
		"--expected-mtime", strconv.FormatInt(expected.ModTimeUnixNano, 10),
		"--expected-env-sha256", expected.EnvJSONSHA256,
	}
	cfg := helperContainerConfig(args, []string{sourceDir + ":" + helperSourceMount + ":ro", executable + ":" + helperExecutable + ":ro"})
	return h.runArchiveHelper(ctx, cfg, archiveOut)
}

// ExtractEnvironment consumes only the private immutable spool created by
// lifecycle.SpoolImport. The spool is opened before validation and lives under
// the isolated temporary directory; the original caller pathname is never
// passed to Docker. Docker daemons cannot reliably bind another process's
// /proc/<pid>/fd path, so the daemon-local bind uses the spool's stable private
// pathname while the open descriptor remains the lifecycle identity anchor.
func (h *Host) ExtractEnvironment(ctx context.Context, archiveSpool *os.File, stageDir string) error {
	if archiveSpool == nil {
		return errors.New("archive spool is nil")
	}
	if err := validateHelperPath(stageDir); err != nil {
		return err
	}
	info, err := archiveSpool.Stat()
	if err != nil {
		return fmt.Errorf("stat archive spool: %w", err)
	}
	if !info.Mode().IsRegular() {
		return errors.New("archive spool must be a regular file")
	}
	executable, err := helperExecutablePath()
	if err != nil {
		return fmt.Errorf("resolve archive helper executable: %w", err)
	}
	if err := validateHelperPath(executable); err != nil {
		return fmt.Errorf("archive helper executable: %w", err)
	}
	args := []string{helperExecutable, "--archive-helper", "extract", "--archive", helperArchiveMount, "--stage", helperStageMount}
	cfg := helperContainerConfig(args, []string{
		archiveSpool.Name() + ":" + helperArchiveMount + ":ro",
		stageDir + ":" + helperStageMount + ":rw",
		executable + ":" + helperExecutable + ":ro",
	})
	return h.runArchiveHelper(ctx, cfg, io.Discard)
}

func (h *Host) runArchiveHelper(ctx context.Context, cfg client.ContainerCreateOptions, archiveOut io.Writer) (opErr error) {
	if err := ensureHelperImage(ctx, h.c, io.Discard); err != nil {
		return err
	}
	api := h.archiveAPI()
	created, err := api.ContainerCreate(ctx, cfg)
	if err != nil {
		return fmt.Errorf("create archive helper: %w", err)
	}
	// Ownership is recorded immediately after create, before attach/start or
	// any subsequent branch can fail.
	observedID := created.ID
	defer func() {
		cleanupErr := removeObservedHelper(api, observedID)
		if cleanupErr == nil {
			return
		}
		if opErr != nil {
			opErr = fmt.Errorf("%w (archive helper cleanup: %v)", opErr, cleanupErr)
		} else {
			opErr = fmt.Errorf("archive helper cleanup: %w", cleanupErr)
		}
	}()

	attached, err := api.ContainerAttach(ctx, observedID, client.ContainerAttachOptions{Stream: true, Stdout: true, Stderr: true, Logs: true})
	if err != nil {
		return fmt.Errorf("attach archive helper: %w", err)
	}
	defer attached.Close()
	wait := api.ContainerWait(ctx, observedID, client.ContainerWaitOptions{Condition: container.WaitConditionNotRunning})
	if _, err := api.ContainerStart(ctx, observedID, client.ContainerStartOptions{}); err != nil {
		return fmt.Errorf("start archive helper: %w", err)
	}
	diagnostics := &boundedBuffer{limit: maxHelperDiagnostics}
	// Both sinks are halted before the timeout path returns: the demux
	// goroutine outlives this call by however long the hijacked connection
	// takes to unblock, and it must never write to the caller's archive
	// writer after the caller has moved on (for export --stdout that writer
	// IS stdout, whose purity is a hard contract).
	archiveSink := &haltableWriter{w: archiveOut}
	diagnosticSink := &haltableWriter{w: diagnostics}
	streamErr := make(chan error, 1)
	go func() {
		_, err := stdcopy.StdCopy(archiveSink, diagnosticSink, attached.Reader)
		streamErr <- err
	}()
	select {
	case err := <-streamErr:
		if err != nil {
			return fmt.Errorf("stream archive helper: %w", err)
		}
	case <-ctx.Done():
		archiveSink.Halt()
		diagnosticSink.Halt()
		attached.Close()
		// Closing the attachment unblocks the demux read; bound the wait so a
		// wedged connection cannot hang the CLI after the deadline already
		// expired.
		select {
		case <-streamErr:
		case <-time.After(helperDrainTimeout):
		}
		return fmt.Errorf("archive helper timeout: %w", ctx.Err())
	}
	status, err := waitForHelper(ctx, wait)
	if err != nil {
		return err
	}
	if status != 0 {
		return fmt.Errorf("archive helper exited with status %d: %s", status, strings.TrimSpace(diagnostics.String()))
	}
	protocol := strings.TrimSpace(diagnostics.String())
	if !strings.HasSuffix(protocol, helperMarkerOK) {
		if strings.Contains(protocol, helperMarkerError) {
			return fmt.Errorf("archive helper protocol failure: %s", protocol)
		}
		return errors.New("archive helper protocol failure: missing DCTX-HELPER-OK")
	}
	return nil
}

func (h *Host) archiveAPI() archiveDockerAPI {
	if h.api != nil {
		return h.api
	}
	return h.c
}

// helperContainerConfig builds the pack/extract helper. CAP_SYS_ADMIN is the
// one capability added to Docker's default set: without it the kernel hides
// the trusted.* xattr namespace (overlay opaque-directory markers) from both
// listxattr and setxattr, so archives would silently lose layer semantics.
// The helper runs only the bind-mounted dcontext binary, with a read-only
// rootfs and no network, so the capability buys nothing beyond xattr access.
func helperContainerConfig(args, binds []string) client.ContainerCreateOptions {
	return client.ContainerCreateOptions{
		Config: &container.Config{
			Image:        HelperImage,
			Cmd:          args,
			AttachStdout: true,
			AttachStderr: true,
			Tty:          false,
		},
		HostConfig: &container.HostConfig{
			Binds:          binds,
			ReadonlyRootfs: true,
			CapAdd:         []string{"SYS_ADMIN"},
			NetworkMode:    container.NetworkMode("none"),
		},
	}
}

func waitForHelper(ctx context.Context, wait client.ContainerWaitResult) (int64, error) {
	select {
	case err := <-wait.Error:
		if err != nil {
			return 0, fmt.Errorf("wait archive helper: %w", err)
		}
	case result := <-wait.Result:
		return result.StatusCode, nil
	case <-ctx.Done():
		return 0, fmt.Errorf("archive helper timeout: %w", ctx.Err())
	}
	return 0, errors.New("archive helper wait returned without result")
}

func removeObservedHelper(api archiveDockerAPI, id string) error {
	if id == "" {
		return errors.New("archive helper returned empty container ID")
	}
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := api.ContainerRemove(cleanupCtx, id, client.ContainerRemoveOptions{Force: true})
	return err
}

func validateHelperPath(name string) error {
	if !filepath.IsAbs(name) {
		return fmt.Errorf("archive helper path must be absolute: %q", name)
	}
	clean := filepath.Clean(name)
	if clean != name {
		return fmt.Errorf("archive helper path must be canonical: %q", name)
	}
	if clean == "/" || strings.HasPrefix(clean, "/proc/") || strings.HasPrefix(clean, "/sys/") || strings.HasPrefix(clean, "/dev/") {
		return fmt.Errorf("archive helper path is outside allowed filesystem scope: %q", name)
	}
	return nil
}

func validateExpectedSource(source string, expected archive.SourceIdentity) error {
	if expected == (archive.SourceIdentity{}) {
		return errors.New("archive source identity is required")
	}
	if _, err := os.Stat(source); err != nil {
		return fmt.Errorf("archive source changed: %w", err)
	}
	return nil
}

// haltableWriter forwards writes until Halt, after which it drops them and
// reports success so the demux loop unwinds quietly.
//
// It exists because the stream demux runs in its own goroutine and can outlive
// runArchiveHelper when the context expires: without it, that goroutine keeps
// writing into a file the caller has already closed and removed, or into
// stdout after the command reported failure.
//
// Halt is deliberately atomic rather than mutex-guarded: a mutex held across
// the wrapped Write would make Halt block behind exactly the stuck write it is
// trying to abandon. The cost is a one-write window — a Write already past the
// flag check still lands. Closing the attachment and draining the goroutine
// (see runArchiveHelper) is what closes that window in practice; the flag is
// the backstop for a connection that refuses to unblock.
type haltableWriter struct {
	w      io.Writer
	halted atomic.Bool
}

func (h *haltableWriter) Write(p []byte) (int, error) {
	if h.halted.Load() {
		return len(p), nil
	}
	return h.w.Write(p)
}

func (h *haltableWriter) Halt() { h.halted.Store(true) }

type boundedBuffer struct {
	data  []byte
	limit int
	err   error
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if len(b.data)+len(p) > b.limit {
		b.err = errors.New("archive helper diagnostics exceed limit")
		return 0, b.err
	}
	b.data = append(b.data, p...)
	return len(p), nil
}

func (b *boundedBuffer) String() string { return string(b.data) }
