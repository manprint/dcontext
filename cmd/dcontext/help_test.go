package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestHelpMatrixIsDeclarativeAndComplete(t *testing.T) {
	root := newRootCmd()
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	want := []string{"list", "create", "activate", "deactivate", "remove", "export", "import"}
	got := root.Commands()
	if len(got) != len(want) {
		t.Fatalf("command count = %d, want %d", len(got), len(want))
	}
	for _, name := range want {
		cmd, _, err := root.Find([]string{name})
		if err != nil || cmd.Name() != name {
			t.Fatalf("find %s: %v", name, err)
		}
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		if err := cmd.Help(); err != nil {
			t.Fatalf("help %s: %v", name, err)
		}
		if !strings.Contains(out.String(), cmd.Use) || (cmd.Short == "" && cmd.Long == "") {
			t.Fatalf("help %s missing usage or summary metadata: %s", name, out.String())
		}
	}
}

func TestHelpDoesNotInitializeLogger(t *testing.T) {
	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"export", "--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), `"level"`) || strings.Contains(out.String(), "DCTX-HELPER") {
		t.Fatalf("help emitted operational diagnostics: %s", out.String())
	}
}

func TestHelperIsHiddenFromNormalCommands(t *testing.T) {
	root := newRootCmd()
	for _, cmd := range root.Commands() {
		if cmd.Name() == "archive-helper" || strings.Contains(cmd.Use, "archive-helper") {
			t.Fatal("archive helper exposed in command tree")
		}
	}
}
