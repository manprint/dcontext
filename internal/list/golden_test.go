package list

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dcontext/internal/dockerops"
	"dcontext/internal/registry"
)

// Golden tests (D-19) pin the list output shapes — table/json/-q/zero —
// without a daemon or CLI framework: internal/list depends on the narrow
// HostOps/ContextOps consumer-side interfaces, and these tests inject fakes
// through them (testability seam).
//
// Pinned: status rank order (running→stopped→missing→partial) then alpha,
// English hint strings, raw VERSION, created RFC3339, ACTIVE placement,
// SIZE "-" semantics, and the -q names output.

var update = flag.Bool("update", false, "update golden files")

// ---- fakes ----

type fakeHost struct {
	states  map[string]dockerops.ContainerState
	stateEr map[string]error
	sizes   map[string]string
	sizeEr  map[string]error
}

func (f *fakeHost) ContainerState(ctx context.Context, name string) (dockerops.ContainerState, error) {
	if err := f.stateEr[name]; err != nil {
		return dockerops.ContainerState{}, err
	}
	return f.states[name], nil
}

func (f *fakeHost) Size(ctx context.Context, name string) (string, error) {
	if err := f.sizeEr[name]; err != nil {
		return "", err
	}
	return f.sizes[name], nil
}

type fakeCtxOps struct {
	exists  map[string]bool
	current string
}

func (f *fakeCtxOps) Exists(ctx context.Context, name string) (bool, error) { return f.exists[name], nil }
func (f *fakeCtxOps) Current() (string, error)                              { return f.current, nil }

// ---- fixture ----

// fiveEnvFixture builds the canonical 5-environment scenario:
//
//	alpha   running, context missing, size error   -> "-" + size note
//	beta    running, context present, size ok      -> ACTIVE + real size
//	gamma   stopped
//	delta   missing (container absent)
//	epsilon partial (corrupt env.json)
//
// Entries are passed to Compose in reverse-alphabetical order to prove the
// status-then-name sort; hints are asserted in compose (input) order.
func fiveEnvFixture() ([]registry.Entry, *fakeHost, *fakeCtxOps) {
	created := time.Date(2026, 8, 13, 9, 0, 0, 0, time.UTC)

	entries := []registry.Entry{
		{Name: "epsilon", Err: errors.New("invalid json")},
		{Name: "delta", Env: &registry.Env{SchemaVersion: "1", Name: "delta", Version: "29.7.2", CreatedAt: created}},
		{Name: "gamma", Env: &registry.Env{SchemaVersion: "1", Name: "gamma", Version: "29.7.2", CreatedAt: created}},
		{Name: "beta", Env: &registry.Env{SchemaVersion: "1", Name: "beta", Version: "29.7.2", CreatedAt: created}},
		{Name: "alpha", Env: &registry.Env{SchemaVersion: "1", Name: "alpha", Version: "29.7.2", CreatedAt: created}},
	}

	host := &fakeHost{
		states: map[string]dockerops.ContainerState{
			"dcontext-alpha": {Exists: true, Running: true, Image: "docker:29.7.2-dind", CreatedAt: 1773561600},
			"dcontext-beta":  {Exists: true, Running: true, Image: "docker:29.7.2-dind", CreatedAt: 1773561600},
			"dcontext-gamma": {Exists: true, Running: false, Image: "docker:29.7.2-dind", CreatedAt: 1773561600},
			// dcontext-delta: absent -> zero-value state
		},
		sizes: map[string]string{"dcontext-beta": "1.1GB"},
		sizeEr: map[string]error{
			"dcontext-alpha": errors.New("exec failed"),
		},
	}

	ctxOps := &fakeCtxOps{
		exists:  map[string]bool{"dcontext-beta": true},
		current: "dcontext-beta",
	}

	return entries, host, ctxOps
}

func composeFixture(t *testing.T) ([]Row, []string) {
	t.Helper()
	entries, host, ctxOps := fiveEnvFixture()
	rows, hints, err := Compose(context.Background(), entries, host, ctxOps)
	if err != nil {
		t.Fatalf("Compose: %v", err)
	}
	return rows, hints
}

