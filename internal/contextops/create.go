package contextops

import (
	"context"
	"fmt"
	"path/filepath"
)

// Create creates the docker context dcontext-<name> pointing at the
// environment's TLS endpoint (D-23, verified live — RESEARCH L394-400):
// host=tcp://127.0.0.1:<port> plus the entrypoint-generated client cert
// paths. The CLI is the only supported context-store writer (D-16), so the
// args-slice re-exec seam is used — never a shell (T-02-12).
//
// The endpoint may not be reachable yet (cert files may not exist — context
// create accepts dead endpoints, verified); validation happens later in the
// wait-ready ping (D-24 — a dead endpoint never commits). Success is verified
// via ContextExists right after the re-exec.
func Create(ctx context.Context, name string, port int, certDir string) error {
	ctxName := "dcontext-" + name
	dockerArgs := fmt.Sprintf(
		"host=tcp://127.0.0.1:%d,ca=%s,cert=%s,key=%s",
		port,
		filepath.Join(certDir, "client", "ca.pem"),
		filepath.Join(certDir, "client", "cert.pem"),
		filepath.Join(certDir, "client", "key.pem"),
	)
	if _, err := reexec(ctx, "context", "create", ctxName, "--docker", dockerArgs); err != nil {
		return fmt.Errorf("context create %s: %w", ctxName, err)
	}
	ok, err := ContextExists(ctx, ctxName)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("context create %s: reported success but context not found", ctxName)
	}
	return nil
}
