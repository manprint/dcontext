package lifecycle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/distribution/reference"
	"github.com/moby/moby/client"
	godigest "github.com/opencontainers/go-digest"

	"dcontext/internal/archive"
	"dcontext/internal/create"
	"dcontext/internal/dockerops"
	"dcontext/internal/registry"
)

// ImportSource is a descriptor-backed, immutable archive copy. The original
// command-line pathname is never used after this object is created.
type ImportSource struct {
	File         *os.File
	Inspection   archive.Inspection
	ArchiveHash  string
	SourcePath   string
	FileID       FileIdentity
	OverrideName string // --name flag value; applied after reinspection
}

// ImportSpoolDir is the private directory import spools live in. It sits
// under the state root rather than $TMPDIR: the archive helper bind-mounts
// the spool into a container, so it must be where the Docker daemon already
// sees dcontext's files (the environments live beside it), and a tmpfs /tmp
// would hold a multi-gigabyte archive in RAM. The spool functions create it
// only once the input passed its own checks.
func ImportSpoolDir(stateRoot string) string {
	return filepath.Join(stateRoot, "tmp")
}

// spoolPattern names import spools; sweepSpools matches on it.
const spoolPattern = ".dcontext-import-*.spool"

// spoolOrphanAge keeps the sweep off a spool whose creator has not taken its
// lock yet: CreateTemp and Flock are two calls.
const spoolOrphanAge = time.Minute

// createSpool opens a new private spool file in dir ("" = $TMPDIR). The
// spool carries an exclusive flock for as long as it is open, so a later
// sweep can tell it from the orphan of a hard-killed import.
func createSpool(dir string) (*os.File, error) {
	if dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("create import spool directory: %w", err)
		}
		sweepSpools(dir, spoolOrphanAge)
	}
	spool, err := os.CreateTemp(dir, spoolPattern)
	if err != nil {
		return nil, fmt.Errorf("create immutable import spool: %w", err)
	}
	if err := syscall.Flock(int(spool.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = spool.Close()
		_ = os.Remove(spool.Name())
		return nil, fmt.Errorf("lock immutable import spool: %w", err)
	}
	return spool, nil
}

// sweepSpools removes spools that a hard-killed import (the third Ctrl-C, or
// SIGKILL) left behind: nothing else would reclaim a possibly multi-gigabyte
// file under the state root. A live import holds its spool's flock, so only
// orphans older than minAge can be locked here. Best effort.
func sweepSpools(dir string, minAge time.Duration) {
	matches, _ := filepath.Glob(filepath.Join(dir, spoolPattern))
	for _, path := range matches {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || time.Since(info.ModTime()) < minAge {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
			_ = os.Remove(path)
		}
		_ = f.Close()
	}
}

// SpoolFromReader copies an io.Reader (e.g. stdin pipe) to a private
// temporary file in dir ("" = $TMPDIR) and validates the archive. It is
// identical to SpoolImport except that it accepts any io.Reader and sets
// SourcePath to "" (empty string sentinel) so the caller can skip
// SourcePathChanged.
func SpoolFromReader(r io.Reader, dir string) (*ImportSource, error) {
	if r == nil {
		return nil, errors.New("import archive is required")
	}
	spool, err := createSpool(dir)
	if err != nil {
		return nil, err
	}
	remove := true
	defer func() {
		if remove {
			_ = spool.Close()
			_ = os.Remove(spool.Name())
		}
	}()
	if _, err := io.Copy(spool, r); err != nil {
		return nil, fmt.Errorf("copy import archive: %w", err)
	}
	if err := spool.Sync(); err != nil {
		return nil, fmt.Errorf("sync immutable import spool: %w", err)
	}
	if _, err := spool.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	inspection, err := archive.Inspect(spool)
	if err != nil {
		return nil, err
	}
	hash, err := hashSeekable(spool)
	if err != nil {
		return nil, err
	}
	if _, err := spool.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	remove = false
	// SourcePath: empty string signals stdin — SourcePathChanged will be skipped
	return &ImportSource{File: spool, Inspection: inspection, ArchiveHash: hash, SourcePath: ""}, nil
}

type FileIdentity struct {
	Device  uint64
	Inode   uint64
	Size    int64
	ModTime int64
}

