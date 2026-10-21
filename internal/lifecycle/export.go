package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"dcontext/internal/archive"
	"dcontext/internal/create"
	"dcontext/internal/registry"
)

const archiveTimestamp = "20060102T150405Z"

var notifySIGPIPE = signal.Notify

// packWithSIGPIPE runs pack with SIGPIPE caught, so a reader that closes the
// pipe early (`| head`) ends the export with exit 0 (EXP-03) instead of a
// signal death. brokenPipe reports exactly that case: the stream on stdout is
// then truncated, and the caller must not claim a complete export.
func packWithSIGPIPE(pack func() error, notify func(chan<- os.Signal, ...os.Signal), channelFactory func() chan os.Signal) (brokenPipe bool, err error) {
	ch := channelFactory()
	defer close(ch)
	for {
		select {
		case <-ch:
		default:
			goto drainedBeforePack
		}
	}

drainedBeforePack:
	notify(ch, syscall.SIGPIPE)
	defer signal.Stop(ch)
	packErr := pack()
	sawSIGPIPE := false
	for {
		select {
		case sig := <-ch:
			if sig == syscall.SIGPIPE {
				sawSIGPIPE = true
			}
		default:
			if errors.Is(packErr, syscall.EPIPE) || (packErr == nil && sawSIGPIPE) {
				return true, nil
			}
			return false, packErr
		}
	}
}

// Export validates all local state and live preconditions before creating any
// output. The caller owns the per-environment lock for the duration.
func Export(ctx context.Context, root, name, outputDir string, opts RunOptions) error {
	opts = opts.withDefaults()
	if err := Guard(ctx, true); err != nil {
		return err
	}
	if err := create.ValidateName(name); err != nil {
		return err
	}
	if outputDir == "" {
		return errors.New("export output directory is required")
	}
	envDir := filepath.Join(root, name)
	envPath := filepath.Join(envDir, "env.json")
	env, err := opts.State.Read(envPath)
	if err != nil {
		return fmt.Errorf("read environment '%s': %w", name, err)
	}
	if err := validateExportEnvValue(env, name); err != nil {
		return err
	}
	identity, err := opts.Archive.CaptureSourceIdentity(envDir)
	if err != nil {
		return fmt.Errorf("capture environment '%s': %w", name, err)
	}
	state, err := opts.Host.ContainerState(ctx, "dcontext-"+name)
	if err != nil {
		return fmt.Errorf("check container '%s': %w", name, err)
	}
	if state.Running {
		return fmt.Errorf("environment '%s' is active — deactivate it first", name)
	}
	current, err := opts.Ctx.Current()
	if err != nil {
		return fmt.Errorf("read current context: %w", err)
	}
	if current == "dcontext-"+name {
		return fmt.Errorf("cannot export environment '%s' while its context is current", name)
	}

	// Last observable validation before any output exists: a re-read after the
	// caller's lock-acquisition boundary. Pack itself repeats the identity
	// check before the first byte and after traversal, so a single check here
	// is the complete contract.
	if err := revalidateExportSource(opts, envPath, envDir, name, identity); err != nil {
		return err
	}
	if err := os.MkdirAll(outputDir, 0o700); err != nil {
		return fmt.Errorf("create export output directory: %w", err)
	}
	final := filepath.Join(outputDir, fmt.Sprintf("%s-%s.tar.zst", name, opts.Now().UTC().Format(archiveTimestamp)))
	tmp, err := os.CreateTemp(outputDir, "."+name+"-export-*.tmp")
	if err != nil {
		return fmt.Errorf("create export temporary file: %w", err)
	}
	tmpName := tmp.Name()
	keep := false
	defer func() {
		if !keep {
			_ = os.Remove(tmpName)
		}
	}()
	if opts.Packer == nil {
		return errors.New("export archive packer is unavailable")
	}
	if err := opts.Packer.PackEnvironment(ctx, envDir, name, identity, tmp); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("pack environment '%s': %w", name, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync export archive: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close export archive: %w", err)
	}
	if err := os.Rename(tmpName, final); err != nil {
		return fmt.Errorf("commit export archive: %w", err)
	}
	keep = true
	if err := syncDirectory(outputDir); err != nil {
		return fmt.Errorf("sync export directory: %w", err)
	}
	fmt.Fprintf(opts.Stderr, "environment '%s' exported to %s\n", name, final)
	return nil
}

