package balancer

import (
	"sync/atomic"

	"github.com/hemang1404/goedge/internal/backend"
)

// RoundRobin implements a round-robin load balancing strategy.
//
// How it works:
//   - Maintains an atomic counter that increments on each request
//   - Uses modulo arithmetic to cycle through alive backends
//   - Atomic counter ensures lock-free operation even under high concurrency
//
// Why atomic instead of mutex?
//   - The counter is the only shared state
//   - Atomic operations are ~10x faster than mutex lock/unlock
//   - No risk of deadlocks
//   - Perfect fit for a single-value counter pattern
type RoundRobin struct {
	current atomic.Uint64
}

// NewRoundRobin creates a new RoundRobin strategy.
func NewRoundRobin() *RoundRobin {
	return &RoundRobin{}
}

// Next returns the next backend in round-robin order.
// Thread-safe via atomic counter increment.
func (rr *RoundRobin) Next(backends []*backend.Backend) *backend.Backend {
	n := len(backends)
	if n == 0 {
		return nil
	}

	// Atomically increment and get the new value.
	// Modulo gives us the index into the backends slice.
	idx := rr.current.Add(1)
	return backends[idx%uint64(n)]
}
