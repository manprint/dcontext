package archive

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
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

func TestRoundTripPreservesAbsoluteSymlinkTarget(t *testing.T) {
	source := t.TempDir()
	writeEnvFixture(t, source, "alpha")
	// Busybox-style rootfs symlink: absolute target inside the environment
	// root, e.g. /bin/sh -> /bin/busybox in an OCI image layer stored under
	// the dind data directory.
	if err := os.Symlink("/bin/busybox", filepath.Join(source, "sh-link")); err != nil {
		t.Fatal(err)
	}
	identity, err := CaptureSourceIdentity(source)
	if err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if err := Pack(source, "alpha", identity, &archive); err != nil {
		t.Fatalf("pack with absolute symlink target: %v", err)
	}
	inspection, err := Inspect(bytes.NewReader(archive.Bytes()))
	if err != nil {
		t.Fatalf("inspect archive with absolute symlink target: %v", err)
	}
	if inspection.RootName != "alpha" {
		t.Fatalf("root name = %q", inspection.RootName)
	}
	stage := filepath.Join(t.TempDir(), "stage")
	if err := Extract(bytes.NewReader(archive.Bytes()), stage, NewStatfsSpaceChecker()); err != nil {
		t.Fatalf("extract archive with absolute symlink target: %v", err)
	}
	link, err := os.Readlink(filepath.Join(stage, "sh-link"))
	if err != nil {
		t.Fatal(err)
	}
	if link != "/bin/busybox" {
		t.Fatalf("absolute symlink target = %q, want /bin/busybox", link)
	}
}

func TestInspectRejectsUnsafeSymlinkTargets(t *testing.T) {
	tests := []struct {
		name     string
		linkname string
	}{
		{name: "empty", linkname: ""},
		{name: "relative-escape", linkname: "../../escape"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Inspect(symlinkArchive(t, tt.linkname)); err == nil {
				t.Fatalf("expected rejection of link target %q", tt.linkname)
			}
		})
	}
}

func TestInspectAcceptsRootfsAnchoredAbsoluteSymlinkTargets(t *testing.T) {
	// Absolute targets — canonical or not — resolve inside the container
	// rootfs and are created verbatim on extraction (never followed), so
	// every spelling is safe. This includes real OCI/deb rootfs content:
	// busybox /bin/sh -> /bin/busybox and Debian /etc/localtime ->
	// /usr/share/zoneinfo//UTC.
	for _, target := range []string{"/bin/busybox", "/usr/share/zoneinfo//UTC", "/bin/../etc"} {
		if _, err := Inspect(symlinkArchive(t, target)); err != nil {
			t.Fatalf("absolute rootfs-anchored target %q rejected: %v", target, err)
		}
	}
}

func TestValidateLinkRejectsMalformedTargets(t *testing.T) {
	// NUL and empty targets cannot be expressed through a real filesystem or
	// the tar writer, so validateLink is exercised directly. A valid target
	// must still pass.
	for _, target := range []string{"", "/bin/evil\x00"} {
		if err := validateLink("alpha/link", target, "alpha", false); err == nil {
			t.Fatalf("expected rejection of link target %q", target)
		}
	}
	if err := validateLink("alpha/link", "/bin/busybox", "alpha", false); err != nil {
		t.Fatalf("absolute rootfs-anchored target rejected: %v", err)
	}
	if err := validateLink("alpha/link", "payload", "alpha", false); err != nil {
		t.Fatalf("relative in-root target rejected: %v", err)
	}
}

func TestPackRejectsRelativeEscapingSymlinkTarget(t *testing.T) {
	source := t.TempDir()
	writeEnvFixture(t, source, "alpha")
	if err := os.Symlink("../../escape", filepath.Join(source, "escape-link")); err != nil {
		t.Fatal(err)
	}
	identity, err := CaptureSourceIdentity(source)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err = Pack(source, "alpha", identity, &out)
	if err == nil || err.Error() != "archive invalid: link target escapes root" {
		t.Fatalf("error = %v", err)
	}
}

