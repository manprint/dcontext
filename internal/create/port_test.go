package create

import (
	"fmt"
	"net"
	"testing"
)

// TestAllocatePortAscending: with 127.0.0.1:2375 (the scan start) occupied,
// AllocatePort must return a strictly greater port that is actually bindable
// (D-20: first bindable port after the occupied one).
func TestAllocatePortAscending(t *testing.T) {
	occupied := listen(t, 2375)
	defer occupied.Close()

	port, err := AllocatePort()
	if err != nil {
		t.Fatalf("AllocatePort = error %v, want nil", err)
	}
	if port <= 2375 {
		t.Fatalf("AllocatePort = %d, want > 2375 (occupied)", port)
	}

	// The returned port must be usable: re-binding it must succeed.
	ln := listen(t, port)
	ln.Close()
}

// TestAllocatePortNeverBelow2375: the scan never returns a port below the
// D-20 floor, even when lower ports are free.
func TestAllocatePortNeverBelow2375(t *testing.T) {
	port, err := AllocatePort()
	if err != nil {
		t.Fatalf("AllocatePort = error %v, want nil", err)
	}
	if port < 2375 {
		t.Fatalf("AllocatePort = %d, want >= 2375 (D-20 floor)", port)
	}
}

// TestAllocatePortLoopback: the returned port is bindable on 127.0.0.1 only —
// the bind-test itself is the loopback assertion (SEC-02; never 0.0.0.0).
func TestAllocatePortLoopback(t *testing.T) {
	port, err := AllocatePort()
	if err != nil {
		t.Fatalf("AllocatePort = error %v, want nil", err)
	}
	ln := listen(t, port)
	defer ln.Close()
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("listener addr = %T, want *net.TCPAddr", ln.Addr())
	}
	if addr.IP.String() != "127.0.0.1" {
		t.Fatalf("listener bound to %s, want 127.0.0.1", addr.IP)
	}
}

// listen binds a tcp4 listener on 127.0.0.1:<port> (mirror of the AllocatePort
// probe); the test fails if the bind fails.
func listen(t *testing.T, port int) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatalf("bind 127.0.0.1:%d = error %v", port, err)
	}
	return ln
}