// SpoolImport validates a regular seekable input and copies it to a private
// temporary file in dir ("" = $TMPDIR) before any environment lock or Docker
// operation.
func SpoolImport(input *os.File, dir string) (*ImportSource, error) {
	if input == nil {
		return nil, errors.New("import archive is required")
	}
	info, err := input.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat import archive: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("import archive must be a regular file")
	}
	if _, err := input.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("import archive must be seekable: %w", err)
	}
	spool, err := createSpool(dir)
	if err != nil {
		return nil, err
	}
	remove := true
	defer func() {
		if remove {
			_ = spool.Close()
			_ = os.Remove(spool.Name())
		}
	}()
	if _, err := io.Copy(spool, input); err != nil {
		return nil, fmt.Errorf("copy import archive: %w", err)
	}
	if err := spool.Sync(); err != nil {
		return nil, fmt.Errorf("sync immutable import spool: %w", err)
	}
	if _, err := spool.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	inspection, err := archive.Inspect(spool)
	if err != nil {
		return nil, err
	}
	hash, err := hashSeekable(spool)
	if err != nil {
		return nil, err
	}
	if _, err := spool.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	remove = false
	return &ImportSource{File: spool, Inspection: inspection, ArchiveHash: hash, SourcePath: input.Name(), FileID: fileIdentity(info)}, nil
}

func fileIdentity(info os.FileInfo) FileIdentity {
	identity := FileIdentity{Size: info.Size(), ModTime: info.ModTime().UnixNano()}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		identity.Device = uint64(stat.Dev)
		identity.Inode = uint64(stat.Ino)
	}
	return identity
}

// SourcePathChanged detects replacement or mutation of the caller's original
// pathname without ever using that pathname for extraction.
func SourcePathChanged(path string, source *ImportSource) (bool, error) {
	if source == nil {
		return true, errors.New("import source is required")
	}
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return true, nil
		}
		return false, err
	}
	if !info.Mode().IsRegular() || fileIdentity(info) != source.FileID {
		return true, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	hash, hashErr := hashSeekable(file)
	_ = file.Close()
	if hashErr != nil {
		return false, hashErr
	}
	return hash != source.ArchiveHash, nil
}

// InspectImportPath is a read-only convenience for command and tests that
// need the archive identity before lock acquisition.
func InspectImportPath(path string) (*ImportSource, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	source, err := SpoolImport(file, "")
	_ = file.Close()
	return source, err
}

// TargetName is the environment this source will be imported as: the --name
// override when set, otherwise the archive's own root name. Callers must
// acquire the mutation lock on THIS name — it is the only environment the
// import mutates.
func (s *ImportSource) TargetName() string {
	if s == nil {
		return ""
	}
	if s.OverrideName != "" {
		return s.OverrideName
	}
	return s.Inspection.RootName
}

func (s *ImportSource) Close() error {
	if s == nil || s.File == nil {
		return nil
	}
	name := s.File.Name()
	err := s.File.Close()
	if removeErr := os.Remove(name); err == nil {
		err = removeErr
	}
	return err
}

