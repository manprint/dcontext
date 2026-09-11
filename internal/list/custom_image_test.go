package list

import (
	"context"
	"testing"

	"dcontext/internal/dockerops"
	"dcontext/internal/registry"
)

// TestMissingRowKeepsTheCuratedImageRef pins the IMAGE column for a
// custom-image environment whose container was removed outside dcontext.
//
// With no container to read the image from, the row falls back to the
// environment record. Synthesizing docker:<version>-dind there would report an
// image the environment was never created from — and VERSION on the custom
// path is the env daemon's own version, so the synthesized tag is not even a
// real tag. The hint tells the user to remove the environment, so the row has
// to describe the thing they are about to delete accurately (D-53).
func TestMissingRowKeepsTheCuratedImageRef(t *testing.T) {
	entries := []registry.Entry{
		{Name: "curated", Env: &registry.Env{
			SchemaVersion: registry.EnvSchemaVersion,
			Name:          "curated",
			Version:       "29.7.2",
			Image:         "ghcr.io/manprint/dind-official-full:1.0.3",
			Status:        "running",
		}},
		{Name: "paired", Env: &registry.Env{
			SchemaVersion: registry.EnvSchemaVersion,
			Name:          "paired",
			Version:       "29.7.2",
			Status:        "running",
		}},
	}
	host := &fakeHost{states: map[string]dockerops.ContainerState{}} // nothing exists
	rows, hints, err := Compose(context.Background(), entries, host, &fakeCtxOps{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || len(hints) != 2 {
		t.Fatalf("rows=%d hints=%d, want 2 and 2", len(rows), len(hints))
	}
	byName := map[string]Row{}
	for _, r := range rows {
		byName[r.Name] = r
	}
	if got := byName["curated"]; got.Status != "missing" || got.Image != "ghcr.io/manprint/dind-official-full:1.0.3" {
		t.Fatalf("curated row = %+v, want missing with the curated ref", got)
	}
	if got := byName["paired"]; got.Status != "missing" || got.Image != "docker:29.7.2-dind" {
		t.Fatalf("paired row = %+v, want missing with the host-paired tag", got)
	}
}

// countingCtxOps records how often the current context is read.
type countingCtxOps struct {
	fakeCtxOps
	currentCalls int
}

func (c *countingCtxOps) Current() (string, error) {
	c.currentCalls++
	return c.fakeCtxOps.current, nil
}

// TestComposeReadsCurrentContextOnce pins that the ACTIVE column costs one
// config read for the whole view, not one per environment: the value cannot
// change meaningfully mid-render, and re-reading multiplies the failure
// surface of a read-only command over a user's config file.
func TestComposeReadsCurrentContextOnce(t *testing.T) {
	entries := []registry.Entry{
		{Name: "a", Env: &registry.Env{Name: "a", Status: "stopped"}},
		{Name: "b", Env: &registry.Env{Name: "b", Status: "stopped"}},
		{Name: "c", Env: &registry.Env{Name: "c", Status: "stopped"}},
	}
	host := &fakeHost{states: map[string]dockerops.ContainerState{
		"dcontext-a": {Exists: true},
		"dcontext-b": {Exists: true},
		"dcontext-c": {Exists: true},
	}}
	ctxOps := &countingCtxOps{fakeCtxOps: fakeCtxOps{current: "dcontext-b"}}
	rows, _, err := Compose(context.Background(), entries, host, ctxOps)
	if err != nil {
		t.Fatal(err)
	}
	if ctxOps.currentCalls != 1 {
		t.Fatalf("Current() called %d times, want exactly 1", ctxOps.currentCalls)
	}
	active := 0
	for _, r := range rows {
		if r.Active {
			active++
			if r.Name != "b" {
				t.Fatalf("wrong row marked active: %+v", r)
			}
		}
	}
	if active != 1 {
		t.Fatalf("active rows = %d, want 1", active)
	}
}

// TestComposeWithoutEntriesNeverReadsCurrentContext keeps the zero-environment
// path free of any state lookup at all (Open Question 3).
func TestComposeWithoutEntriesNeverReadsCurrentContext(t *testing.T) {
	ctxOps := &countingCtxOps{}
	rows, hints, err := Compose(context.Background(), nil, &fakeHost{}, ctxOps)
	if err != nil || len(rows) != 0 || len(hints) != 0 {
		t.Fatalf("rows=%v hints=%v err=%v", rows, hints, err)
	}
	if ctxOps.currentCalls != 0 {
		t.Fatalf("Current() called %d times on the zero-environment path", ctxOps.currentCalls)
	}
}
