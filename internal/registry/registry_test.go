package registry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestScanMissingRoot: Scan on a nonexistent dir returns empty with no error
// (D-03 zero-environment path).
func TestScanMissingRoot(t *testing.T) {
	entries, err := Scan(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Fatalf("Scan(missing root) error = %v, want nil", err)
	}
	if len(entries) != 0 {
		t.Fatalf("Scan(missing root) = %d entries, want 0", len(entries))
	}
}

// TestScanCorrupt: dir with invalid JSON env.json → Entry.Err set, no panic
// (D-13, Pitfall 5).
func TestScanCorrupt(t *testing.T) {
	root := t.TempDir()
	envDir := filepath.Join(root, "broken")
	if err := os.Mkdir(envDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(envDir, "env.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	entries, err := Scan(root)
	if err != nil {
		t.Fatalf("Scan = error %v, want nil (per-dir corruption never fatal)", err)
	}
	if len(entries) != 1 {
		t.Fatalf("Scan = %d entries, want 1", len(entries))
	}
	if entries[0].Name != "broken" || entries[0].Env != nil || entries[0].Err == nil {
		t.Fatalf("Scan corrupt entry = %+v, want Name=broken, Env=nil, Err set", entries[0])
	}
}

// TestScanMixed: root with a valid env dir, a dir without env.json, and a
// plain file → exactly the valid entry + the Err entry; file skipped (D-03).
func TestScanMixed(t *testing.T) {
	root := t.TempDir()

	goodDir := filepath.Join(root, "good")
	if err := os.Mkdir(goodDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteEnv(filepath.Join(goodDir, "env.json"), Env{
		SchemaVersion: EnvSchemaVersion,
		Name:          "good",
		Version:       "29.7.2",
		Status:        "stopped",
	}); err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(filepath.Join(root, "nojson"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "not-a-dir"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	entries, err := Scan(root)
	if err != nil {
		t.Fatalf("Scan = error %v, want nil", err)
	}
	if len(entries) != 2 {
		t.Fatalf("Scan = %d entries, want 2 (file skipped)", len(entries))
	}
	byName := make(map[string]Entry, len(entries))
	for _, e := range entries {
		byName[e.Name] = e
	}
	if e := byName["good"]; e.Env == nil || e.Err != nil || e.Env.Version != "29.7.2" {
		t.Fatalf("good entry = %+v, want valid env with version 29.7.2", e)
	}
	if e := byName["nojson"]; e.Env != nil || e.Err == nil {
		t.Fatalf("nojson entry = %+v, want Err set", e)
	}
	if _, ok := byName["not-a-dir"]; ok {
		t.Fatal("plain file must be skipped by Scan")
	}
}

// TestWriteEnvRoundtrip: WriteEnv then read back → equal struct; no leftover
// temp files in the dir (Pitfall 4).
func TestWriteEnvRoundtrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "env.json")
	want := Env{
		SchemaVersion:   EnvSchemaVersion,
		Name:            "test",
		Version:         "29.7.2",
		CreatedAt:       time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC),
		Status:          "stopped",
		PreviousContext: "default",
		Port:            23762,
		Digest:          "sha256:12e683a161823b2a839aeea999b9d960e6e1f9a97b1679ad6b441982e2d9cf07",
	}
	if err := WriteEnv(path, want); err != nil {
		t.Fatalf("WriteEnv = error %v, want nil", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got Env
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("written env.json does not decode: %v", err)
	}
	if got != want {
		t.Fatalf("roundtrip = %+v, want %+v", got, want)
	}

	des, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, de := range des {
		if strings.HasPrefix(de.Name(), ".env.json.tmp-") {
			t.Fatalf("leftover temp file: %s", de.Name())
		}
	}
}

// TestLegacyEnvJSONCompat: a Phase 1-style env.json (only the six D-02 fields)
// written via WriteEnv must still scan clean after the additive D-34 change
// (A3): valid entry, Port == 0, Digest == "", no error.
func TestLegacyEnvJSONCompat(t *testing.T) {
	root := t.TempDir()
	envDir := filepath.Join(root, "legacy")
	if err := os.Mkdir(envDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteEnv(filepath.Join(envDir, "env.json"), Env{
		SchemaVersion:   EnvSchemaVersion,
		Name:            "legacy",
		Version:         "29.7.2",
		CreatedAt:       time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC),
		Status:          "stopped",
		PreviousContext: "default",
	}); err != nil {
		t.Fatal(err)
	}

	entries, err := Scan(root)
	if err != nil {
		t.Fatalf("Scan = error %v, want nil (legacy file must not break scan)", err)
	}
	if len(entries) != 1 {
		t.Fatalf("Scan = %d entries, want 1", len(entries))
	}
	e := entries[0]
	if e.Name != "legacy" || e.Err != nil || e.Env == nil {
		t.Fatalf("legacy entry = %+v, want Name=legacy, Env set, no Err", e)
	}
	if e.Env.Port != 0 {
		t.Fatalf("legacy Env.Port = %d, want 0 (D-34 field absent in Phase 1 files)", e.Env.Port)
	}
	if e.Env.Digest != "" {
		t.Fatalf("legacy Env.Digest = %q, want empty (D-34 field absent in Phase 1 files)", e.Env.Digest)
	}
}

// TestConcurrentWrites: 10 goroutines WriteEnv to the same path; afterwards
// the file decodes to a valid Env (atomicity, Pitfall 4 / D-19).
func TestConcurrentWrites(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "env.json")
	const n = 10

	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = WriteEnv(path, Env{
				SchemaVersion: EnvSchemaVersion,
				Name:          "test",
				Version:       "29.7.2",
				CreatedAt:     time.Now(),
				Status:        "running",
			})
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent WriteEnv %d = error %v", i, err)
		}
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got Env
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("after %d concurrent writes the file is not valid JSON: %v\ncontent: %s", n, err, data)
	}
	if got.SchemaVersion != EnvSchemaVersion {
		t.Fatalf("decoded env = %+v, want SchemaVersion %q", got, EnvSchemaVersion)
	}
}

// Import stages and backups are dot-directories and never environments.
func TestScanSkipsDotDirectories(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"demo", ".demo-import-stage-123", ".demo.import-backup"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := WriteEnv(filepath.Join(root, dir, "env.json"), Env{Name: "demo", Port: 2375}); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name != "demo" {
		t.Fatalf("Scan = %+v, want only demo", entries)
	}
}
