package create

import (
	"fmt"
	"sort"
	"strings"
)

// curatedImages is the single source of truth for help, validation, and
// resolution (CIM-02). Full refs stay internal to this package — never
// exposed in help or list output. Tag pin: versioned 1.2.2, never the
// floating tag (CIM-08 digest-pin policy; 1.2.2 is the newest tag of both
// images, live-verified on GHCR 2026-10-21). Post-pull digest capture (repoDigests, fail-closed on
// empty) is the Phase 12 rule — see the Digest-Pin Policy record in the
// phase plan. This map is compile-time constant by convention: consumers
// must never mutate it; accessors are the only read path.
var curatedImages = map[string]string{
	"dind-official-full":         "ghcr.io/manprint/dind-official-full:1.2.2",
	"dind-official-full-minimal": "ghcr.io/manprint/dind-official-full-minimal:1.2.2",
}

// CustomImageRef resolves a curated name to its full internal ref
// (exact, case-sensitive map lookup — CIM-03). ok=false on unknown names.
func CustomImageRef(name string) (ref string, ok bool) {
	ref, ok = curatedImages[name]
	return ref, ok
}

// CustomImageNames returns the curated names in sorted order (CIM-02).
// Sorted ⇒ deterministic help listing (HLP-06 byte-stability) and
// deterministic error messages. A fresh slice is allocated on every call —
// callers can never mutate the underlying map keys.
func CustomImageNames() []string {
	names := make([]string, 0, len(curatedImages))
	for name := range curatedImages {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ValidateCustomImage implements the exact-case-sensitive-match contract
// (CIM-03, D-31): unknown names fail hard with an actionable error listing
// the valid choices. Pure — no daemon, no I/O, no mutation. The choices
// list comes from CustomImageNames(), so the error can never drift from
// the map.
func ValidateCustomImage(name string) error {
	if _, ok := curatedImages[name]; ok {
		return nil
	}
	return fmt.Errorf("invalid custom image %q: must be one of [%s]", name, strings.Join(CustomImageNames(), " "))
}
