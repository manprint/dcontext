//go:build linux

package archive

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// setXattr writes one user-namespace xattr, skipping the test when the
// filesystem under the temp dir does not support them (tmpfs on older
// kernels, some CI overlays).
func setXattr(t *testing.T, path, key string, value []byte) {
	t.Helper()
	if err := unix.Lsetxattr(path, key, value, 0); err != nil {
		if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.EPERM) || errors.Is(err, unix.ENOSPC) {
			t.Skipf("filesystem cannot hold this xattr set: %v", err)
		}
		t.Fatalf("set xattr %q: %v", key, err)
	}
}

// TestListXattrsGrowsPastTheInitialBuffer pins the ERANGE retry.
//
// The kernel signals "your buffer is too small" with ERANGE, NOT with a short
// read — so a growth loop that only reacts to a short read never grows, and
// every file whose xattr names exceed the initial 256 bytes fails the entire
// export as "metadata unsupported". dind storage is exactly the kind of tree
// that carries many xattrs per inode.
func TestListXattrsGrowsPastTheInitialBuffer(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "many-xattrs")
	if err := os.WriteFile(path, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	// 40 keys of ~40 bytes each: well past the 256-byte first buffer.
	var expected []string
	for i := 0; i < 40; i++ {
		key := "user.dcontext." + strings.Repeat("k", 20) + string(rune('a'+i%26)) + string(rune('0'+i/26))
		setXattr(t, path, key, []byte("v"))
		expected = append(expected, key)
	}
	keys, err := listXattrs(path)
	if err != nil {
		t.Fatalf("listXattrs: %v", err)
	}
	if len(keys) != len(expected) {
		t.Fatalf("listXattrs returned %d keys, want %d", len(keys), len(expected))
	}
	present := make(map[string]bool, len(keys))
	for _, k := range keys {
		present[k] = true
	}
	for _, want := range expected {
		if !present[want] {
			t.Fatalf("missing key %q in %v", want, keys)
		}
	}
}

// TestGetXattrGrowsPastTheInitialBuffer is the value-side half of the same
// contract: a value larger than the first buffer must be read, not rejected.
func TestGetXattrGrowsPastTheInitialBuffer(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "big-xattr")
	if err := os.WriteFile(path, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	value := []byte(strings.Repeat("x", 2048))
	setXattr(t, path, "user.dcontext.big", value)

	got, err := getXattr(path, "user.dcontext.big")
	if err != nil {
		t.Fatalf("getXattr: %v", err)
	}
	if string(got) != string(value) {
		t.Fatalf("getXattr returned %d bytes, want %d", len(got), len(value))
	}
}

// TestReadXattrsSurvivesLargeNamespaces exercises the production entry point
// end to end — readXattrs turns any listing failure into a hard
// "metadata unsupported" export abort, which is the user-visible symptom.
func TestReadXattrsSurvivesLargeNamespaces(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file")
	if err := os.WriteFile(path, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Names are what must exceed the initial listing buffer; values stay small
	// because ext4 keeps a single inode block for the whole xattr set.
	const count = 20
	for i := 0; i < count; i++ {
		setXattr(t, path, "user.dcontext.long.name.padding."+strings.Repeat("p", 10)+string(rune('a'+i)), []byte("v"))
	}
	attrs, err := readXattrs(path)
	if err != nil {
		t.Fatalf("readXattrs: %v", err)
	}
	if len(attrs) != count {
		t.Fatalf("readXattrs returned %d attributes, want %d", len(attrs), count)
	}
}
