// Package list composes and renders the dcontext environment list view
// (D-07/D-09).
//
// Compose is read-only (D-12): it reconciles each registry entry against live
// host container state (via HostOps) and live context state (via ContextOps)
// and never writes anything back. The consumer-side interfaces (HostOps,
// ContextOps) are the testability seam — golden tests inject fakes;
// production wires dockerops.Host (pinned host socket, SEC-03) and the
// contextops package functions.
package list

import (
	"context"
	"fmt"
	"sort"
	"time"

	"dcontext/internal/dockerops"
	"dcontext/internal/registry"
)

// HostOps is the host-daemon surface Compose needs. Implemented by
// dockerops.Host in production.
type HostOps interface {
	ContainerState(ctx context.Context, name string) (dockerops.ContainerState, error)
	Size(ctx context.Context, name string) (string, error)
}

// ContextOps is the context-store surface Compose needs. Implemented by the
// contextops package functions in production (CLI re-exec + config read).
type ContextOps interface {
	Exists(ctx context.Context, name string) (bool, error)
	Current() (string, error)
}

// statusRank orders the four locked statuses for D-07 sorting:
// running(0) → stopped(1) → missing(2) → partial(3).
var statusRank = map[string]int{"running": 0, "stopped": 1, "missing": 2, "partial": 3}

// Compose reconciles registry entries against live state and returns the
// sorted rows plus repair hints for the caller to print to stderr. Hints
// never enter the rows — stdout purity is decided at the caller (Pitfall 3).
//
// Per-entry problems map to statuses, never to errors (D-13). Host or
// context-source failures with environments present are hard errors — no
// degraded table (Open Question 3 decision).
func Compose(ctx context.Context, entries []registry.Entry, host HostOps, ctxOps ContextOps) ([]Row, []string, error) {
	rows := make([]Row, 0, len(entries))
	var hints []string
	// The current context is one config-file read for the whole view, not one
	// per row: it cannot change meaningfully mid-render, and re-reading it per
	// entry only multiplies the failure surface.
	current := ""
	if len(entries) > 0 {
		cur, err := ctxOps.Current()
		if err != nil {
			return nil, nil, err
		}
		current = cur
	}
	for _, e := range entries {
		if e.Err != nil {
			// D-13: corrupt/unreadable env.json → partial + cleanup hint.
			rows = append(rows, Row{Name: e.Name, Status: "partial", Size: "-"})
			hints = append(hints, fmt.Sprintf("environment '%s': corrupt env.json — run 'docker dcontext remove %s' to clean up", e.Name, e.Name))
			continue
		}
		env := e.Env
		name := "dcontext-" + env.Name // container name derivation (A6)
		st, err := host.ContainerState(ctx, name)
		if err != nil {
			// Open Question 3: envs present + daemon unreachable → error.
			return nil, nil, err
		}
		row := Row{
			Name:    env.Name,
			Status:  "stopped",
			Version: env.Version, // raw string, no v-prefix (Open Question 2)
			Image:   st.Image,
			Size:    "-", // D-08: not-running rows are always "-"
			Created: env.CreatedAt.UTC().Format(time.RFC3339),
		}
		switch {
		case !st.Exists:
			// D-11/D-14: container removed externally → missing + hint, no auto-repair.
			row.Status = "missing"
			// A1: no container to read the image from — fall back to the
			// environment's own record. registry.ImageRef keeps the curated
			// ref for custom-image environments instead of synthesizing a
			// docker:<version>-dind tag that was never used (D-53).
			row.Image = registry.ImageRef(*env)
			hints = append(hints, fmt.Sprintf("environment '%s': container missing — run 'docker dcontext remove %s' to clean up", env.Name, env.Name))
		case st.Running:
			// D-11: context absence does not change status, only adds a hint.
			row.Status = "running"
			if ok, err := ctxOps.Exists(ctx, name); err != nil {
				return nil, nil, err
			} else if !ok {
				hints = append(hints, fmt.Sprintf("environment '%s': context '%s' not found", env.Name, name))
			}
			if size, err := host.Size(ctx, name); err != nil {
				// Pitfall 10: any size error → "-" + stderr note, never crash.
				hints = append(hints, fmt.Sprintf("environment '%s': could not read size: %v", env.Name, err))
			} else {
				row.Size = size
			}
		}
		// D-10: ACTIVE iff currentContext == "dcontext-<name>"; "" never
		// matches (Pitfall 6).
		row.Active = current == name
		rows = append(rows, row)
	}

	// D-07: status rank (running→stopped→missing→partial), then name.
	sort.SliceStable(rows, func(i, j int) bool {
		if ri, rj := statusRank[rows[i].Status], statusRank[rows[j].Status]; ri != rj {
			return ri < rj
		}
		return rows[i].Name < rows[j].Name
	})
	return rows, hints, nil
}
