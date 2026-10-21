// Package lifecycle contains framework-free activate/deactivate orchestration.
package lifecycle

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/moby/moby/client"

	"dcontext/internal/archive"
	"dcontext/internal/contextops"
	"dcontext/internal/create"
	"dcontext/internal/dockerops"
	"dcontext/internal/registry"
)

// RunOptions carries injectable lifecycle dependencies. Production callers wire
// dockerops.Host and the context-store adapter; tests provide narrow fakes.
type RunOptions struct {
	Stderr    io.Writer
	Stdout    io.Writer
	Host      HostOps
	Ctx       CtxOps
	State     StateOps
	Waiter    Waiter
	Confirm   ConfirmFunc
	Archive   ArchiveOps
	Packer    ArchivePacker
	Extractor ArchiveExtractor
	Space     archive.SpaceChecker
	Now       func() time.Time
	// LockEnv takes another environment's mutation lock before activate stops
	// it as a rival; nil (tests) skips locking.
	LockEnv func(name string) (unlock func(), err error)
}

// RemoveConfirmationError is returned when normal removal is not explicitly
// confirmed. Callers should use --force only when bypassing confirmation is
// intentional.
const RemoveConfirmationError = "remove cancelled: confirmation required; answer 'yes' or use --force"

// ConfirmFunc authorizes destructive removal for a named environment.
type ConfirmFunc func(name string) error

// HostOps is the pinned host-daemon surface used by lifecycle operations.
type HostOps interface {
	ContainerState(ctx context.Context, name string) (dockerops.ContainerState, error)
	StartContainer(ctx context.Context, name string) error
	StopContainer(ctx context.Context, name string, timeoutSec int) error
	RemoveContainer(ctx context.Context, name string) error
	RemoveDataDir(ctx context.Context, path string) error
}

// ArchiveOps is the non-Docker part of the archive engine. Keeping it behind
// this seam lets lifecycle tests exercise ordering without a root helper.
type ArchiveOps interface {
	CaptureSourceIdentity(sourceDir string) (archive.SourceIdentity, error)
	Inspect(io.Reader) (archive.Inspection, error)
}

type archiveAdapter struct{}

func (archiveAdapter) CaptureSourceIdentity(sourceDir string) (archive.SourceIdentity, error) {
	return archive.CaptureSourceIdentity(sourceDir)
}

func (archiveAdapter) Inspect(in io.Reader) (archive.Inspection, error) {
	return archive.Inspect(in)
}

// ArchivePacker and ArchiveExtractor are implemented by the pinned host. The
// helper is deliberately not hidden behind a pathname: import always passes a
// descriptor-backed immutable spool.
type ArchivePacker interface {
	PackEnvironment(context.Context, string, string, archive.SourceIdentity, io.Writer) error
}

type ArchiveExtractor interface {
	ExtractEnvironment(context.Context, *os.File, string) error
}

type ImageHost interface {
	InspectImage(context.Context, string) (dockerops.ImageState, error)
	PullImageState(context.Context, string, io.Writer) (dockerops.ImageState, error)
	ImageAvailable(context.Context, string) (bool, error)
	RemoveImage(context.Context, string) error
}

type ImportHost interface {
	HostOps
	ArchiveExtractor
	ImageHost
	RunContainer(context.Context, client.ContainerCreateOptions) (string, error)
	ContainerExists(context.Context, string) (bool, error)
}

type SnapshotHost interface {
	ContainerSnapshot(context.Context, string) (dockerops.ContainerSnapshot, error)
}

// ImportContext is the CLI-backed context surface needed by import. CtxOps is
// kept narrow for existing activate/deactivate/remove fakes and callers.
type ImportContext interface {
	CtxOps
	Exists(context.Context, string) (bool, error)
	Create(context.Context, string, int, string) error
}

// CtxOps is the Docker context-store surface used by lifecycle operations.
type CtxOps interface {
	Current() (string, error)
	Use(ctx context.Context, name string) error
	Remove(ctx context.Context, name string) error
}

// StateOps isolates env.json persistence from lifecycle orchestration.
type StateOps interface {
	Read(path string) (registry.Env, error)
	Write(path string, env registry.Env) error
}

// Waiter waits for an environment daemon to answer over its TLS endpoint.
type Waiter interface {
	WaitReady(ctx context.Context, port int, certDir string) error
}

type waiterFunc func(context.Context, int, string) error

func (f waiterFunc) WaitReady(ctx context.Context, port int, certDir string) error {
	return f(ctx, port, certDir)
}

type contextAdapter struct{}

func (contextAdapter) Current() (string, error) {
	return contextops.CurrentContext()
}

func (contextAdapter) Use(ctx context.Context, name string) error {
	return contextops.Use(ctx, name)
}

func (contextAdapter) Remove(ctx context.Context, name string) error {
	return contextops.Remove(ctx, name)
}

type stateAdapter struct{}

func (stateAdapter) Read(path string) (registry.Env, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return registry.Env{}, err
	}
	var env registry.Env
	if err := json.Unmarshal(b, &env); err != nil {
		return registry.Env{}, err
	}
	return env, nil
}

func (stateAdapter) Write(path string, env registry.Env) error {
	return registry.WriteEnv(path, env)
}

func (o RunOptions) withDefaults() RunOptions {
	if o.Stderr == nil {
		o.Stderr = io.Discard
	}
	if o.Stdout == nil {
		o.Stdout = os.Stdout
	}
	if o.Ctx == nil {
		o.Ctx = contextAdapter{}
	}
	if o.State == nil {
		o.State = stateAdapter{}
	}
	if o.Waiter == nil {
		o.Waiter = waiterFunc(create.WaitReady)
	}
	if o.Confirm == nil {
		o.Confirm = func(string) error { return fmt.Errorf("%s", RemoveConfirmationError) }
	}
	if o.Archive == nil {
		o.Archive = archiveAdapter{}
	}
	if o.Packer == nil {
		if packer, ok := o.Host.(ArchivePacker); ok {
			o.Packer = packer
		}
	}
	if o.Extractor == nil {
		if extractor, ok := o.Host.(ArchiveExtractor); ok {
			o.Extractor = extractor
		}
	}
	if o.Space == nil {
		o.Space = archive.NewStatfsSpaceChecker()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return o
}

// cleanupTimeout bounds one rollback or teardown sequence. It is generous
// because a sequence may delete a large dind data directory through a helper.
const cleanupTimeout = 5 * time.Minute

// cleanupContext derives the context for rollback and teardown. It drops the
// parent's cancellation — an interrupted command must still release what it
// created — but keeps its values and bounds the work so a wedged daemon cannot
// hang the CLI forever.
func cleanupContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
}

// Guard blocks mutating lifecycle commands when ambient Docker environment
// variables override context selection. Read-only callers pass mutating=false.
func Guard(ctx context.Context, mutating bool) error {
	_ = ctx
	if !mutating {
		return nil
	}
	if err := contextops.CheckEnvVars(); err != nil {
		return fmt.Errorf("docker context guard: %w", err)
	}
	return nil
}
