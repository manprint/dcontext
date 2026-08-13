package dockerops

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moby/moby/client"
)

func TestStopContainerMissingIsNoOp(t *testing.T) {
	var stopCalls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/containers/json") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("[]"))
			return
		}
		if strings.Contains(r.URL.Path, "/containers/") && strings.HasSuffix(r.URL.Path, "/stop") {
			stopCalls++
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	c, err := client.New(client.WithHost(server.URL), client.WithAPIVersionNegotiation())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	if err := StopContainer(context.Background(), c, "dcontext-missing", 10); err != nil {
		t.Fatalf("missing container must be a no-op: %v", err)
	}
	if stopCalls != 0 {
		t.Fatalf("stop endpoint called for missing container: %d", stopCalls)
	}
}

func TestStopContainerStopsExistingWithTimeout(t *testing.T) {
	var stopPath string
	var stopQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/containers/json") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"Id":"abc","Names":["/dcontext-demo"],"State":"exited"}]`))
			return
		}
		if strings.Contains(r.URL.Path, "/containers/") && strings.HasSuffix(r.URL.Path, "/stop") {
			stopPath = r.URL.Path
			stopQuery = r.URL.RawQuery
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	c, err := client.New(client.WithHost(server.URL), client.WithAPIVersionNegotiation())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	if err := StopContainer(context.Background(), c, "dcontext-demo", 10); err != nil {
		t.Fatalf("existing container stop failed: %v", err)
	}
	if !strings.HasSuffix(stopPath, "/containers/dcontext-demo/stop") || stopQuery != "t=10" {
		t.Fatalf("unexpected stop request: path=%q query=%q", stopPath, stopQuery)
	}
}

func TestStopContainerPropagatesStopError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/containers/json") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"Id":"abc","Names":["/dcontext-demo"],"State":"running"}]`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/stop") {
			http.Error(w, "stop failed", http.StatusInternalServerError)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	c, err := client.New(client.WithHost(server.URL), client.WithAPIVersionNegotiation())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	if err := StopContainer(context.Background(), c, "dcontext-demo", 10); err == nil {
		t.Fatal("expected stop error to propagate")
	}
}
