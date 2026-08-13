//go:build linux

package archive

import (
	"fmt"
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
		result[key] = value
	}
	return result, nil
}

func listXattrs(name string) ([]string, error) {
	for size := 256; size <= 1<<20; size *= 2 {
		buf := make([]byte, size)
		n, err := unix.Llistxattr(name, buf)
		if err != nil {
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
		if err := unix.Lsetxattr(name, key, []byte(records["SCHILY.xattr."+key]), 0); err != nil {
			return metadataUnsupported(fmt.Sprintf("set xattr %q on %q: %v", key, name, err))
		}
	}
	return nil
}