func TestRoundTripPreservesSetgidStickyDirMode(t *testing.T) {
	source := t.TempDir()
	writeEnvFixture(t, source, "alpha")
	// postgres runtime dirs are drwxrwsr-t (setgid+sticky). The old mode
	// encoding OR-ed Go's internal FileMode bits (1<<22|1<<20) into the tar
	// header, producing Mode=5243389 which PAX rejects.
	dir := filepath.Join(source, "pgdata")
	if err := os.Mkdir(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, os.ModeSetgid|os.ModeSticky|0o775); err != nil {
		t.Fatal(err)
	}
	identity, err := CaptureSourceIdentity(source)
	if err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if err := Pack(source, "alpha", identity, &archive); err != nil {
		t.Fatalf("pack dir with setgid+sticky mode: %v", err)
	}
	stage := filepath.Join(t.TempDir(), "stage")
	if err := Extract(bytes.NewReader(archive.Bytes()), stage, NewStatfsSpaceChecker()); err != nil {
		t.Fatalf("extract: %v", err)
	}
	info, err := os.Lstat(filepath.Join(stage, "pgdata"))
	if err != nil {
		t.Fatal(err)
	}
	want := os.ModeDir | os.ModeSetgid | os.ModeSticky | 0o775
	if got := info.Mode(); got != want {
		t.Fatalf("mode = %v, want %v", got, want)
	}
}

func TestPackSkipsSpecialFilesInSourceTree(t *testing.T) {
	source := t.TempDir()
	writeEnvFixture(t, source, "alpha")
	// Runtime artifacts of the dind storage: a FIFO and a unix socket are
	// the unprivileged equivalents of the block/char devices docker's
	// overlayfs and volume layers leave behind. Pack must skip them, not
	// fail the export.
	fifo := filepath.Join(source, "runtime-fifo")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo unavailable: %v", err)
	}
	sockPath := filepath.Join(source, "runtime.sock")
	l, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	identity, err := CaptureSourceIdentity(source)
	if err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if err := Pack(source, "alpha", identity, &archive); err != nil {
		t.Fatalf("pack with special files in tree: %v", err)
	}

	// Special files must not appear in the archive.
	dec, err := zstd.NewReader(bytes.NewReader(archive.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer dec.Close()
	tr := tar.NewReader(dec)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Name == "alpha/runtime-fifo" || h.Name == "alpha/runtime.sock" {
			t.Fatalf("special file %q was archived", h.Name)
		}
	}

	// Round-trip still works: special files are simply absent on extract.
	stage := filepath.Join(t.TempDir(), "stage")
	if err := Extract(bytes.NewReader(archive.Bytes()), stage, NewStatfsSpaceChecker()); err != nil {
		t.Fatalf("extract: %v", err)
	}
	for _, name := range []string{"runtime-fifo", "runtime.sock"} {
		if _, err := os.Lstat(filepath.Join(stage, name)); !os.IsNotExist(err) {
			t.Fatalf("%s present after extract (err=%v), want absent", name, err)
		}
	}
}

