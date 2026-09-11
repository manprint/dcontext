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
// The field set is locked by decisions D-02 + D-34: schemaVersion, name,
// version, createdAt, status, previousContext, port, digest. The D-34 fields
// (port, digest) are additive (A3): Phase 1 env.json files without them still
// scan clean via omitempty. D-53 adds image (custom-path only, D-34
// precedent — additive, no schema bump).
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
	// Port is the loopback TCP port the env daemon listens on (D-20).
	Port int `json:"port,omitempty"`
	// Digest is the resolved dind image manifest digest (D-35).
	Digest string `json:"digest,omitempty"`
	// Image is the curated image ref the env was created from (D-53).
	// Written on the custom path only; empty on the default path.
	Image string `json:"image,omitempty"`
}

// ImageRef is the image reference an environment was created from: the
// recorded curated ref verbatim when present (D-53, custom-image
// environments), otherwise the host-version-paired docker:<Version>-dind
// (D-37, the default path and pre-D-53 archives). It is the single source of
// truth for every consumer that has only an Env to work from — list
// rendering and import preflight must never derive the reference
// independently or they drift apart for custom-image environments.
func ImageRef(env Env) string {
	if env.Image != "" {
		return env.Image
	}
	return "docker:" + env.Version + "-dind"
}
