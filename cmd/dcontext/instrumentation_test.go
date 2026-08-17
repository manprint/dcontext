package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"dcontext/internal/logging"

	"github.com/spf13/cobra"
)

func TestInstrumentCommandEmitsOutcomeAndPreservesError(t *testing.T) {
	var logs bytes.Buffer
	logger, err := logging.New(&logs, logging.Config{Level: "info"})
	if err != nil {
		t.Fatal(err)
	}
	want := errors.New("stable failure")
	cmd := &cobra.Command{Use: "list", RunE: func(*cobra.Command, []string) error { return want }}
	cmd.SetContext(logging.With(context.Background(), logger))
	instrumentCommand(cmd)
	got := cmd.RunE(cmd, nil)
	if !errors.Is(got, want) {
		t.Fatalf("error identity changed: got %v", got)
	}
	line := logs.String()
	for _, field := range []string{`"command": "list"`, `"operation": "list"`, `"result": "error"`, `"error_class": "operation_failed"`, `"duration_ms":`} {
		if !strings.Contains(line, field) {
			t.Fatalf("missing %s in %s", field, line)
		}
	}
}

func TestInstrumentCommandSuccessUsesInfo(t *testing.T) {
	var logs bytes.Buffer
	logger, _ := logging.New(&logs, logging.Config{Level: "info"})
	cmd := &cobra.Command{Use: "list", RunE: func(cmd *cobra.Command, _ []string) error {
		_, _ = cmd.OutOrStdout().Write([]byte("data\n"))
		return nil
	}}
	var stdout bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetContext(logging.With(context.Background(), logger))
	instrumentCommand(cmd)
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatal(err)
	}
	if stdout.String() != "data\n" || !strings.Contains(logs.String(), `"result": "ok"`) || !strings.Contains(logs.String(), slog.LevelInfo.String()) {
		t.Fatalf("stream or outcome changed: stdout=%q logs=%s", stdout.String(), logs.String())
	}
}
