package dockerops

import (
	"context"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// ContainerBootstrapSuffix is appended to the env container name for the
// short-lived cert bootstrap container (A6: dcontext-<name>-bootstrap, matched
// by the UAT pre-flight dcontext-* filter).
const ContainerBootstrapSuffix = "-bootstrap"

// BootstrapContainerConfig builds the options for the short-lived cert
// bootstrap container (Pattern 1, verified live — RESEARCH L227-245).
//
// The container runs the OFFICIAL dind entrypoint (no Cmd), which
// auto-generates the CA/server/client certs into /certs (DOCKER_TLS_CERTDIR,
// D-22) and then exits. It runs on the DEFAULT bridge network namespace —
// never host — so the entrypoint's fixed 0.0.0.0:2376 stays unreachable from
// the host (SEC-02, Anti-Pattern).
func BootstrapContainerConfig(name, image, certDir string) client.ContainerCreateOptions {
	return client.ContainerCreateOptions{
		Name: name,
		Config: &container.Config{
			Image: image,
			Env:   []string{"DOCKER_TLS_CERTDIR=/certs"},
		},
		HostConfig: &container.HostConfig{
			Privileged: true, // dind requirement (T-02-10: bounded, short-lived)
			Binds:      []string{certDir + ":/certs"},
		},
	}
}

// EnvContainerConfig builds the options for the real environment container
// (Pattern 1, verified live): privileged, host network, data+certs bind
// mounts, and an EXPLICIT dockerd CMD binding the D-20-allocated port on
// 127.0.0.1 ONLY (SEC-02 — never 0.0.0.0, Anti-Pattern) with TLS verify and
// the entrypoint-generated cert paths.
//
// The explicit CMD is what makes concurrent environments possible: the
// official entrypoint would otherwise bind the fixed 0.0.0.0:2376 (Pitfall 1).
func EnvContainerConfig(name, image, dataDir, certDir string, port int) client.ContainerCreateOptions {
	cmd := []string{
		"dockerd",
		"--host=unix:///var/run/docker.sock",
		fmt.Sprintf("--host=tcp://127.0.0.1:%d", port),
		"--tlsverify",
		"--tlscacert=/certs/server/ca.pem",
		"--tlscert=/certs/server/cert.pem",
		"--tlskey=/certs/server/key.pem",
	}
	return client.ContainerCreateOptions{
		Name: name,
		Config: &container.Config{
			Image: image,
			Env:   []string{"DOCKER_TLS_CERTDIR=/certs"},
			Cmd:   cmd,
		},
		HostConfig: &container.HostConfig{
			Privileged:  true,
			NetworkMode: container.NetworkMode("host"),
			Binds: []string{
				dataDir + ":/var/lib/docker",
				certDir + ":/certs",
			},
		},
	}
}

// RunContainer creates and starts a container, returning its ID.
//
// The returned ID is the caller's ownership record for teardown (Pitfall 6 —
// teardown removes the OBSERVED ID, never a name that might belong to a
// pre-existing resource). If the container was created but failed to start,
// this function removes the just-created container itself (it IS owned by
// this call) before returning the error, so a start failure never orphans a
// created container.
func RunContainer(ctx context.Context, c *client.Client, cfg client.ContainerCreateOptions) (string, error) {
	created, err := c.ContainerCreate(ctx, cfg)
	if err != nil {
		return "", err
	}
	if _, err := c.ContainerStart(ctx, created.ID, client.ContainerStartOptions{}); err != nil {
		// Ownership-safe: this call created the container, so removal is
		// never a foreign-resource deletion. It must survive an interrupt that
		// cancelled the start itself.
		rmCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if _, rmErr := c.ContainerRemove(rmCtx, created.ID, client.ContainerRemoveOptions{Force: true}); rmErr != nil {
			return "", fmt.Errorf("start container: %v (cleanup of created container: %v)", err, rmErr)
		}
		return "", fmt.Errorf("start container: %w", err)
	}
	return created.ID, nil
}

// RemoveContainer forcibly removes a container by ID (idempotent teardown,
// Pattern 4). Force:true kills a running container and removes it; a
// not-found error propagates to the caller, which decides whether it matters
// (the pipeline's rollback collects teardown errors but never aborts on a
// second removal of an already-removed resource).
func RemoveContainer(ctx context.Context, c *client.Client, id string) error {
	_, err := c.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true})
	return err
}

// completePEM reports whether path holds a fully written PEM block. The
// entrypoint creates each file before writing it, and the bootstrap is
// force-removed right after this wait, so existence alone could capture a
// truncated cert.
func completePEM(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	block, _ := pem.Decode(data)
	return block != nil
}

// WaitForCertFiles polls until all three TLS client cert files
// (certs/client/{ca,cert,key}.pem) exist in certDir, up to 30s (Pitfall 3:
// wait for ALL three before the bootstrap container is removed, so the real
// container never sees partial/0-byte artifacts). The official entrypoint
// chmods client certs 0644, so root-owned files are still readable (Pitfall
// 7). On timeout the error names the still-missing files.
func WaitForCertFiles(ctx context.Context, certDir string) error {
	const (
		interval = 200 * time.Millisecond
		timeout  = 30 * time.Second
	)
	certFiles := []string{"client/ca.pem", "client/cert.pem", "client/key.pem"}

	deadline := time.Now().Add(timeout)
	for {
		var missing []string
		for _, f := range certFiles {
			if !completePEM(filepath.Join(certDir, f)) {
				missing = append(missing, f)
			}
		}
		if len(missing) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("TLS cert files not generated within %s (missing or incomplete: %s)", timeout, strings.Join(missing, ", "))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
	}
}
