package registry

import "testing"

// TestImageRefKeepsCuratedRefs pins the one derivation of an environment's
// image reference. Two consumers depend on it — list rendering for a missing
// container and import preflight for the pull — and a custom-image
// environment must never be described by a synthesized docker:<version>-dind
// tag it was never created from (D-53).
func TestImageRefKeepsCuratedRefs(t *testing.T) {
	for _, test := range []struct {
		name     string
		env      Env
		expected string
	}{
		{
			name:     "custom image wins over version",
			env:      Env{Version: "29.7.2", Image: "ghcr.io/manprint/dind-official-full:1.0.3"},
			expected: "ghcr.io/manprint/dind-official-full:1.0.3",
		},
		{
			name:     "default path pairs the host version",
			env:      Env{Version: "29.7.2"},
			expected: "docker:29.7.2-dind",
		},
		{
			name:     "legacy archive without image",
			env:      Env{Version: "28.1"},
			expected: "docker:28.1-dind",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := ImageRef(test.env); got != test.expected {
				t.Fatalf("ImageRef = %q, want %q", got, test.expected)
			}
		})
	}
}
