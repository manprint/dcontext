//go:build linux

package archive

import (
	"errors"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"

	"golang.org/x/sys/unix"
)

// readXattrs performs no-follow namespace enumeration. Every name returned
// by the kernel is required: this is intentionally not a best-effort metadata
// feature because silently dropping security/system/ACL state corrupts dind
// storage semantics.
func readXattrs(name string) (map[string][]byte, error) {
	keys, err := listXattrs(name)
	if err != nil {
		return nil, metadataUnsupported(fmt.Sprintf("list xattrs %q: %v", name, err))
	}
	result := make(map[string][]byte, len(keys))
	for _, key := range keys {
		value, err := getXattr(name, key)
		if err != nil {
			return nil, metadataUnsupported(fmt.Sprintf("read xattr %q on %q: %v", key, name, err))
		}
		if strings.HasPrefix(key, "system.posix_acl_") && len(value) == 0 {
			return nil, metadataUnsupported(fmt.Sprintf("empty ACL xattr %q on %q", key, name))
		}
		if strings.HasPrefix(key, "system.posix_acl_") {
			if err := validateACL(value); err != nil {
				return nil, metadataUnsupported(fmt.Sprintf("invalid ACL xattr %q on %q: %v", key, name, err))
			}
		}
		result[key] = value
	}
	return result, nil
}

func listXattrs(name string) ([]string, error) {
	for size := 256; size <= 1<<20; size *= 2 {
		buf := make([]byte, size)
		n, err := unix.Llistxattr(name, buf)
		if err != nil {
			// A buffer that is too small is reported as ERANGE, NOT as a
			// short read — without this retry the growth loop is dead code
			// and any file whose xattr names exceed the initial buffer
			// fails the whole export as "metadata unsupported".
			if errors.Is(err, unix.ERANGE) {
				continue
			}
			return nil, err
		}
		if n == len(buf) {
			continue
		}
		var keys []string
		for _, raw := range strings.Split(string(buf[:n]), "\x00") {
			if raw != "" {
				keys = append(keys, raw)
			}
		}
		sort.Strings(keys)
		return keys, nil
	}
	return nil, fmt.Errorf("xattr namespace list exceeds 1MiB")
}

func getXattr(name, key string) ([]byte, error) {
	for size := 256; size <= 1<<24; size *= 2 {
		buf := make([]byte, size)
		n, err := unix.Lgetxattr(name, key, buf)
		if err != nil {
			// ERANGE means the value does not fit — grow and retry (the
			// kernel never returns a truncated value with a nil error).
			if errors.Is(err, unix.ERANGE) {
				continue
			}
			return nil, err
		}
		if n < len(buf) {
			return append([]byte(nil), buf[:n]...), nil
		}
	}
	return nil, fmt.Errorf("xattr %q exceeds 16MiB", key)
}

func applyXattrs(name string, records map[string]string) error {
	keys := make([]string, 0, len(records))
	for key := range records {
		if !strings.HasPrefix(key, "SCHILY.xattr.") {
			continue
		}
		keys = append(keys, strings.TrimPrefix(key, "SCHILY.xattr."))
	}
	sort.Strings(keys)
	for _, key := range keys {
		if strings.HasPrefix(key, "system.posix_acl_") && len(records["SCHILY.xattr."+key]) == 0 {
			return metadataUnsupported(fmt.Sprintf("empty ACL xattr %q", key))
		}
		if strings.HasPrefix(key, "system.posix_acl_") {
			if err := validateACL([]byte(records["SCHILY.xattr."+key])); err != nil {
				return metadataUnsupported(fmt.Sprintf("invalid ACL xattr %q: %v", key, err))
			}
		}
		if err := unix.Lsetxattr(name, key, []byte(records["SCHILY.xattr."+key]), 0); err != nil {
			return metadataUnsupported(fmt.Sprintf("set xattr %q on %q: %v", key, name, err))
		}
	}
	return nil
}

// mknodWhiteout creates a 0:0 character device (overlay whiteout) at rel
// inside root. os.Root has no Mknod, so the parent is opened through root —
// keeping the no-escape guarantee — and the node is created relative to that
// descriptor. Linux permits unprivileged creation of exactly this device.
func mknodWhiteout(root *os.Root, rel string) error {
	parent, err := root.Open(path.Dir(rel))
	if err != nil {
		return err
	}
	defer parent.Close()
	return unix.Mknodat(int(parent.Fd()), path.Base(rel), unix.S_IFCHR, 0)
}

// RequireTrustedXattrAccess fails when a root helper cannot see the trusted.*
// xattr namespace. Without CAP_SYS_ADMIN the kernel silently omits those names
// from listxattr — no error is returned — so overlay opaque-directory markers
// (trusted.overlay.opaque) would vanish from the archive unnoticed. A non-root
// caller cannot read root-owned dind storage at all, so only root is checked.
func RequireTrustedXattrAccess() error {
	if os.Geteuid() != 0 {
		return nil
	}
	hdr := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var data [2]unix.CapUserData
	if err := unix.Capget(&hdr, &data[0]); err != nil {
		return metadataUnsupported(fmt.Sprintf("read helper capabilities: %v", err))
	}
	if data[unix.CAP_SYS_ADMIN/32].Effective&(1<<(unix.CAP_SYS_ADMIN%32)) == 0 {
		return metadataUnsupported("archive helper lacks CAP_SYS_ADMIN: trusted.* xattrs would be silently dropped")
	}
	return nil
}

func validateACL(value []byte) error {
	// Linux POSIX ACL xattrs use little-endian version 2 followed by 8-byte
	// entries. Rejecting malformed bytes prevents restoring arbitrary opaque
	// values under a required ACL namespace.
	if len(value) < 4 || len(value[0:4]) != 4 || value[0] != 0x02 || value[1] != 0 || value[2] != 0 || value[3] != 0 {
		return fmt.Errorf("unsupported ACL version")
	}
	if (len(value)-4)%8 != 0 {
		return fmt.Errorf("ACL payload is not entry-aligned")
	}
	return nil
}
