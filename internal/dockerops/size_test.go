package dockerops

import "testing"

// du -s reports 1 KiB blocks, not bytes: a 10 MiB tree prints 10240. Reading
// that as bytes rendered the SIZE column 1024 times too small.
func TestHumanizeDuKiBScalesBlocksToBytes(t *testing.T) {
	tests := []struct {
		output string
		want   string
	}{
		{output: "10240\t/var/lib/docker\n", want: "10.49MB"},
		{output: "0 /var/lib/docker", want: "0B"},
		{output: "2097152\t/var/lib/docker", want: "2.147GB"},
	}
	for _, tt := range tests {
		got, err := humanizeDuKiB(tt.output)
		if err != nil {
			t.Fatalf("humanizeDuKiB(%q): %v", tt.output, err)
		}
		if got != tt.want {
			t.Fatalf("humanizeDuKiB(%q) = %q, want %q", tt.output, got, tt.want)
		}
	}
	for _, bad := range []string{"", "abc /x", "-5 /x"} {
		if _, err := humanizeDuKiB(bad); err == nil {
			t.Fatalf("humanizeDuKiB(%q) accepted malformed output", bad)
		}
	}
}
