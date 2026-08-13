package create

import (
	"errors"
	"fmt"
	"net"
	"syscall"
)

// portScanStart is the D-20 floor: the ascending scan begins at 2375.
const portScanStart = 2375

// portScanSpan is the number of consecutive ports probed (2375..3374).
const portScanSpan = 1000

// AllocatePort returns the first bindable loopback port scanning ascending
// from 2375 (D-20). The probe is a bind-test on the tcp4 127.0.0.1 literal
// only — loopback-only by construction (SEC-02; never 0.0.0.0), closed
// immediately after success. EADDRINUSE advances the scan; any other bind
// error propagates. There is no --port flag anywhere (D-21): the port is
// always allocated automatically.
//
// The bind-test closes before the caller uses the port, so a concurrent
// allocation can race it (TOCTOU) — accepted by locked decision D-20.
func AllocatePort() (int, error) {
	for port := portScanStart; port < portScanStart+portScanSpan; port++ {
		ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			ln.Close() // bind-test semantics (D-20): release, return the port
			return port, nil
		}
		if errors.Is(err, syscall.EADDRINUSE) {
			continue // port taken: advance the scan
		}
		return 0, fmt.Errorf("port probe 127.0.0.1:%d: %w", port, err)
	}
	return 0, fmt.Errorf("no free loopback port in range %d-%d", portScanStart, portScanStart+portScanSpan-1)
}
