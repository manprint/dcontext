package registry

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// WriteEnv atomically writes env to path: same-directory temp file (same
// filesystem, Pitfall 4), fsync file data, rename over the target, then fsync
// the directory entry (D-05, Pattern 3). The temp file is created with mode
// 0600 so env.json is never world-writable (V4). Concurrent writers leave a
// valid file — rename is atomic; the last rename wins.
func WriteEnv(path string, env Env) error {
	return atomicWriteJSON(path, env)
}

// atomicWriteJSON implements the D-05 atomic write pattern:
// temp + fsync + rename + dir fsync.
func atomicWriteJSON(path string, v any) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".env.json.tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // no-op after successful rename
	if err := json.NewEncoder(f).Encode(v); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil { // fsync file data
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync() // fsync directory entry
}
