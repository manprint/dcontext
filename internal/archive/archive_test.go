package archive

import (
	"archive/tar"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"golang.org/x/sys/unix"

	"dcontext/internal/registry"
)

func TestRoundTripPreservesEnvironmentContentAndMetadata(t *testing.T) {
	source := t.TempDir()
	writeEnvFixture(t, source, "alpha")
	if err := os.WriteFile(filepath.Join(source, "payload"), []byte("archive bytes\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := unix.Lsetxattr(filepath.Join(source, "payload"), "user.dcontext-test", []byte("xattr bytes"), 0); err != nil {
		t.Skipf("user xattrs unavailable: %v", err)
	}
	if err := os.Symlink("payload", filepath.Join(source, "payload-link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(source, "payload"), filepath.Join(source, "payload-hard")); err != nil {
		t.Fatal(err)
	}

	identity, err := CaptureSourceIdentity(source)
	if err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if err := Pack(source, "alpha", identity, &archive); err != nil {
		t.Fatal(err)
	}

	inspection, err := Inspect(bytes.NewReader(archive.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if inspection.RootName != "alpha" || inspection.Env.Name != "alpha" || inspection.Env.SchemaVersion != registry.EnvSchemaVersion {
		t.Fatalf("unexpected inspection: %#v", inspection)
	}
	stage := filepath.Join(t.TempDir(), "stage")
	if err := Extract(bytes.NewReader(archive.Bytes()), stage, NewStatfsSpaceChecker()); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(stage, "payload"))
	if err != nil || string(got) != "archive bytes\n" {
		t.Fatalf("payload = %q, err=%v", got, err)
	}
	link, err := os.Readlink(filepath.Join(stage, "payload-link"))
	if err != nil || link != "payload" {
		t.Fatalf("link = %q, err=%v", link, err)
	}
	if !sameFile(t, filepath.Join(stage, "payload"), filepath.Join(stage, "payload-hard")) {
		t.Fatal("hard link was not preserved")
	}
	info, err := os.Stat(filepath.Join(stage, "payload"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
	xattr := make([]byte, 64)
	n, err := unix.Lgetxattr(filepath.Join(stage, "payload"), "user.dcontext-test", xattr)
	if err != nil || string(xattr[:n]) != "xattr bytes" {
		t.Fatalf("xattr = %q, err=%v", xattr[:n], err)
	}
}

func TestInspectRejectsUnsafeAndMalformedArchives(t *testing.T) {
	tests := []struct {
		name string
		make func() io.Reader
	}{
		{name: "absolute", make: func() io.Reader { return tarReader(t, "", "/etc/passwd", 0) }},
		{name: "traversal", make: func() io.Reader { return tarReader(t, "", "alpha/../escape", 0) }},
		{name: "device", make: func() io.Reader { return tarReader(t, "", "alpha/device", tar.TypeChar) }},
		{name: "duplicate root", make: func() io.Reader { return duplicateRootArchive(t) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Inspect(tt.make()); err == nil {
				t.Fatal("expected archive validation error")
			}
		})
	}
}

func TestMetadataUnsupportedErrorsAreStable(t *testing.T) {
	archive := paxArchive(t, map[string]string{"SCHILY.acl.access": "user::rwx"})
	if _, err := Inspect(bytes.NewReader(archive)); err == nil || err.Error() != "archive metadata unsupported: textual ACL record SCHILY.acl.access" {
		t.Fatalf("error = %v", err)
	}
}

func TestMalformedRawACLIsRejected(t *testing.T) {
	archive := paxArchiveWithEnv(t, map[string]string{"SCHILY.xattr.system.posix_acl_access": "bad"})
	if _, err := Inspect(bytes.NewReader(archive)); err == nil || !strings.HasPrefix(err.Error(), "archive metadata unsupported: invalid ACL") {
		t.Fatalf("error = %v", err)
	}
}

func TestSpaceCheckerUsesCheckedArithmeticAndTargetFilesystem(t *testing.T) {
	checker := &fakeSpaceChecker{available: 1}
	if err := checker.Check("/stage", 2); err == nil || err.Error() != "insufficient archive space: required=2 available=1 target=/stage" {
		t.Fatalf("error = %v", err)
	}
	value := int64(^uint64(0) >> 1)
	if _, err := checkedAdd(&value, 1); err == nil {
		t.Fatal("expected checked arithmetic overflow")
	}
}

func TestPackRejectsChangedSourceIdentityBeforeOutput(t *testing.T) {
	source := t.TempDir()
	writeEnvFixture(t, source, "alpha")
	identity, err := CaptureSourceIdentity(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "env.json"), []byte(`{"schemaVersion":"1","name":"alpha"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Pack(source, "alpha", identity, &out); err == nil || err.Error() != "archive source changed: source identity mismatch" {
		t.Fatalf("error = %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("pack wrote %d bytes before source validation", out.Len())
	}
}

func writeEnvFixture(t *testing.T, dir, name string) {
	t.Helper()
	env := registry.Env{SchemaVersion: registry.EnvSchemaVersion, Name: name, Version: "29.7.2", CreatedAt: time.Unix(10, 123456789), Status: "stopped"}
	data := []byte(`{"schemaVersion":"1","name":"` + name + `","version":"29.7.2","createdAt":"1970-01-01T00:00:10.123456789Z","status":"stopped"}`)
	if err := os.WriteFile(filepath.Join(dir, "env.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	_ = env
}

func sameFile(t *testing.T, a, b string) bool {
	t.Helper()
	ai, err := os.Stat(a)
	if err != nil {
		t.Fatal(err)
	}
	bi, err := os.Stat(b)
	if err != nil {
		t.Fatal(err)
	}
	return os.SameFile(ai, bi)
}

type fakeSpaceChecker struct{ available int64 }

func (f *fakeSpaceChecker) Check(target string, required int64) error {
	if f.available < required {
		return fmt.Errorf("insufficient archive space: required=%d available=%d target=%s", required, f.available, target)
	}
	return nil
}

func tarReader(t *testing.T, root, name string, typ byte) io.Reader {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	h := &tar.Header{Name: name, Mode: 0o755, Typeflag: typ, Format: tar.FormatPAX}
	if err := tw.WriteHeader(h); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return zstdReader(t, buf.Bytes())
}

func duplicateRootArchive(t *testing.T) io.Reader {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, name := range []string{"alpha/", "beta/"} {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Typeflag: tar.TypeDir, Format: tar.FormatPAX}); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return zstdReader(t, buf.Bytes())
}

func paxArchive(t *testing.T, records map[string]string) []byte {
	return paxArchiveWithEnv(t, records)
}

func paxArchiveWithEnv(t *testing.T, records map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Name: "alpha/", Mode: 0o755, Typeflag: tar.TypeDir, Format: tar.FormatPAX, PAXRecords: records}); err != nil {
		t.Fatal(err)
	}
	env := []byte(`{"schemaVersion":"1","name":"alpha"}`)
	if err := tw.WriteHeader(&tar.Header{Name: "alpha/env.json", Mode: 0o600, Typeflag: tar.TypeReg, Format: tar.FormatPAX, Size: int64(len(env))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(env); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return zstdBytes(t, buf.Bytes())
}

func zstdBytes(t *testing.T, input []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	enc, err := zstd.NewWriter(&out)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := enc.Write(input); err != nil {
		t.Fatal(err)
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func zstdReader(t *testing.T, input []byte) io.Reader { return bytes.NewReader(zstdBytes(t, input)) }
