package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"dcontext/internal/archive"
)

// STR-05: the hidden --archive-helper dispatch in main() happens BEFORE
// plugin.Run, so helper mode never builds a logger and its stderr carries only
// the DCTX-HELPER-OK / DCTX-HELPER-ERR marker protocol. TestHelperIsHidden...
// only proves the helper is absent from the cobra tree; nothing exercised the
// dispatch itself, so a reordering of main() could start interleaving JSON log
// records with the marker and silently break every export and import.
//
// These cases run the real linked binary because the invariant IS the ordering
// inside main() — an in-process call to runArchiveHelper would bypass exactly
// the code under test. DCONTEXT_LOG_LEVEL=debug is set throughout: if helper
// dispatch ever moved after logger initialization, debug records would appear.
func buildPluginBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "docker-dcontext")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("build plugin binary: %v", err)
	}
	return bin
}

type helperResult struct {
	stdout   []byte
	stderr   string
	exitCode int
}

func runHelper(t *testing.T, bin string, args ...string) helperResult {
	t.Helper()
	cmd := exec.Command(bin, args...)
	// A logger, if one were ever built on this path, would log at debug.
	cmd.Env = append(os.Environ(), "DCONTEXT_LOG_LEVEL=debug")
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	code := 0
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("run helper %v: %v", args, err)
		}
		code = exitErr.ExitCode()
	}
	return helperResult{stdout: out.Bytes(), stderr: errBuf.String(), exitCode: code}
}

// assertNoStructuredLogs pins the "without structured logs" half of STR-05.
func assertNoStructuredLogs(t *testing.T, r helperResult, what string) {
	t.Helper()
	for _, marker := range []string{`"level"`, `"msg"`, "command event"} {
		if strings.Contains(r.stderr, marker) {
			t.Fatalf("%s: helper stderr contains structured log marker %s: %q", what, marker, r.stderr)
		}
	}
}

func TestArchiveHelperPackEmitsOKMarkerAndArchiveBytesOnly(t *testing.T) {
	bin := buildPluginBinary(t)

	// Minimal but authoritative source: Pack validates env.json's schema and
	// that its name equals the archive root name.
	source := t.TempDir()
	const name = "helper-protocol"
	env := `{"schemaVersion":"` + "1" + `","name":"` + name + `","version":"29.7.2",` +
		`"createdAt":"2026-08-13T08:00:00Z","status":"stopped","previousContext":"default"}`
	if err := os.WriteFile(filepath.Join(source, "env.json"), []byte(env), 0o644); err != nil {
		t.Fatal(err)
	}
	identity, err := archive.CaptureSourceIdentity(source)
	if err != nil {
		t.Fatalf("capture source identity: %v", err)
	}

	r := runHelper(t, bin, "--archive-helper", "pack",
		"--source", source,
		"--name", name,
		"--expected-device", u64(identity.Device),
		"--expected-inode", u64(identity.Inode),
		"--expected-size", i64(identity.Size),
		"--expected-mtime", i64(identity.ModTimeUnixNano),
		"--expected-env-sha256", identity.EnvJSONSHA256,
	)

	if r.exitCode != 0 {
		t.Fatalf("pack exit code = %d, want 0 (stderr: %q)", r.exitCode, r.stderr)
	}
	if strings.TrimSpace(r.stderr) != "DCTX-HELPER-OK" {
		t.Fatalf("pack stderr = %q, want exactly the DCTX-HELPER-OK marker", r.stderr)
	}
	assertNoStructuredLogs(t, r, "pack")

	// stdout carries the archive and nothing else: a zstd frame magic number.
	if len(r.stdout) < 4 || !bytes.Equal(r.stdout[:4], []byte{0x28, 0xB5, 0x2F, 0xFD}) {
		t.Fatalf("pack stdout is not a zstd frame (first bytes %x, len %d)", firstBytes(r.stdout), len(r.stdout))
	}

	// The archive must round-trip through the normal inspection path.
	inspection, err := archive.Inspect(bytes.NewReader(r.stdout))
	if err != nil {
		t.Fatalf("inspect helper-produced archive: %v", err)
	}
	if inspection.RootName != name {
		t.Fatalf("archive root name = %q, want %q", inspection.RootName, name)
	}
}

func TestArchiveHelperErrorsUseMarkerProtocolWithoutLogs(t *testing.T) {
	bin := buildPluginBinary(t)
	missing := filepath.Join(t.TempDir(), "absent.tar.zst")

	cases := []struct {
		what string
		args []string
	}{
		{"no operation", []string{"--archive-helper"}},
		{"unknown operation", []string{"--archive-helper", "bogus"}},
		{"pack without identity", []string{"--archive-helper", "pack", "--source", t.TempDir()}},
		{"extract without stage", []string{"--archive-helper", "extract", "--archive", missing}},
		{"extract missing archive", []string{"--archive-helper", "extract", "--archive", missing, "--stage", t.TempDir()}},
	}
	for _, tc := range cases {
		t.Run(tc.what, func(t *testing.T) {
			r := runHelper(t, bin, tc.args...)
			if r.exitCode != 1 {
				t.Fatalf("exit code = %d, want 1 (stderr: %q)", r.exitCode, r.stderr)
			}
			if !strings.HasPrefix(r.stderr, "DCTX-HELPER-ERR ") {
				t.Fatalf("stderr must open with the DCTX-HELPER-ERR marker, got %q", r.stderr)
			}
			if strings.Contains(r.stderr, "DCTX-HELPER-OK") {
				t.Fatalf("failure emitted the success marker: %q", r.stderr)
			}
			assertNoStructuredLogs(t, r, tc.what)
			// A failed helper must not have written archive bytes.
			if len(r.stdout) != 0 {
				t.Fatalf("failure wrote %d stdout bytes: %x", len(r.stdout), firstBytes(r.stdout))
			}
		})
	}
}

func u64(v uint64) string { return strconv.FormatUint(v, 10) }
func i64(v int64) string  { return strconv.FormatInt(v, 10) }

func firstBytes(b []byte) []byte {
	if len(b) > 8 {
		return b[:8]
	}
	return b
}
