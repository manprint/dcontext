package dockerops

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/client"
)

func TestImageAvailableExists(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/images/xyz/json") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"Id":"sha256:xyz"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	h := newTestHost(t, server.URL)
	ok, err := h.ImageAvailable(context.Background(), "xyz")
	if err != nil {
		t.Fatalf("ImageAvailable: %v", err)
	}
	if !ok {
		t.Fatal("expected image available")
	}
}

func TestImageAvailableMissingIsFalseNotError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"No such image: xyz"}`, http.StatusNotFound)
	}))
	defer server.Close()

	h := newTestHost(t, server.URL)
	ok, err := h.ImageAvailable(context.Background(), "xyz")
	if err != nil {
		t.Fatalf("missing image must not be an error: %v", err)
	}
	if ok {
		t.Fatal("expected missing image to be unavailable")
	}
}

func TestImageAvailableEmptyIDIsFalse(t *testing.T) {
	h := &Host{}
	ok, err := h.ImageAvailable(context.Background(), "")
	if err != nil {
		t.Fatalf("empty id must not error: %v", err)
	}
	if ok {
		t.Fatal("empty id must be unavailable")
	}
}

func TestImageAvailablePropagatesDaemonError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "daemon exploded", http.StatusInternalServerError)
	}))
	defer server.Close()

	h := newTestHost(t, server.URL)
	if _, err := h.ImageAvailable(context.Background(), "xyz"); err == nil {
		t.Fatal("expected daemon error to propagate")
	}
}

func TestContainerExistsTrue(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/containers/json") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"Id":"abc","Names":["/dcontext-demo"],"State":"running"}]`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	h := newTestHost(t, server.URL)
	exists, err := h.ContainerExists(context.Background(), "dcontext-demo")
	if err != nil {
		t.Fatalf("ContainerExists: %v", err)
	}
	if !exists {
		t.Fatal("expected container to exist")
	}
}

func TestContainerExistsFalse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/containers/json") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("[]"))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	h := newTestHost(t, server.URL)
	exists, err := h.ContainerExists(context.Background(), "dcontext-missing")
	if err != nil {
		t.Fatalf("ContainerExists: %v", err)
	}
	if exists {
		t.Fatal("expected container to be absent")
	}
}

func TestContainerSnapshotPopulatesIdentity(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/containers/dcontext-demo/json") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"Id":"abc123","Name":"/dcontext-demo","Config":{"Image":"docker:29.7.2-dind"},"HostConfig":{},"State":{"Running":true}}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	h := newTestHost(t, server.URL)
	snap, err := h.ContainerSnapshot(context.Background(), "dcontext-demo")
	if err != nil {
		t.Fatalf("ContainerSnapshot: %v", err)
	}
	if !snap.Exists || !snap.Running {
		t.Fatalf("expected existing running snapshot, got %+v", snap)
	}
	if snap.ID != "abc123" {
		t.Fatalf("unexpected ID: %q", snap.ID)
	}
	if snap.Image != "docker:29.7.2-dind" {
		t.Fatalf("unexpected image: %q", snap.Image)
	}
	if snap.Config.Name != "dcontext-demo" {
		t.Fatalf("unexpected config name: %q", snap.Config.Name)
	}
}

func TestContainerSnapshotMissingIsNotError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"No such container: dcontext-missing"}`, http.StatusNotFound)
	}))
	defer server.Close()

	h := newTestHost(t, server.URL)
	snap, err := h.ContainerSnapshot(context.Background(), "dcontext-missing")
	if err != nil {
		t.Fatalf("missing container must not error: %v", err)
	}
	if snap.Exists {
		t.Fatal("expected snapshot of missing container to be Exists=false")
	}
}

func TestContainerSnapshotPropagatesDaemonError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "daemon exploded", http.StatusInternalServerError)
	}))
	defer server.Close()

	h := newTestHost(t, server.URL)
	if _, err := h.ContainerSnapshot(context.Background(), "dcontext-demo"); err == nil {
		t.Fatal("expected daemon error to propagate")
	}
}

func TestInspectImageMissingMapsToErrImageNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"No such image: docker:29.7.2-dind"}`, http.StatusNotFound)
	}))
	defer server.Close()

	h := newTestHost(t, server.URL)
	_, err := h.InspectImage(context.Background(), "docker:29.7.2-dind")
	if err == nil || !strings.Contains(err.Error(), ErrImageNotFound.Error()) {
		t.Fatalf("expected ErrImageNotFound wrapping, got %v", err)
	}
}

func TestImageStatePopulatesIdentity(t *testing.T) {
	inspected := inspectResponseFixture()
	st := imageState(inspected)
	if !st.Exists || !st.Available {
		t.Fatal("expected Exists and Available")
	}
	if st.ID != "sha256:deadbeef" {
		t.Fatalf("unexpected ID: %q", st.ID)
	}
	if st.CanonicalTag != "docker:29.7.2-dind" {
		t.Fatalf("unexpected tag: %q", st.CanonicalTag)
	}
	if st.ContentDigest != "sha256:deadbeef" {
		t.Fatalf("unexpected content digest: %q", st.ContentDigest)
	}
	if len(st.RepoDigests) != 1 || st.RepoDigests[0] != "docker@sha256:digest" {
		t.Fatalf("unexpected repo digests: %v", st.RepoDigests)
	}
}

func TestImageStateCopyDoesNotAliasRepoDigests(t *testing.T) {
	inspected := inspectResponseFixture()
	st := imageState(inspected)
	st.RepoDigests[0] = "mutated"
	if inspected.RepoDigests[0] != "docker@sha256:digest" {
		t.Fatal("imageState must copy RepoDigests, not alias the source slice")
	}
}

func inspectResponseFixture() image.InspectResponse {
	return image.InspectResponse{
		ID:          "sha256:deadbeef",
		RepoTags:    []string{"docker:29.7.2-dind"},
		RepoDigests: []string{"docker@sha256:digest"},
	}
}

func newTestHost(t *testing.T, addr string) *Host {
	t.Helper()
	c, err := client.New(client.WithHost(addr), client.WithAPIVersionNegotiation())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return &Host{c: c}
}
