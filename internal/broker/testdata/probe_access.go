package broker

import "net"

func TestAdmission533(ln net.Listener, public bool) (net.Listener, int, func() int) {
	g := newGuardedListener(ln)
	g.public = public
	max := maxConnectionsPerSource
	if public {
		max = maxConnectionsPerPublicSource
	}
	return g, max, func() int {
		g.mu.Lock()
		defer g.mu.Unlock()
		n := 0
		for _, opens := range g.perSource {
			n += opens
		}
		return n
	}
}