func TestRoundTripPreservesOverlayWhiteouts(t *testing.T) {
	source := t.TempDir()
	writeEnvFixture(t, source, "alpha")
	// A deleted lower-layer file in an overlay upper dir (docker overlay2 or
	// the containerd overlayfs snapshotter) is a 0:0 character device. Linux
	// lets unprivileged callers create exactly this device.
	layer := filepath.Join(source, "data", "snapshots", "3", "fs", "etc")
	if err := os.MkdirAll(layer, 0o755); err != nil {
		t.Fatal(err)
	}
	whiteout := filepath.Join(layer, "motd")
	if err := unix.Mknod(whiteout, unix.S_IFCHR, 0); err != nil {
		t.Skipf("whiteout creation unavailable: %v", err)
	}
	identity, err := CaptureSourceIdentity(source)
	if err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if err := Pack(source, "alpha", identity, &archive); err != nil {
		t.Fatalf("pack with whiteout: %v", err)
	}
	if _, err := Inspect(bytes.NewReader(archive.Bytes())); err != nil {
		t.Fatalf("inspect archive with whiteout: %v", err)
	}
	stage := filepath.Join(t.TempDir(), "stage")
	if err := Extract(bytes.NewReader(archive.Bytes()), stage, NewStatfsSpaceChecker()); err != nil {
		t.Fatalf("extract archive with whiteout: %v", err)
	}
	info, err := os.Lstat(filepath.Join(stage, "data", "snapshots", "3", "fs", "etc", "motd"))
	if err != nil {
		t.Fatalf("whiteout missing after round trip: %v", err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if info.Mode()&os.ModeCharDevice == 0 || !ok || st.Rdev != 0 {
		t.Fatalf("restored entry is not a 0:0 whiteout: mode=%v", info.Mode())
	}
}

func TestInspectAdmitsOnlyWhiteoutDeviceNodes(t *testing.T) {
	tests := []struct {
		name    string
		header  tar.Header
		wantErr bool
	}{
		{name: "whiteout", header: tar.Header{Typeflag: tar.TypeChar}},
		{name: "char device", header: tar.Header{Typeflag: tar.TypeChar, Devmajor: 1, Devminor: 3}, wantErr: true},
		{name: "char major only", header: tar.Header{Typeflag: tar.TypeChar, Devmajor: 8}, wantErr: true},
		{name: "block device", header: tar.Header{Typeflag: tar.TypeBlock, Devmajor: 8}, wantErr: true},
		{name: "block 0:0", header: tar.Header{Typeflag: tar.TypeBlock}, wantErr: true},
		{name: "fifo", header: tar.Header{Typeflag: tar.TypeFifo}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := tt.header
			h.Name = "alpha/node"
			h.Format = tar.FormatPAX
			_, err := Inspect(entryArchive(t, &h))
			if tt.wantErr && !errors.Is(err, ErrArchiveType) {
				t.Fatalf("error = %v, want ErrArchiveType", err)
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("whiteout rejected: %v", err)
			}
		})
	}
}

func TestRoundTripPreservesRecordedImageAndDigest(t *testing.T) {
	// CIM-13: export→import roundtrip must preserve the curated image ref
	// (D-53 additive field) AND the recorded digest — readAuthoritativeEnv
	// unmarshals the full Env struct, so both flow through Pack/Inspect.
	source := t.TempDir()
	ref := "ghcr.io/manprint/dind-official-full:1.0.3"
	digest := "sha256:testdigest0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
	if err := registry.WriteEnv(filepath.Join(source, "env.json"), registry.Env{
		SchemaVersion: registry.EnvSchemaVersion,
		Name:          "alpha",
		Image:         ref,
		Digest:        digest,
	}); err != nil {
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
	if inspection.Env.Image != ref {
		t.Fatalf("Inspect must preserve env.Image (CIM-13), got %q want %q", inspection.Env.Image, ref)
	}
	if inspection.Env.Digest != digest {
		t.Fatalf("Inspect must preserve env.Digest (CIM-13), got %q want %q", inspection.Env.Digest, digest)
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

// entryArchive is a minimal valid archive (root + env.json) followed by one
// extra entry under test.
func entryArchive(t *testing.T, extra *tar.Header) io.Reader {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Name: "alpha/", Mode: 0o755, Typeflag: tar.TypeDir, Format: tar.FormatPAX}); err != nil {
		t.Fatal(err)
	}
	env := []byte(`{"schemaVersion":"1","name":"alpha"}`)
	if err := tw.WriteHeader(&tar.Header{Name: "alpha/env.json", Mode: 0o600, Typeflag: tar.TypeReg, Format: tar.FormatPAX, Size: int64(len(env))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(env); err != nil {
		t.Fatal(err)
	}
	if err := tw.WriteHeader(extra); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return zstdReader(t, buf.Bytes())
}

func symlinkArchive(t *testing.T, linkname string) io.Reader {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Name: "alpha/", Mode: 0o755, Typeflag: tar.TypeDir, Format: tar.FormatPAX}); err != nil {
		t.Fatal(err)
	}
	env := []byte(`{"schemaVersion":"1","name":"alpha"}`)
	if err := tw.WriteHeader(&tar.Header{Name: "alpha/env.json", Mode: 0o600, Typeflag: tar.TypeReg, Format: tar.FormatPAX, Size: int64(len(env))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(env); err != nil {
		t.Fatal(err)
	}
	if err := tw.WriteHeader(&tar.Header{Name: "alpha/sh-link", Mode: 0o777, Typeflag: tar.TypeSymlink, Format: tar.FormatPAX, Linkname: linkname}); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return zstdReader(t, buf.Bytes())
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
