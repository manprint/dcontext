package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime/debug"
	"strconv"

	"github.com/docker/cli/cli-plugins/metadata"
	"github.com/docker/cli/cli-plugins/plugin"
	"github.com/docker/cli/cli/command"
	"github.com/spf13/cobra"

	"dcontext/internal/archive"
)

// version is injected at build time (-ldflags "-X main.version=...", see the
// Makefile: `git describe` of the checkout).
var version string

// pluginVersion is the version reported to the Docker CLI: the injected build
// version, else the module version the Go toolchain stamped from VCS (a plain
// `go build` in a tagged checkout), else "dev".
func pluginVersion(injected string, info *debug.BuildInfo, ok bool) string {
	if injected != "" {
		return injected
	}
	if ok && info != nil && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

// main wires the plugin into the Docker CLI via the official plugin framework
// (D-18). The framework auto-registers the hidden docker-cli-plugin-metadata
// subcommand (do NOT hand-roll it), handles global flag parsing, and keeps
// stdout pure (Pitfall 3).
func main() {
	if len(os.Args) > 1 && os.Args[1] == "--archive-helper" {
		if err := runArchiveHelper(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "DCTX-HELPER-ERR", helperErrorCode(err))
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "DCTX-HELPER-OK")
		return
	}
	info, ok := debug.ReadBuildInfo()
	plugin.Run(func(dockerCLI command.Cli) *cobra.Command {
		return newRootCmd()
	}, metadata.Metadata{
		// SchemaVersion must be exactly "0.1.0" — no other value exists.
		SchemaVersion:    "0.1.0",    // mandatory
		Vendor:           "dcontext", // mandatory
		Version:          pluginVersion(version, info, ok),
		ShortDescription: "Manage dcontext dind environments",
	})
}

func runArchiveHelper(args []string) error {
	if len(args) == 0 {
		return errors.New("archive helper operation is required")
	}
	switch args[0] {
	case "pack":
		set := flag.NewFlagSet("archive-helper pack", flag.ContinueOnError)
		source := set.String("source", "", "source")
		name := set.String("name", "", "name")
		device := set.Uint64("expected-device", 0, "device")
		inode := set.Uint64("expected-inode", 0, "inode")
		size := set.Int64("expected-size", 0, "size")
		mtime := set.Int64("expected-mtime", 0, "mtime")
		envHash := set.String("expected-env-sha256", "", "env hash")
		if err := set.Parse(args[1:]); err != nil {
			return err
		}
		if *source == "" || *name == "" || *envHash == "" {
			return errors.New("archive helper pack requires source, name, and expected identity")
		}
		if err := archive.RequireTrustedXattrAccess(); err != nil {
			return err
		}
		return archive.Pack(*source, *name, archive.SourceIdentity{Device: *device, Inode: *inode, Size: *size, ModTimeUnixNano: *mtime, EnvJSONSHA256: *envHash}, os.Stdout)
	case "extract":
		set := flag.NewFlagSet("archive-helper extract", flag.ContinueOnError)
		archivePath := set.String("archive", "", "archive")
		stage := set.String("stage", "", "stage")
		if err := set.Parse(args[1:]); err != nil {
			return err
		}
		if *archivePath == "" || *stage == "" {
			return errors.New("archive helper extract requires archive and stage")
		}
		if err := archive.RequireTrustedXattrAccess(); err != nil {
			return err
		}
		file, err := os.Open(*archivePath)
		if err != nil {
			return err
		}
		defer file.Close()
		return archive.Extract(file, *stage, archive.NewStatfsSpaceChecker())
	default:
		return fmt.Errorf("unknown archive helper operation %q", args[0])
	}
}

func helperErrorCode(err error) string {
	if errors.Is(err, archive.ErrSourceChanged) {
		return "SOURCE_CHANGED"
	}
	if errors.Is(err, archive.ErrMetadataUnsupported) {
		return "METADATA"
	}
	if _, convErr := strconv.Atoi(err.Error()); convErr == nil {
		return err.Error()
	}
	return "ARCHIVE"
}
