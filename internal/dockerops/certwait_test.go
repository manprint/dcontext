package dockerops

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A cert file that exists but is still being written must not end the wait.
func TestWaitForCertFilesRequiresCompletePEM(t *testing.T) {
	certDir := t.TempDir()
	clientDir := filepath.Join(certDir, "client")
	if err := os.MkdirAll(clientDir, 0o700); err != nil {
		t.Fatal(err)
	}
	pem := "-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n"
	for _, f := range []string{"ca.pem", "cert.pem"} {
		if err := os.WriteFile(filepath.Join(clientDir, f), []byte(pem), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	key := filepath.Join(clientDir, "key.pem")
	if err := os.WriteFile(key, []byte("-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIV"), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if err := WaitForCertFiles(ctx, certDir); err == nil {
		t.Fatal("a truncated key.pem must keep the wait open")
	}

	go func() {
		time.Sleep(100 * time.Millisecond)
		_ = os.WriteFile(key, []byte("-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n"), 0o600)
	}()
	if err := WaitForCertFiles(context.Background(), certDir); err != nil {
		t.Fatalf("complete files must end the wait: %v", err)
	}
	if completePEM(filepath.Join(clientDir, "absent.pem")) {
		t.Fatal("absent file is not complete")
	}
}
