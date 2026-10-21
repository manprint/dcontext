// Package create implements the dcontext create pipeline primitives
// (Phase 2).
//
// Contract (D-31): every create input is validated BEFORE any state mutation.
// This package holds the pure validators and resolvers — framework-free, no
// plugin SDK, no AppError class; errors propagate to the command layer which
// prints them (D-33: clear, actionable messages).
package create

import (
	"fmt"
	"regexp"
)

// nameRe matches the locked name charset (D-32): lowercase letters, digits,
// dot, underscore, hyphen. Upper case, spaces, and any other punctuation are
// rejected.
var nameRe = regexp.MustCompile(`^[a-z0-9._-]+$`)

// maxNameLen is the docker container-name limit (D-32).
const maxNameLen = 63

// reservedPrefix is banned to keep scan/list unambiguous (A6): every name
// dcontext manages itself starts with "dcontext-", so user environments must
// not collide with that namespace.
const reservedPrefix = "dcontext-"

// ValidateName checks an environment name against the locked rules (D-32):
// charset [a-z0-9._-], max 63 chars (docker container-name limit), no
// "dcontext-" prefix, no leading dot. The name is a path component under the
// registry root: "." and ".." would resolve to the root or its parent, and
// dot-names are reserved for import stage and backup directories. It must be
// called before any state mutation (D-31).
//
// Each rejection class returns an actionable error naming the rule it
// violated (D-33); the exact strings are pinned by name_test.go.
func ValidateName(name string) error {
	if name == "" {
		return fmt.Errorf("invalid environment name: name must not be empty (use only [a-z0-9._-], max %d chars)", maxNameLen)
	}
	if len(name) > maxNameLen {
		return fmt.Errorf("invalid environment name %q: too long — max %d chars (got %d)", name, maxNameLen, len(name))
	}
	if !nameRe.MatchString(name) {
		return fmt.Errorf("invalid environment name %q: use only [a-z0-9._-], max %d chars", name, maxNameLen)
	}
	if name[0] == '.' {
		return fmt.Errorf("invalid environment name %q: must not start with \".\" (reserved for dcontext working directories)", name)
	}
	if len(name) >= len(reservedPrefix) && name[:len(reservedPrefix)] == reservedPrefix {
		return fmt.Errorf("invalid environment name %q: must not start with %q (reserved for dcontext-managed names)", name, reservedPrefix)
	}
	return nil
}
