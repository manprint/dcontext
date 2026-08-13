// Package contextops is the context-store channel of the dcontext plugin
// (D-16).
//
// The docker context store has no Engine API — the docker CLI is the
// supported interface; dcontext NEVER writes ~/.docker/contexts/ or
// config.json. This package is pure read (no context creation, switch, or
// removal in Phase 1) and stays framework-free: internal/ never touches the
// plugin command SDK.
package contextops

import (
	"context"
	"os"
	"os/exec"

	"github.com/docker/cli/cli-plugins/metadata"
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
func reexec(ctx context.Context, args ...string) ([]byte, error) {
	bin := os.Getenv(metadata.ReexecEnvvar)
	if bin == "" {
		bin = "docker"
	}
	return exec.CommandContext(ctx, bin, args...).Output()
}
