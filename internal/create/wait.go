package create

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/moby/moby/client"
)

// PingInterval and pingTimeout are the locked D-25 polling parameters:
// ping every 500ms until success or a 60s deadline. pingAttemptTimeout bounds
// one ping: the client has no timeout of its own, so a listener that accepts
// but never answers would otherwise hold the loop past the deadline forever.
const (
	pingInterval       = 500 * time.Millisecond
	pingTimeout        = 60 * time.Second
	pingAttemptTimeout = 5 * time.Second
)

// Pinger is the injectable seam for the wait-ready poll loop (RESEARCH
// L143): the concrete TLS client satisfies it in production; tests fake it.
type Pinger interface {
	Ping(ctx context.Context, options client.PingOptions) (client.PingResult, error)
}

// pingerFactory builds the pinger for an env endpoint. Production returns
// the real TLS client; tests inject a fake.
type pingerFactory func(port int, certDir string) (Pinger, error)

// WaitReady polls the environment daemon until it answers a TLS Ping (D-25).
// The cert-existence pre-check runs first (D-23): if the client cert files
// are missing, no ping is attempted. On timeout the error includes the last
// ping error — this is the ONLY place a TLS handshake/SAN/wrong-port failure
// surfaces (D-24).
func WaitReady(ctx context.Context, port int, certDir string) error {
	return waitReady(ctx, port, certDir, pingInterval, pingTimeout, pingAttemptTimeout, newTLSEnvClient)
}

// waitReady is WaitReady with injectable polling parameters and pinger
// factory for daemon-free unit tests.
func waitReady(ctx context.Context, port int, certDir string, interval, timeout, attemptTimeout time.Duration, newPinger pingerFactory) error {
	// Cert-existence pre-check (D-23/D-25): never ping a daemon whose client
	// certs are absent — the handshake would fail for the wrong reason.
	for _, f := range []string{"ca.pem", "cert.pem", "key.pem"} {
		p := filepath.Join(certDir, "client", f)
		if _, err := os.Stat(p); err != nil {
			return fmt.Errorf("env not ready: TLS client cert missing: %s", p)
		}
	}

	pinger, err := newPinger(port, certDir)
	if err != nil {
		return fmt.Errorf("env not ready: build TLS client: %w", err)
	}
	// The production pinger owns an HTTP transport with pooled TLS
	// connections; nothing else ever closes it.
	if closer, ok := pinger.(io.Closer); ok {
		defer closer.Close()
	}

	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 && lastErr != nil {
			return fmt.Errorf("env not ready after %s: %w", timeout, lastErr)
		}
		attempt, cancel := context.WithTimeout(ctx, max(min(attemptTimeout, remaining), time.Millisecond))
		_, lastErr = pinger.Ping(attempt, client.PingOptions{})
		cancel()
		if lastErr == nil {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("env not ready after %s: %w", timeout, lastErr)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
	}
}

// EnvClient builds the TLS client for the environment daemon endpoint
// (D-24): tcp://127.0.0.1:<port> with the entrypoint-generated client certs.
// The TLS config selects the https scheme automatically (client.go:245), so
// a non-TLS listener or wrong SAN fails the handshake here.
func EnvClient(port int, certDir string) (*client.Client, error) {
	return client.New(
		client.WithHost(fmt.Sprintf("tcp://127.0.0.1:%d", port)),
		client.WithTLSClientConfig(
			filepath.Join(certDir, "client", "ca.pem"),
			filepath.Join(certDir, "client", "cert.pem"),
			filepath.Join(certDir, "client", "key.pem"),
		),
	)
}

// newTLSEnvClient is the production pingerFactory: the real TLS client.
func newTLSEnvClient(port int, certDir string) (Pinger, error) {
	return EnvClient(port, certDir)
}
