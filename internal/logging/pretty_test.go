package logging

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestPrettyWriterIndentsAndAppendsBlankLine(t *testing.T) {
	var out bytes.Buffer
	p := &prettyWriter{w: &out}

	record := []byte(`{"time":"t","level":"INFO","msg":"command event","command":"list","operation":"list","result":"ok","duration_ms":12}` + "\n")
	n, err := p.Write(record)
	if err != nil {
		t.Fatalf("Write returned error: %v", err)
	}
	if n != len(record) {
		t.Fatalf("Write returned %d, want %d (input length)", n, len(record))
	}

	got := out.String()
	if !strings.Contains(got, "\n  \"") {
		t.Errorf("output missing newline-then-indent sequence; got:\n%s", got)
	}
	if !strings.HasSuffix(got, "}\n\n") {
		t.Errorf("output must end with record newline + blank line (}\n\n); got:\n%s", got)
	}
	recordPortion := strings.TrimSuffix(got, "\n\n")
	if err := json.Unmarshal([]byte(recordPortion), &map[string]any{}); err != nil {
		t.Errorf("record portion not valid JSON: %v\n%s", err, recordPortion)
	}
}

func TestPrettyWriterPreservesKeyOrder(t *testing.T) {
	var out bytes.Buffer
	p := &prettyWriter{w: &out}

	record := []byte(`{"time":"t","level":"INFO","msg":"command event","command":"list","operation":"list","result":"ok","duration_ms":12}` + "\n")
	if _, err := p.Write(record); err != nil {
		t.Fatalf("Write returned error: %v", err)
	}

	got := out.String()
	commandIdx := strings.Index(got, `"command"`)
	durationIdx := strings.Index(got, `"duration_ms"`)
	if commandIdx < 0 || durationIdx < 0 {
		t.Fatalf("output missing expected keys; got:\n%s", got)
	}
	if commandIdx > durationIdx {
		t.Errorf("key order changed: \"command\" at %d appears after \"duration_ms\" at %d", commandIdx, durationIdx)
	}
}

func TestPrettyWriterPassesThroughNonJSON(t *testing.T) {
	var out bytes.Buffer
	p := &prettyWriter{w: &out}

	input := []byte("raw output\n")
	n, err := p.Write(input)
	if err != nil {
		t.Fatalf("Write returned error: %v", err)
	}
	if n != len(input) {
		t.Fatalf("Write returned %d, want %d", n, len(input))
	}
	if !bytes.Equal(out.Bytes(), input) {
		t.Errorf("non-JSON payload not passed through byte-identical; got %q, want %q", out.Bytes(), input)
	}
}

func TestPrettyWriterSkipsEmptyPayload(t *testing.T) {
	var out bytes.Buffer
	p := &prettyWriter{w: &out}

	for _, input := range [][]byte{nil, {}, []byte("\n"), []byte("  \n  \n")} {
		out.Reset()
		n, err := p.Write(input)
		if err != nil {
			t.Fatalf("Write(%q) returned error: %v", input, err)
		}
		if n != len(input) {
			t.Fatalf("Write(%q) returned %d, want %d", input, n, len(input))
		}
		if out.Len() != 0 {
			t.Errorf("Write(%q) wrote %q; want nothing", input, out.String())
		}
	}
}

var _ io.Writer = (*prettyWriter)(nil)