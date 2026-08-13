package main

import (
	"github.com/docker/cli/cli-plugins/metadata"
	"github.com/docker/cli/cli-plugins/plugin"
	"github.com/docker/cli/cli/command"
	"github.com/spf13/cobra"
)

// main wires the plugin into the Docker CLI via the official plugin framework
// (D-18). The framework auto-registers the hidden docker-cli-plugin-metadata
// subcommand (do NOT hand-roll it), handles global flag parsing, and keeps
// stdout pure (Pitfall 3).
func main() {
	plugin.Run(func(dockerCLI command.Cli) *cobra.Command {
		return newRootCmd()
	}, metadata.Metadata{
		// SchemaVersion must be exactly "0.1.0" — no other value exists.
		SchemaVersion:    "0.1.0", // mandatory
		Vendor:           "dcontext", // mandatory
		Version:          "0.1.0",
		ShortDescription: "Manage dcontext dind environments",
	})
}
