package balancer

import (
	"github.com/hemang1404/goedge/internal/backend"
)

// LeastConnections implements a least-connections load balancing strategy.
//
// How it works:
//   - Iterates all alive backends
//   - Selects the one with the fewest active connections
//   - Breaks ties by selecting the first found (stable ordering)
//
// Why this matters:
//   - Round-robin is fair but blind to backend load
//   - If one backend is slow, it accumulates connections
//   - Least-connections naturally routes away from slow backends
//   - This is the default strategy in many production load balancers
//
// Trade-off: We iterate all backends on every request (O(n)).
// For typical backend counts (<100), this is negligible.
// At scale (1000+ backends), you'd want a heap-based approach.
type LeastConnections struct{}

// NewLeastConnections creates a new LeastConnections strategy.
func NewLeastConnections() *LeastConnections {
	return &LeastConnections{}
}

// Next returns the backend with the fewest active connections.
func (lc *LeastConnections) Next(backends []*backend.Backend) *backend.Backend {
	if len(backends) == 0 {
		return nil
	}

	var selected *backend.Backend
	minConns := int64(^uint64(0) >> 1) // max int64

	for _, b := range backends {
		conns := b.ActiveConnections()
		if conns < minConns {
			minConns = conns
			selected = b
		}
	}

	return selected
}