// Import applies a fully inspected immutable source. Callers acquire the
// canonical mutation lock using source.TargetName() before calling it — the
// override name when --name was given, the archive root name otherwise.
func Import(ctx context.Context, root string, source *ImportSource, force bool, opts RunOptions) error {
	opts = opts.withDefaults()
	if err := Guard(ctx, true); err != nil {
		return err
	}
	if source == nil || source.File == nil {
		return errors.New("import archive source is required")
	}
	if err := reinspectSource(source); err != nil {
		return err
	}
	// Apply the --name override after reinspection (which resets Inspection).
	// env.json must carry the target name on every path — normal and forced —
	// or the registry entry disagrees with its own directory, container and
	// context.
	name := source.TargetName()
	source.Inspection.RootName = name
	source.Inspection.Env.Name = name
	if err := create.ValidateName(name); err != nil {
		return err
	}
	spaceTarget := root
	if !pathExists(spaceTarget) {
		spaceTarget = filepath.Dir(spaceTarget)
	}
	if err := opts.Space.Check(spaceTarget, source.Inspection.Required.Total); err != nil {
		return err
	}
	envDir := filepath.Join(root, name)
	ctxName := "dcontext-" + name
	state, err := opts.Host.ContainerState(ctx, ctxName)
	if err != nil {
		return fmt.Errorf("check import container '%s': %w", name, err)
	}
	ctxOps, ok := opts.Ctx.(ImportContext)
	if !ok {
		return errors.New("import context adapter is unavailable")
	}
	ctxExists, err := ctxOps.Exists(ctx, ctxName)
	if err != nil {
		return fmt.Errorf("check import context '%s': %w", name, err)
	}
	if !force && (pathExists(envDir) || state.Exists || ctxExists) {
		return fmt.Errorf("environment '%s' already exists (use --force to replace it)", name)
	}
	if opts.Extractor == nil {
		return errors.New("import archive extractor is unavailable")
	}
	replacedPort := 0
	if force && state.Running {
		if old, readErr := opts.State.Read(filepath.Join(envDir, "env.json")); readErr == nil {
			replacedPort = old.Port
		}
	}
	archivedPort := source.Inspection.Env.Port
	port, releasePort, err := importPort(root, name, archivedPort, replacedPort)
	if err != nil {
		return err
	}
	defer releasePort()
	if port != archivedPort {
		if archivedPort > 0 {
			fmt.Fprintf(opts.Stderr, "warning: archived port %d is taken on this host — environment '%s' gets port %d\n", archivedPort, name, port)
		} else {
			fmt.Fprintf(opts.Stderr, "warning: archive records no port — environment '%s' gets port %d\n", name, port)
		}
		source.Inspection.Env.Port = port
	}
	imageRef, imageOwned, err := preflightImage(ctx, source.Inspection.Env, opts)
	if err != nil {
		return err
	}
	imageHandled := false
	defer func() {
		if imageOwned && !imageHandled {
			cleanupCtx, cancel := cleanupContext(ctx)
			defer cancel()
			_ = opts.Host.(ImageHost).RemoveImage(cleanupCtx, imageRef)
		}
	}()
	if err := os.MkdirAll(root, 0o700); err != nil {
		return fmt.Errorf("create import environment root: %w", err)
	}

	stage, err := os.MkdirTemp(filepath.Dir(envDir), "."+name+"-import-stage-*")
	if err != nil {
		return fmt.Errorf("create import stage: %w", err)
	}
	stageKept := true
	defer func() {
		if stageKept {
			cleanupCtx, cancel := cleanupContext(ctx)
			defer cancel()
			_ = cleanupImportDir(cleanupCtx, opts, stage)
		}
	}()
	// The archive engine materializes the validated root contents directly into
	// its destination. Give it a named child so the sibling stage itself can be
	// discarded after the atomic rename and rollback journal remains explicit.
	extractionStage := filepath.Join(stage, name)
	if err := os.MkdirAll(extractionStage, 0o700); err != nil {
		return fmt.Errorf("create named import stage: %w", err)
	}
	if err := opts.Extractor.ExtractEnvironment(ctx, source.File, extractionStage); err != nil {
		return fmt.Errorf("extract import archive: %w", err)
	}
	stagedEnv := extractionStage

	if !force {
		err := normalImport(ctx, root, name, stagedEnv, imageRef, source.Inspection.Env, opts, &stageKept)
		if err != nil {
			return err
		}
		imageHandled = true
		return nil
	}
	oldSnapshot := dockerops.ContainerSnapshot{Exists: state.Exists, Running: state.Running}
	if snapshotter, ok := opts.Host.(SnapshotHost); ok {
		oldSnapshot, err = snapshotter.ContainerSnapshot(ctx, ctxName)
		if err != nil {
			return fmt.Errorf("journal old container '%s': %w", name, err)
		}
	}
	err = forceImport(ctx, root, name, stagedEnv, imageRef, source.Inspection.Env, oldSnapshot, ctxExists, opts, &stageKept)
	if err != nil {
		return err
	}
	imageHandled = true
	return nil
}

// importPort keeps the archive's recorded port when this host can honor it and
// reserves a fresh one otherwise: a port another environment records, or one
// something already listens on, would make the imported daemon collide (or
// answer readiness with a foreign CA). A forced import may reuse the port of
// the running daemon it replaces — that daemon stops before the new one
// starts — so only that case skips the listen probe.
func importPort(root, name string, archived, replaced int) (int, func(), error) {
	stateRoot := filepath.Dir(root)
	release, ok, err := registry.ClaimPort(stateRoot, archived, name, archived != replaced)
	if err != nil {
		return 0, nil, fmt.Errorf("claim import port %d: %w", archived, err)
	}
	if ok {
		return archived, release, nil
	}
	port, release, err := registry.ReservePort(stateRoot)
	if err != nil {
		return 0, nil, fmt.Errorf("reserve import port: %w", err)
	}
	return port, release, nil
}

