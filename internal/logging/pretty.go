package logging

import (
	"bytes"
	"encoding/json"
	"io"
)

// prettyWriter wraps an io.Writer and re-formats each complete slog JSON
// record as 2-space indented multi-line JSON followed by a single trailing
// blank line. stdlib slog serializes each record as one Write call, so a
// stateless wrapper is sufficient and concurrency-safe.
type prettyWriter struct {
	w io.Writer
}

func (p *prettyWriter) Write(b []byte) (int, error) {
	line := bytes.TrimSpace(b)
	if len(line) == 0 {
		return len(b), nil
	}

	var buf bytes.Buffer
	if err := json.Indent(&buf, line, "", "  "); err != nil {
		// Payload is not valid JSON — pass through unchanged, never drop bytes.
		return p.w.Write(b)
	}

	// json.Indent emits no trailing newline; add the record terminator plus
	// one trailing blank line so the shell prompt is not glued to the JSON.
	buf.WriteString("\n\n")
	if _, err := p.w.Write(buf.Bytes()); err != nil {
		return 0, err
	}
	return len(b), nil
}
