// Package registry implements the dcontext per-environment state registry
// (STATE-01).
//
// State layout (D-01/D-03): each environment is a directory under
// ~/.dcontext/environments/<name>/ holding an env.json file describing that
// environment; the directory name is the canonical environment identity
// (D-04). The schema is versioned (D-06): every env.json carries a
// schemaVersion field. When the schema changes, a migration path must be
// documented in ARCHITECTURE.md before the version is bumped.
//
// env.json is written atomically (same-dir temp + fsync + rename + dir fsync,
// D-05) and is never world-writable (mode 0600, V4). Reads never take the
// global flock; only state-mutating commands lock (D-05).
package registry

import "time"

// EnvSchemaVersion is the current env.json schema version (D-06). It is
// distinct from the plugin metadata SchemaVersion ("0.1.0") and from the dind
// version stored in Env.Version.
const EnvSchemaVersion = "1"

// Env is the per-environment state persisted in
// ~/.dcontext/environments/<name>/env.json.
//
// The field set is locked by decision D-02: schemaVersion, name, version,
// createdAt, status, previousContext. Port and image digest land in Phase 2
// and are intentionally absent here.
type Env struct {
	// SchemaVersion is the env.json schema version (EnvSchemaVersion).
	SchemaVersion string `json:"schemaVersion,omitempty"`
	// Name is the environment name; it matches the directory name (D-04).
	Name string `json:"name,omitempty"`
	// Version is the dind version string, e.g. "29.7.2".
	Version string `json:"version,omitempty"`
	// CreatedAt is when the environment was created.
	CreatedAt time.Time `json:"createdAt,omitempty"`
	// Status is the last known status (running/stopped/missing).
	Status string `json:"status,omitempty"`
	// PreviousContext is the docker context active before the first activate.
	PreviousContext string `json:"previousContext,omitempty"`
}
