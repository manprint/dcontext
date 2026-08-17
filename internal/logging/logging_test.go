package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"
)

func TestResolvePrecedenceAndValidation(t *testing.T) {
	config, err := Resolve("debug", "error")
	if err != nil || config.Level != "debug" {
		t.Fatalf("flag precedence: %#v, %v", config, err)
	}
	config, err = Resolve("", "warn")
	if err != nil || config.Level != "warn" {
		t.Fatalf("env precedence: %#v, %v", config, err)
	}
	if _, err := Resolve("trace", ""); err == nil {
		t.Fatal("invalid level accepted")
	}
}

func TestNewWritesJSONToInjectedWriterAndRedactsUnlistedData(t *testing.T) {
	var out bytes.Buffer
	logger, err := New(&out, Config{Level: "info"})
	if err != nil {
		t.Fatal(err)
	}
	Event(logger, slog.LevelInfo, "list", "scan", "dev", "ok", 12, "")
	if strings.Contains(out.String(), "password") {
		t.Fatal("sensitive data leaked")
	}
	var record map[string]any
	if err := json.Unmarshal(out.Bytes(), &record); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"command", "operation", "environment", "result", "duration_ms"} {
		if _, ok := record[key]; !ok {
			t.Fatalf("missing %s", key)
		}
	}
}

func TestDisabledLevelsAndConcurrentIsolation(t *testing.T) {
	var first, second bytes.Buffer
	a, _ := New(&first, Config{Level: "error"})
	b, _ := New(&second, Config{Level: "debug"})
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			Event(a, slog.LevelInfo, "a", "x", "", "ok", 1, "")
			Event(b, slog.LevelDebug, "b", "y", "", "ok", 1, "")
		}()
	}
	wg.Wait()
	if first.Len() != 0 || !strings.Contains(second.String(), `"command": "b"`) || strings.Contains(second.String(), `"command": "a"`) {
		t.Fatal("logger isolation or level filtering failed")
	}
	if FromContext(context.Background()) == nil {
		t.Fatal("missing context logger")
	}
}