// ---- golden checks ----

func goldenCheck(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v (regenerate with go test ./internal/list/ -update)", name, err)
	}
	if !bytes.Equal(want, got) {
		t.Errorf("golden %s mismatch\n--- want ---\n%s--- got ---\n%s", name, want, got)
	}
}

// ---- tests ----

func TestGoldenTable(t *testing.T) {
	rows, _ := composeFixture(t)
	var buf bytes.Buffer
	if err := RenderTable(&buf, rows); err != nil {
		t.Fatal(err)
	}
	goldenCheck(t, "list-table.golden", buf.Bytes())
}

func TestGoldenJSON(t *testing.T) {
	rows, _ := composeFixture(t)
	var buf bytes.Buffer
	if err := RenderJSON(&buf, rows); err != nil {
		t.Fatal(err)
	}
	goldenCheck(t, "list-json.golden", buf.Bytes())
}

func TestGoldenQuiet(t *testing.T) {
	rows, _ := composeFixture(t)
	var buf bytes.Buffer
	if err := RenderQuiet(&buf, rows); err != nil {
		t.Fatal(err)
	}
	goldenCheck(t, "list-quiet.golden", buf.Bytes())
}

func TestGoldenZero(t *testing.T) {
	var buf bytes.Buffer
	if err := RenderTable(&buf, []Row{}); err != nil {
		t.Fatal(err)
	}
	goldenCheck(t, "list-zero.golden", buf.Bytes())
}

// TestHints pins the exact English hint strings (Open Question 4) and their
// per-entry order — compose (input) order, which for a real Scan is the
// alphabetical ReadDir order. Hints never touch stdout (tested via render
// goldens, which contain no hint text).
func TestHints(t *testing.T) {
	entries, host, ctxOps := fiveEnvFixture()
	_, hints, err := Compose(context.Background(), entries, host, ctxOps)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"environment 'epsilon': corrupt env.json — run 'docker dcontext remove epsilon' to clean up",
		"environment 'delta': container missing — run 'docker dcontext remove delta' to clean up",
		"environment 'alpha': context 'dcontext-alpha' not found",
		"environment 'alpha': could not read size: exec failed",
	}
	if len(hints) != len(want) {
		t.Fatalf("hints: got %d, want %d\ngot: %v", len(hints), len(want), hints)
	}
	for i := range want {
		if hints[i] != want[i] {
			t.Errorf("hint[%d]: got %q, want %q", i, hints[i], want[i])
		}
	}
}

// TestSortPins the status rank order (running→stopped→missing→partial) then
// name ascending (D-07), independent of input order.
func TestSort(t *testing.T) {
	rows, _ := composeFixture(t)
	wantNames := []string{"alpha", "beta", "gamma", "delta", "epsilon"}
	if len(rows) != len(wantNames) {
		t.Fatalf("rows: got %d, want %d", len(rows), len(wantNames))
	}
	for i, w := range wantNames {
		if rows[i].Name != w {
			t.Errorf("rows[%d]: got %q, want %q", i, rows[i].Name, w)
		}
	}
	wantStatuses := []string{"running", "running", "stopped", "missing", "partial"}
	for i, s := range wantStatuses {
		if rows[i].Status != s {
			t.Errorf("rows[%d].Status: got %q, want %q", i, rows[i].Status, s)
		}
	}
	if !rows[1].Active { // beta: current context matches
		t.Error("beta should be ACTIVE (current == dcontext-beta)")
	}
	if rows[0].Active {
		t.Error("alpha must not be ACTIVE")
	}
}

// TestComposeDaemonError pins the Open Question 3 decision: with environments
// present, a host-daemon failure is a hard error (no degraded table).
func TestComposeDaemonError(t *testing.T) {
	entries, host, ctxOps := fiveEnvFixture()
	host.stateEr = map[string]error{"dcontext-alpha": errors.New("cannot connect to the docker daemon")}
	_, _, err := Compose(context.Background(), entries, host, ctxOps)
	if err == nil {
		t.Fatal("Compose: expected error when host daemon unreachable, got nil")
	}
}
