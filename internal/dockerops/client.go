// Package dockerops is the ONLY channel through which the dcontext plugin
// reaches the host Docker daemon (SEC-03).
//
// Host-daemon operations go exclusively through one client pinned to the host
// socket (unix:///var/run/docker.sock). Ambient client constructors — the
// ones that follow the current docker context — are forbidden in this package
// and everywhere in internal/: with a dcontext environment active they would
// route requests into that environment's dind daemon (the recursion trap).
// The host socket is a compile-time constant; the daemon is never selected
// from configuration, environment, or docker context.
package dockerops

import (
	"github.com/moby/moby/client"
)

// hostSocket is the host Docker daemon socket (SEC-03). It is the single
// daemon endpoint this plugin ever talks to.
const hostSocket = "unix:///var/run/docker.sock"

// HostClient returns a client pinned to the host daemon socket.
//
// The pinned socket guarantees host-daemon operations never follow the
// current docker context (SEC-03). API negotiation is default-on in the moby
// client v0.6.2 and bounded to [1.40, 1.56], so no negotiation option is
// needed or useful (Pitfall 1).
func HostClient() (*client.Client, error) {
	return client.New(client.WithHost(hostSocket))
}