func reinspectSource(source *ImportSource) error {
	if _, err := source.File.Seek(0, io.SeekStart); err != nil {
		return err
	}
	inspection, err := archive.Inspect(source.File)
	if err != nil {
		return err
	}
	hash, err := hashSeekable(source.File)
	if err != nil {
		return err
	}
	if hash != source.ArchiveHash || inspection.ArchiveIdentity != source.Inspection.ArchiveIdentity || inspection.RootName != source.Inspection.RootName {
		return errors.New("import archive changed after validation")
	}
	source.Inspection = inspection
	_, err = source.File.Seek(0, io.SeekStart)
	return err
}

func normalImport(ctx context.Context, root, name, staged, imageRef string, env registry.Env, opts RunOptions, stageKept *bool) error {
	envDir := filepath.Join(root, name)
	ctxName := "dcontext-" + name
	ctxOps := opts.Ctx.(ImportContext)
	if err := os.Rename(staged, envDir); err != nil {
		return fmt.Errorf("swap imported environment: %w", err)
	}
	_ = os.Remove(filepath.Dir(staged))
	*stageKept = false
	ownedCtx := false
	ownedContainer := ""
	rollback := func(cause error) error {
		// Rollback outlives an interrupted command: it must still release
		// everything this run created.
		rctx, cancel := cleanupContext(ctx)
		defer cancel()
		var rollbackErrs []string
		if ownedContainer != "" {
			if err := opts.Host.RemoveContainer(rctx, ownedContainer); err != nil {
				rollbackErrs = append(rollbackErrs, "rollback remove container: "+err.Error())
			}
		}
		if ownedCtx {
			if err := ctxOps.Remove(rctx, ctxName); err != nil {
				rollbackErrs = append(rollbackErrs, "rollback remove context: "+err.Error())
			}
		}
		// A pulled image is released by Import's deferred cleanup, which runs
		// after this rollback has removed the container using it.
		if err := cleanupImportDir(rctx, opts, envDir); err != nil {
			rollbackErrs = append(rollbackErrs, "rollback cleanup directory: "+err.Error())
		}
		if len(rollbackErrs) == 0 {
			if pathExists(envDir) {
				_ = os.RemoveAll(envDir)
			}
			return fmt.Errorf("import failed: %w; rollback: complete", cause)
		}
		return fmt.Errorf("import failed: %v; rollback: %s", cause, strings.Join(rollbackErrs, "; "))
	}
	if err := ctxOps.Create(ctx, name, env.Port, filepath.Join(envDir, "certs")); err != nil {
		return rollback(fmt.Errorf("create context: %w", err))
	}
	ownedCtx = true
	runner, ok := opts.Host.(interface {
		RunContainer(context.Context, client.ContainerCreateOptions) (string, error)
	})
	if !ok {
		return rollback(errors.New("import container runner is unavailable"))
	}
	ownedContainer, err := runner.RunContainer(ctx, dockerops.EnvContainerConfig(ctxName, imageRef, filepath.Join(envDir, "data"), filepath.Join(envDir, "certs"), env.Port))
	if err != nil {
		return rollback(fmt.Errorf("start container: %w", err))
	}
	if err := opts.Waiter.WaitReady(ctx, env.Port, filepath.Join(envDir, "certs")); err != nil {
		return rollback(fmt.Errorf("wait readiness: %w", err))
	}
	env.Status = "running"
	env.Name = name
	if err := opts.State.Write(filepath.Join(envDir, "env.json"), env); err != nil {
		return rollback(fmt.Errorf("write state: %w", err))
	}
	return nil
}

