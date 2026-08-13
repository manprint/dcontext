package dockerops

import (
	"context"
	"fmt"
	"io"

	"github.com/moby/moby/api/types/jsonstream"
	"github.com/moby/moby/client"
)

// PullImage pulls a registry image through the pinned host client (SEC-03 —
// never an ambient client) and streams progress lines to w.
//
// The caller decides the writer: command layer passes cmd.ErrOrStderr() so
// stdout stays pure (stderr discipline). Progress is rendered as plain
// "Status [current/total]" lines — no TTY bars (A5). An ImagePull JSON error
// (or a stream error) aborts the pull with a wrapped error; defer resp.Close()
// mirrors size.go's stream handling.
func PullImage(ctx context.Context, c *client.Client, ref string, w io.Writer) error {
	resp, err := c.ImagePull(ctx, ref, client.ImagePullOptions{})
	if err != nil {
		return fmt.Errorf("pull %s: %w", ref, err)
	}
	defer resp.Close()

	for m, err := range resp.JSONMessages(ctx) {
		if err != nil {
			return fmt.Errorf("pull %s: %w", ref, err)
		}
		if m.Error != nil {
			return fmt.Errorf("pull %s: %w", ref, m.Error)
		}
		fmt.Fprintf(w, "  %s%s\n", m.Status, progressSuffix(m.Progress))
	}
	return nil
}

// progressSuffix renders the optional progress detail of a pull JSON message
// as " [current/total]" when present (jsonstream.Progress is a struct in the
// pinned API version, unlike the plan's string-shaped Progress).
func progressSuffix(p *jsonstream.Progress) string {
	if p == nil || p.Total == 0 {
		return ""
	}
	return fmt.Sprintf(" [%d/%d]", p.Current, p.Total)
}
