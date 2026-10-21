package dockerops

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// RemoveDataDir removes a dind bind-mounted data directory through a short
// lived root helper. dind writes root-owned directories into the bind mount,
// so deleting the path from the plugin process is not reliable.
func RemoveDataDir(ctx context.Context, c *client.Client, path string) error {
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	if err := ensureHelperImage(ctx, c, io.Discard); err != nil {
		return err
	}

	created, err := c.ContainerCreate(ctx, client.ContainerCreateOptions{
		Config: &container.Config{
			Image: HelperImage,
			// The globs may match nothing, so rm's own status is noise; the
			// emptiness check is what reports a partial removal.
			Cmd: []string{"sh", "-c", `rm -rf /mnt/* /mnt/.[!.]* /mnt/..?* 2>/dev/null; [ -z "$(ls -A /mnt)" ]`},
		},
		HostConfig: &container.HostConfig{
			Binds:       []string{path + ":/mnt"},
			NetworkMode: container.NetworkMode("none"),
		},
	})
	if err != nil {
		return fmt.Errorf("create cleanup helper: %w", err)
	}

	defer func() {
		// Survives an interrupt of ctx, but never hangs on a wedged daemon.
		rmCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		_, _ = c.ContainerRemove(rmCtx, created.ID, client.ContainerRemoveOptions{Force: true})
	}()

	if _, err := c.ContainerStart(ctx, created.ID, client.ContainerStartOptions{}); err != nil {
		return fmt.Errorf("start cleanup helper: %w", err)
	}

	wait := c.ContainerWait(ctx, created.ID, client.ContainerWaitOptions{Condition: container.WaitConditionNotRunning})
	select {
	case err := <-wait.Error:
		if err != nil {
			return fmt.Errorf("wait for cleanup helper: %w", err)
		}
	case result := <-wait.Result:
		if result.StatusCode != 0 {
			return fmt.Errorf("cleanup helper could not empty %s (exit status %d)", path, result.StatusCode)
		}
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}
