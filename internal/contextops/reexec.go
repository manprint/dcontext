// Package contextops is the context-store channel of the dcontext plugin
// (D-16).
//
// The docker context store has no Engine API — the docker CLI is the
// supported interface; dcontext NEVER writes ~/.docker/contexts/ or
// config.json. This package stays framework-free: internal/ never touches the
// plugin command SDK.
package contextops

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/docker/cli/cli-plugins/metadata"
	"github.com/docker/cli/cli/config"
)

// reexec runs the invoking docker CLI with the given args and returns its
// stdout.
//
// The plugin framework sets DOCKER_CLI_PLUGIN_ORIGINAL_CLI_COMMAND to the CLI
// that invoked the plugin; honoring it first guarantees context-store
// consistency with the invoking CLI (Pitfall 8). "docker" is the fallback for
// standalone invocation. Args are passed as a slice — never through a shell,
// never piped — because environment names and directory names are external
// input (shell-injection mitigation).
//
// The child gets DOCKER_CONFIG pinned to config.Dir(): a global --config given
// to the invoking CLI reaches the plugin as a flag, not as environment, so
// without it the child would read and write a different context store than
// CurrentContext inspects.
func reexec(ctx context.Context, args ...string) ([]byte, error) {
	bin := os.Getenv(metadata.ReexecEnvvar)
	if bin == "" {
		bin = "docker"
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), "DOCKER_CONFIG="+config.Dir())
	out, err := cmd.Output()
	if err != nil {
		return out, reexecError(err)
	}
	return out, nil
}

// reexecError adds the child's trimmed stderr to a failed re-exec so users
// see why the CLI refused, while keeping *exec.ExitError reachable through
// errors.As for callers that classify the failure.
func reexecError(err error) error {
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return err
	}
	msg := strings.TrimSpace(string(exitErr.Stderr))
	if msg == "" {
		return err
	}
	return fmt.Errorf("%s: %w", msg, err)
}
