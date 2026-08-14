package main

import "testing"

func TestExportStdoutFlagDefaultsDisabled(t *testing.T) {
	flag := newExportCommand().Flags().Lookup("stdout")
	if flag == nil {
		t.Fatal("--stdout flag not registered")
	}
	if flag.DefValue != "false" {
		t.Fatalf("--stdout default = %q, want false", flag.DefValue)
	}
}
