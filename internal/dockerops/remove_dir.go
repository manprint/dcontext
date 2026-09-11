package dockerops

import (
	"context"
	"fmt"
	"io"
	"os"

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
			Cmd:   []string{"sh", "-c", "rm -rf /mnt/* /mnt/.[!.]* /mnt/..?* 2>/dev/null || true"},
		},
		HostConfig: &container.HostConfig{
			Binds: []string{path + ":/mnt"},
		},
	})
	if err != nil {
		return fmt.Errorf("create cleanup helper: %w", err)
	}

	remove := func() error {
		_, err := c.ContainerRemove(context.Background(), created.ID, client.ContainerRemoveOptions{Force: true})
		return err
	}
	defer func() { _ = remove() }()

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
			return fmt.Errorf("cleanup helper exited with status %d", result.StatusCode)
		}
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}