func forceImport(ctx context.Context, root, name, staged, imageRef string, newEnv registry.Env, oldState dockerops.ContainerSnapshot, oldContext bool, opts RunOptions, stageKept *bool) error {
	envDir := filepath.Join(root, name)
	ctxName := "dcontext-" + name
	ctxOps := opts.Ctx.(ImportContext)
	oldEnv := registry.Env{}
	if pathExists(filepath.Join(envDir, "env.json")) {
		var readErr error
		oldEnv, readErr = opts.State.Read(filepath.Join(envDir, "env.json"))
		if readErr != nil {
			return fmt.Errorf("journal old state: %w", readErr)
		}
	}
	current, err := opts.Ctx.Current()
	if err != nil {
		return fmt.Errorf("read current context: %w", err)
	}
	previous := oldEnv.PreviousContext
	if previous == "" {
		previous = newEnv.PreviousContext
	}
	if previous == "" {
		previous = "default"
	}
	switched := false
	if current == ctxName {
		if err := opts.Ctx.Use(ctx, previous); err != nil {
			return fmt.Errorf("switch away from current context '%s': %w", ctxName, err)
		}
		verified, err := opts.Ctx.Current()
		if err != nil || verified == ctxName {
			if err != nil {
				return fmt.Errorf("verify switch away from current context: %w", err)
			}
			return errors.New("verify switch away from current context: target remains current")
		}
		switched = true
	}
	restoreCurrent := func(cause error) error {
		if switched {
			if e := opts.Ctx.Use(ctx, ctxName); e != nil {
				return fmt.Errorf("%v; current-context restoration: %w", cause, e)
			}
		}
		return cause
	}
	// Dot-prefixed so the registry scan never lists the backup as an
	// environment of its own.
	backup := filepath.Join(root, "."+name+".import-backup")
	if pathExists(backup) {
		return restoreCurrent(fmt.Errorf("import backup already exists: %s", backup))
	}
	oldStopped, oldContainerRemoved, oldCtxRemoved, swapped := false, false, false, false
	ownedCtx, ownedContainer := false, ""
	runner, runnerOK := opts.Host.(interface {
		RunContainer(context.Context, client.ContainerCreateOptions) (string, error)
	})
	rollback := func(cause error) error {
		// Rollback outlives an interrupted command: the old environment must
		// be restored even when the command context is already cancelled.
		rctx, cancel := cleanupContext(ctx)
		defer cancel()
		var errs []string
		if ownedContainer != "" {
			if e := opts.Host.RemoveContainer(rctx, ownedContainer); e != nil {
				errs = append(errs, "rollback remove new container: "+e.Error())
			}
		}
		if ownedCtx {
			if e := ctxOps.Remove(rctx, ctxName); e != nil {
				errs = append(errs, "rollback remove new context: "+e.Error())
			}
		}
		// A pulled image is released by Import's deferred cleanup.
		if swapped {
			if e := cleanupImportDir(rctx, opts, envDir); e != nil {
				errs = append(errs, "rollback cleanup new directory: "+e.Error())
			}
			if pathExists(envDir) {
				_ = os.Remove(envDir)
			}
			if pathExists(backup) {
				if e := os.Rename(backup, envDir); e != nil {
					errs = append(errs, "rollback restore old directory: "+e.Error())
				}
			}
		}
		if oldCtxRemoved {
			if e := ctxOps.Create(rctx, name, oldEnv.Port, filepath.Join(envDir, "certs")); e != nil {
				errs = append(errs, "rollback recreate old context: "+e.Error())
			}
		}
		if oldStopped && oldState.Exists && !oldContainerRemoved && oldState.Running {
			if e := opts.Host.StartContainer(rctx, ctxName); e != nil {
				errs = append(errs, "rollback restart old container: "+e.Error())
			} else if oldState.Running {
				if e := opts.Waiter.WaitReady(rctx, oldEnv.Port, filepath.Join(envDir, "certs")); e != nil {
					errs = append(errs, "rollback wait old container: "+e.Error())
				}
			}
		}
		if oldContainerRemoved && oldState.Exists && runnerOK {
			cfg := oldState.Config
			if cfg.Name == "" {
				cfg = dockerops.EnvContainerConfig(ctxName, imageReference(oldEnv), filepath.Join(envDir, "data"), filepath.Join(envDir, "certs"), oldEnv.Port)
			}
			var e error
			if oldState.Running {
				_, e = runner.RunContainer(rctx, cfg)
			} else {
				if creator, ok := opts.Host.(interface {
					CreateContainer(context.Context, client.ContainerCreateOptions) (string, error)
				}); ok {
					_, e = creator.CreateContainer(rctx, cfg)
				} else {
					e = errors.New("container creator unavailable for stopped journal state")
				}
			}
			if e != nil {
				errs = append(errs, "rollback recreate old container: "+e.Error())
			}
		}
		if switched {
			if e := opts.Ctx.Use(rctx, ctxName); e != nil {
				errs = append(errs, "rollback restore current context: "+e.Error())
			}
		}
		if len(errs) == 0 {
			return fmt.Errorf("import failed: %w; rollback: complete", cause)
		}
		return fmt.Errorf("import failed: %v; rollback: %s", cause, strings.Join(errs, "; "))
	}
	if oldState.Exists {
		if err := opts.Host.StopContainer(ctx, ctxName, 10); err != nil {
			return rollback(fmt.Errorf("stop old container: %w", err))
		}
		oldStopped = true
		if err := opts.Host.RemoveContainer(ctx, ctxName); err != nil {
			return rollback(fmt.Errorf("remove old container: %w", err))
		}
		oldContainerRemoved = true
	}
	if oldContext {
		if err := ctxOps.Remove(ctx, ctxName); err != nil {
			return rollback(fmt.Errorf("remove old context: %w", err))
		}
		oldCtxRemoved = true
	}
	if pathExists(envDir) {
		if err := os.Rename(envDir, backup); err != nil {
			return rollback(fmt.Errorf("rename old environment to backup: %w", err))
		}
	}
	if err := os.Rename(staged, envDir); err != nil {
		return rollback(fmt.Errorf("rename staged environment live: %w", err))
	}
	_ = os.Remove(filepath.Dir(staged))
	*stageKept = false
	swapped = true
	if err := ctxOps.Create(ctx, name, newEnv.Port, filepath.Join(envDir, "certs")); err != nil {
		return rollback(fmt.Errorf("create new context: %w", err))
	}
	ownedCtx = true
	if !runnerOK {
		return rollback(errors.New("import container runner is unavailable"))
	}
	ownedContainer, err = runner.RunContainer(ctx, dockerops.EnvContainerConfig(ctxName, imageRef, filepath.Join(envDir, "data"), filepath.Join(envDir, "certs"), newEnv.Port))
	if err != nil {
		return rollback(fmt.Errorf("start new container: %w", err))
	}
	if err := opts.Waiter.WaitReady(ctx, newEnv.Port, filepath.Join(envDir, "certs")); err != nil {
		return rollback(fmt.Errorf("wait new readiness: %w", err))
	}
	newEnv.Status = "running"
	if err := opts.State.Write(filepath.Join(envDir, "env.json"), newEnv); err != nil {
		return rollback(fmt.Errorf("write new state: %w", err))
	}
	if pathExists(backup) {
		cleanupCtx, cancel := cleanupContext(ctx)
		defer cancel()
		if err := cleanupImportDir(cleanupCtx, opts, backup); err != nil {
			return fmt.Errorf("import committed; cleanup backup: %w", err)
		}
		if pathExists(backup) {
			if err := os.Remove(backup); err != nil {
				return fmt.Errorf("import committed; cleanup backup path: %w", err)
			}
		}
	}
	return nil
}

