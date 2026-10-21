package registry

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Entry is one discovered environment directory. Err is set when the
// directory exists but its env.json cannot be read or decoded — D-13:
// corrupt state surfaces as a partial row, never a crash, and is never
// auto-rewritten.
type Entry struct {
	Name string
	Env  *Env
	Err  error
}

// Scan discovers environments under root (D-03): every subdirectory is an
// environment; non-directory entries are skipped, and so are dot-directories,
// which are import stages and backups (environment names never start with a
// dot). A missing root is the
// zero-environment case and yields an empty result with no error. Only a root
// that exists but cannot be read is fatal (Pitfall 5).
func Scan(root string) ([]Entry, error) {
	dirEntries, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil // zero-environment case
		}
		return nil, err // truly unreadable registry root is fatal
	}

	entries := make([]Entry, 0, len(dirEntries))
	for _, de := range dirEntries {
		if !de.IsDir() || strings.HasPrefix(de.Name(), ".") {
			continue // every subdir is an environment; files are skipped (D-03)
		}
		entries = append(entries, readEntry(root, de.Name()))
	}
	return entries, nil
}

// readEntry reads <root>/<name>/env.json. Read or decode failures map to
// Entry.Err (partial semantics, D-13) — never fatal. Paths are built with
// filepath.Join only; os.ReadDir names cannot contain "/" (V5).
func readEntry(root, name string) Entry {
	envPath := filepath.Join(root, name, "env.json")
	data, err := os.ReadFile(envPath)
	if err != nil {
		return Entry{Name: name, Err: err}
	}
	var env Env
	if err := json.Unmarshal(data, &env); err != nil {
		return Entry{Name: name, Err: err}
	}
	return Entry{Name: name, Env: &env}
}
