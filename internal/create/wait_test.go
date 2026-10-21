package create

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/client"
)

// fakePinger is the daemon-free Pinger for waitReady tests: it records every
// ping and returns the configured error until it has succeeded.
type fakePinger struct {
	err        error
	succeedsAt int // ping index after which Ping succeeds (1-based; 0 = never)
	calls      int
}

func (f *fakePinger) Ping(ctx context.Context, _ client.PingOptions) (client.PingResult, error) {
	f.calls++
	if f.succeedsAt > 0 && f.calls >= f.succeedsAt {
		return client.PingResult{}, nil
	}
	return client.PingResult{}, f.err
}

// fakePingerFactory builds fakes; it counts constructions so tests can assert
// the pinger was never built (cert pre-check failure path).
type fakePingerFactory struct {
	pinger *fakePinger
	err    error
	calls  int
}

func (f *fakePingerFactory) factory(port int, certDir string) (Pinger, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.pinger, nil
}

// writeClientCerts creates the three TLS client cert files waitReady's
// pre-check requires, exactly as the bootstrap container would.
func writeClientCerts(t *testing.T, certDir string) {
	t.Helper()
	dir := filepath.Join(certDir, "client")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"ca.pem", "cert.pem", "key.pem"} {
		// Complete PEM framing: dockerops.WaitForCertFiles waits for it.
		if err := os.WriteFile(filepath.Join(dir, f), []byte("-----BEGIN X-----\nAAAA\n-----END X-----\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWaitReadySuccessFirstPing(t *testing.T) {
	certDir := t.TempDir()
	writeClientCerts(t, certDir)
	fp := &fakePinger{err: errors.New("not ready yet"), succeedsAt: 1}
	ff := &fakePingerFactory{pinger: fp}

	if err := waitReady(context.Background(), 23999, certDir, time.Millisecond, time.Second, time.Second, ff.factory); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if fp.calls != 1 {
		t.Fatalf("expected exactly 1 ping, got %d", fp.calls)
	}
}

func TestWaitReadySucceedsAfterPolls(t *testing.T) {
	certDir := t.TempDir()
	writeClientCerts(t, certDir)
	fp := &fakePinger{err: errors.New("not ready yet"), succeedsAt: 3}
	ff := &fakePingerFactory{pinger: fp}

	if err := waitReady(context.Background(), 23999, certDir, time.Millisecond, time.Second, time.Second, ff.factory); err != nil {
		t.Fatalf("expected success after polls, got %v", err)
	}
	if fp.calls != 3 {
		t.Fatalf("expected 3 pings before success, got %d", fp.calls)
	}
}

func TestWaitReadyTimeoutIncludesLastError(t *testing.T) {
	certDir := t.TempDir()
	writeClientCerts(t, certDir)
	fp := &fakePinger{err: errors.New("tls handshake failed")}
	ff := &fakePingerFactory{pinger: fp}

	err := waitReady(context.Background(), 23999, certDir, time.Millisecond, 10*time.Millisecond, time.Second, ff.factory)
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if !strings.Contains(err.Error(), "not ready after") {
		t.Fatalf("error must mention the deadline, got: %v", err)
	}
	if !strings.Contains(err.Error(), "tls handshake failed") {
		t.Fatalf("error must carry the last ping error, got: %v", err)
	}
}

func TestWaitReadyCertPrecheck(t *testing.T) {
	// No cert files in certDir → error BEFORE any ping and BEFORE the pinger
	// is even constructed (D-23/D-25: cert-existence pre-check first).
	certDir := t.TempDir()
	ff := &fakePingerFactory{pinger: &fakePinger{err: errors.New("must not be called")}}

	err := waitReady(context.Background(), 23999, certDir, time.Millisecond, time.Second, time.Second, ff.factory)
	if err == nil {
		t.Fatal("expected cert pre-check error")
	}
	if !strings.Contains(err.Error(), "client cert missing") {
		t.Fatalf("error must name the missing cert, got: %v", err)
	}
	if ff.calls != 0 {
		t.Fatalf("pinger must not be constructed when certs are missing (constructed %d times)", ff.calls)
	}
}

// closablePinger is a Pinger that also owns a connection, like the production
// TLS client does.
type closablePinger struct {
	fakePinger
	closes int
}

func (c *closablePinger) Close() error {
	c.closes++
	return nil
}

// TestWaitReadyClosesThePinger pins the lifetime of the env TLS client.
//
// Each wait builds its own client with its own HTTP transport and TLS
// connection pool, and nothing else ever closes it: create waits once and
// verifies once, import waits per rollback attempt. Leaving them open leaks a
// transport (and its idle keep-alive connection to the env daemon) per call.
func TestWaitReadyClosesThePinger(t *testing.T) {
	certDir := t.TempDir()
	writeClientCerts(t, certDir)
	for _, test := range []struct {
		name       string
		succeedsAt int
		wantErr    bool
	}{
		{name: "success", succeedsAt: 1},
		{name: "timeout", succeedsAt: 0, wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			pinger := &closablePinger{fakePinger: fakePinger{err: errors.New("refused"), succeedsAt: test.succeedsAt}}
			err := waitReady(context.Background(), 2375, certDir, time.Millisecond, 10*time.Millisecond, time.Second,
				func(int, string) (Pinger, error) { return pinger, nil })
			if (err != nil) != test.wantErr {
				t.Fatalf("waitReady error = %v, wantErr = %t", err, test.wantErr)
			}
			if pinger.closes != 1 {
				t.Fatalf("pinger closed %d times, want exactly 1", pinger.closes)
			}
		})
	}
}

// hangingPinger models a listener that accepts but never answers.
type hangingPinger struct{ calls int }

func (h *hangingPinger) Ping(ctx context.Context, _ client.PingOptions) (client.PingResult, error) {
	h.calls++
	<-ctx.Done()
	return client.PingResult{}, ctx.Err()
}

// The overall deadline must hold even when a single ping never returns.
func TestWaitReadyBoundsHangingPing(t *testing.T) {
	certDir := t.TempDir()
	writeClientCerts(t, certDir)
	pinger := &hangingPinger{}
	started := time.Now()
	err := waitReady(context.Background(), 23999, certDir, time.Millisecond, 200*time.Millisecond, 50*time.Millisecond,
		func(int, string) (Pinger, error) { return pinger, nil })
	if err == nil || !strings.Contains(err.Error(), "env not ready after") {
		t.Fatalf("expected timeout error, got %v", err)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("waitReady overran its deadline: %s", elapsed)
	}
	if pinger.calls < 2 {
		t.Fatalf("a hung ping must be abandoned and retried, calls=%d", pinger.calls)
	}
}

// Cancellation of the caller wins over retrying.
func TestWaitReadyReturnsOnCancel(t *testing.T) {
	certDir := t.TempDir()
	writeClientCerts(t, certDir)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := waitReady(ctx, 23999, certDir, time.Millisecond, time.Minute, time.Second,
		func(int, string) (Pinger, error) { return &hangingPinger{}, nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	// An interrupt that lands as the budget runs out is still reported as
	// the interrupt, not as a daemon that never answered.
	err = waitReady(ctx, 23999, certDir, time.Millisecond, time.Nanosecond, time.Second,
		func(int, string) (Pinger, error) { return &fakePinger{err: errors.New("connection refused")}, nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error at deadline = %v, want context.Canceled", err)
	}
}