// preflightImage makes the archived image build available and returns the
// reference the imported container must run. The tag recorded in env.json is
// tried first; when it now names a different build (the tag moved upstream, or
// a newer pull retagged it locally) the archived digest is still addressable,
// so the image is pulled by digest and the container pins it. owned reports
// that this run pulled the returned reference, so the caller must release it
// on rollback.
func preflightImage(ctx context.Context, env registry.Env, opts RunOptions) (string, bool, error) {
	host, ok := opts.Host.(ImageHost)
	if !ok {
		return "", false, errors.New("import image verifier is unavailable")
	}
	ref := imageReference(env)
	state, owned, err := ensureImage(ctx, host, ref, opts.Stderr)
	if err != nil {
		return "", false, err
	}
	release := func() {
		if owned {
			rctx, cancel := cleanupContext(ctx)
			defer cancel()
			_ = host.RemoveImage(rctx, ref)
		}
	}
	verifyErr := verifyImageState(ref, env.Digest, state)
	if errors.Is(verifyErr, errImageDigestMismatch) {
		pinned, pinErr := pinnedReference(ref, env.Digest)
		if pinErr != nil {
			release()
			return "", false, fmt.Errorf("%w (cannot pin %q: %v)", verifyErr, env.Digest, pinErr)
		}
		release()
		fmt.Fprintf(opts.Stderr, "warning: image '%s' no longer resolves to the archived build — pulling %s\n", ref, pinned)
		ref = pinned
		state, owned, err = ensureImage(ctx, host, ref, opts.Stderr)
		if err != nil {
			return "", false, err
		}
		verifyErr = verifyImageState(ref, env.Digest, state)
	}
	if verifyErr != nil {
		release()
		return "", false, verifyErr
	}
	available, err := host.ImageAvailable(ctx, state.ID)
	if err != nil || !available {
		release()
		if err != nil {
			return "", false, fmt.Errorf("verify archived image availability: %w", err)
		}
		return "", false, fmt.Errorf("archived image '%s' is unavailable", ref)
	}
	return ref, owned, nil
}

