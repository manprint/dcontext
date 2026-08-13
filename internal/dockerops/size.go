package dockerops

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/docker/go-units"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/client"
)

// SizeViaExec measures a container's data size by running
// `du -s /var/lib/docker` inside the container (D-08). The du output
// "<bytes> <path>" (tab or space separated) is parsed and humanized with
// docker/go-units.
//
// Errors propagate to the caller, which degrades the SIZE column to "-" with
// a stderr note (Pitfall 10) — this function itself never prints. Callers
// must only invoke it for running containers; exec against a stopped
// container errors.
func SizeViaExec(ctx context.Context, c *client.Client, containerName string) (string, error) {
	exec, err := c.ExecCreate(ctx, containerName, client.ExecCreateOptions{
		Cmd:          []string{"du", "-s", "/var/lib/docker"},
		AttachStdout: true,
		AttachStderr: true,
	})
	if err != nil {
		return "", err
	}
	attach, err := c.ExecAttach(ctx, exec.ID, client.ExecAttachOptions{})
	if err != nil {
		return "", err
	}
	defer attach.Close()

	// No TTY → multiplexed stream; demux stdout to out, discard stderr.
	var out bytes.Buffer
	if _, err := stdcopy.StdCopy(&out, io.Discard, attach.Reader); err != nil {
		return "", err
	}

	fields := strings.Fields(out.String())
	if len(fields) == 0 {
		return "", fmt.Errorf("unexpected du output")
	}
	n, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return "", err
	}
	return units.HumanSize(float64(n)), nil
}
