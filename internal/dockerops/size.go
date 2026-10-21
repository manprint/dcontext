package dockerops

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/docker/go-units"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/client"
)

// SizeViaExec measures a container's data size by running
// `du -sk /var/lib/docker` inside the container (D-08). du reports 1 KiB
// blocks — busybox (the dind image) and GNU (custom images) alike, -k makes
// it explicit — so the "<kib> <path>" output is scaled to bytes before being
// humanized with docker/go-units.
//
// Errors propagate to the caller, which degrades the SIZE column to "-" with
// a stderr note (Pitfall 10) — this function itself never prints. Callers
// must only invoke it for running containers; exec against a stopped
// container errors.
func SizeViaExec(ctx context.Context, c *client.Client, containerName string) (string, error) {
	exec, err := c.ExecCreate(ctx, containerName, client.ExecCreateOptions{
		Cmd:          []string{"du", "-sk", "/var/lib/docker"},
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

	return humanizeDuKiB(out.String())
}

// humanizeDuKiB parses `du -sk` output ("<kib>\t<path>") into a humanized
// byte size.
func humanizeDuKiB(output string) (string, error) {
	fields := strings.Fields(output)
	if len(fields) == 0 {
		return "", fmt.Errorf("unexpected du output")
	}
	kib, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return "", err
	}
	if kib < 0 || kib > math.MaxInt64/1024 {
		return "", fmt.Errorf("unexpected du size %d KiB", kib)
	}
	return units.HumanSize(float64(kib * 1024)), nil
}