// ExportToStdout validates local state and live preconditions before streaming
// the archive to opts.Stdout. The caller owns the per-environment lock.
func ExportToStdout(ctx context.Context, root, name string, opts RunOptions) error {
	opts = opts.withDefaults()
	if err := Guard(ctx, true); err != nil {
		return err
	}
	if err := create.ValidateName(name); err != nil {
		return err
	}
	envDir := filepath.Join(root, name)
	envPath := filepath.Join(envDir, "env.json")
	env, err := opts.State.Read(envPath)
	if err != nil {
		return fmt.Errorf("read environment '%s': %w", name, err)
	}
	if err := validateExportEnvValue(env, name); err != nil {
		return err
	}
	identity, err := opts.Archive.CaptureSourceIdentity(envDir)
	if err != nil {
		return fmt.Errorf("capture environment '%s': %w", name, err)
	}
	state, err := opts.Host.ContainerState(ctx, "dcontext-"+name)
	if err != nil {
		return fmt.Errorf("check container '%s': %w", name, err)
	}
	if state.Running {
		return fmt.Errorf("environment '%s' is active — deactivate it first", name)
	}
	current, err := opts.Ctx.Current()
	if err != nil {
		return fmt.Errorf("read current context: %w", err)
	}
	if current == "dcontext-"+name {
		return fmt.Errorf("cannot export environment '%s' while its context is current", name)
	}
	// Single re-read after the caller's lock-acquisition boundary; Pack
	// repeats the identity check before the first byte and after traversal.
	if err := revalidateExportSource(opts, envPath, envDir, name, identity); err != nil {
		return err
	}
	if opts.Packer == nil {
		return errors.New("export archive packer is unavailable")
	}
	brokenPipe, err := packWithSIGPIPE(func() error {
		return opts.Packer.PackEnvironment(ctx, envDir, name, identity, opts.Stdout)
	}, notifySIGPIPE, func() chan os.Signal { return make(chan os.Signal, 1) })
	if err != nil {
		return fmt.Errorf("pack environment '%s' to stdout: %w", name, err)
	}
	if brokenPipe {
		// Exit 0 stays the EXP-03 contract; the reader chose to stop early.
		// Claiming a finished export here would hide a truncated archive.
		fmt.Fprintf(opts.Stderr, "warning: downstream closed the pipe — environment '%s' archive on stdout is incomplete\n", name)
		return nil
	}
	fmt.Fprintf(opts.Stderr, "environment '%s' exported to stdout\n", name)
	return nil
}

func revalidateExportSource(opts RunOptions, envPath, envDir, name string, expected archive.SourceIdentity) error {
	env, err := opts.State.Read(envPath)
	if err != nil {
		return fmt.Errorf("export source changed: reread env.json: %w", err)
	}
	if err := validateExportEnvValue(env, name); err != nil {
		return err
	}
	actual, err := opts.Archive.CaptureSourceIdentity(envDir)
	if err != nil || actual != expected {
		if err != nil {
			return fmt.Errorf("%w: %v", archive.ErrSourceChanged, err)
		}
		return archive.ErrSourceChanged
	}
	return nil
}

func validateExportEnvValue(env registryEnv, name string) error {
	if env.SchemaVersion != "1" {
		return fmt.Errorf("environment '%s' has unsupported env schema %q", name, env.SchemaVersion)
	}
	if env.Name != name {
		return fmt.Errorf("environment '%s' identity mismatch: env.json name %q", name, env.Name)
	}
	if env.Status != "stopped" {
		return fmt.Errorf("environment '%s' is not stopped (state: %q)", name, env.Status)
	}
	return nil
}

// registryEnv mirrors only the fields needed by validation and keeps this file
// independent from archive's inspection implementation.
type registryEnv = registry.Env

func syncDirectory(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
