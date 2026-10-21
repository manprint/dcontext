package main

import (
	"runtime/debug"
	"testing"
)

func TestPluginVersionPrefersInjectedThenVCSThenDev(t *testing.T) {
	stamped := &debug.BuildInfo{Main: debug.Module{Version: "v1.3.0"}}
	devel := &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}
	for _, test := range []struct {
		name     string
		injected string
		info     *debug.BuildInfo
		ok       bool
		want     string
	}{
		{"injected wins", "v1.3.0-2-gabc1234", stamped, true, "v1.3.0-2-gabc1234"},
		{"vcs stamp", "", stamped, true, "v1.3.0"},
		{"devel build", "", devel, true, "dev"},
		{"no build info", "", nil, false, "dev"},
	} {
		if got := pluginVersion(test.injected, test.info, test.ok); got != test.want {
			t.Errorf("%s: pluginVersion = %q, want %q", test.name, got, test.want)
		}
	}
}