// ensureImage inspects ref and pulls it when absent; owned reports the pull.
func ensureImage(ctx context.Context, host ImageHost, ref string, progress io.Writer) (dockerops.ImageState, bool, error) {
	state, err := host.InspectImage(ctx, ref)
	if err != nil {
		if !errors.Is(err, dockerops.ErrImageNotFound) {
			return dockerops.ImageState{}, false, fmt.Errorf("inspect archived image '%s': %w", ref, err)
		}
		state = dockerops.ImageState{}
	}
	if state.Exists {
		return state, false, nil
	}
	state, err = host.PullImageState(ctx, ref, progress)
	if err != nil {
		return dockerops.ImageState{}, false, fmt.Errorf("pull archived image '%s': %w", ref, err)
	}
	return state, true, nil
}

// pinnedReference turns a tag reference into the repository@digest form of
// the archived build.
func pinnedReference(ref, digest string) (string, error) {
	named, err := reference.ParseNormalizedNamed(ref)
	if err != nil {
		return "", err
	}
	parsed, err := godigest.Parse(digest)
	if err != nil {
		return "", err
	}
	pinned, err := reference.WithDigest(reference.TrimNamed(named), parsed)
	if err != nil {
		return "", err
	}
	return reference.FamiliarString(pinned), nil
}

var errImageDigestMismatch = errors.New("archived image digest mismatch")

func verifyImageState(ref, digest string, state dockerops.ImageState) error {
	if !state.Exists || state.ID == "" || !state.Available {
		return fmt.Errorf("archived image '%s' is unavailable", ref)
	}
	// One image ID routinely carries several tags (docker:29.9-dind and
	// docker:29.9.1-dind are the same build), so the reference only has to be
	// among them — the first tag is not authoritative. A digest reference
	// never appears in RepoTags; the digest check below is its identity.
	if len(state.RepoTags) > 0 && !isDigestReference(ref) && !hasRepoTag(state.RepoTags, ref) {
		return fmt.Errorf("archived image tag mismatch: got %q want %q", state.RepoTags, ref)
	}
	if digest == "" {
		return errors.New("archive env.json has no image digest")
	}
	for _, candidate := range state.RepoDigests {
		if candidate == digest || strings.HasSuffix(candidate, "@"+digest) {
			return nil
		}
	}
	return fmt.Errorf("%w: want %s", errImageDigestMismatch, digest)
}

func isDigestReference(ref string) bool {
	named, err := reference.ParseNormalizedNamed(ref)
	if err != nil {
		return false
	}
	_, canonical := named.(reference.Canonical)
	return canonical
}

// hasRepoTag reports whether ref names one of tags. Both sides are normalized
// so "docker:29.9-dind" matches "docker.io/library/docker:29.9-dind".
func hasRepoTag(tags []string, ref string) bool {
	want := normalizedRef(ref)
	for _, tag := range tags {
		if normalizedRef(tag) == want {
			return true
		}
	}
	return false
}

func normalizedRef(ref string) string {
	named, err := reference.ParseNormalizedNamed(ref)
	if err != nil {
		return ref
	}
	return named.String()
}

// imageReference returns the ref to pull for an imported env (D-54 custom
// envs, D-37 legacy archives). It delegates to registry.ImageRef so import
// and list can never disagree about an environment's image.
func imageReference(env registry.Env) string {
	return registry.ImageRef(env)
}

func cleanupImportDir(ctx context.Context, opts RunOptions, dir string) error {
	if !pathExists(dir) {
		return nil
	}
	if err := opts.Host.RemoveDataDir(ctx, dir); err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

func pathExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func hashSeekable(file *os.File) (string, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	h := sha256.New()
	if _, err := io.Copy(h, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
