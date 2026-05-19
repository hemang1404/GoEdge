package backend

import (
	"net/url"
	"sync"
)

// Pool manages a collection of backend servers with concurrency-safe access.
//
// Design decision: We use sync.RWMutex instead of channels because:
//   - The pool is shared state, not a communication mechanism
//   - Read operations (every request) vastly outnumber writes (health checks)
//   - RWMutex allows concurrent reads, which is critical for throughput
//   - Channel-based state protection adds unnecessary latency and complexity
type Pool struct {
	mu       sync.RWMutex
	backends []*Backend
}

// NewPool creates a BackendPool from a slice of Backends.
func NewPool(backends []*Backend) *Pool {
	return &Pool{
		backends: backends,
	}
}

// GetBackends returns all backends regardless of health status.
// Holds a read lock — safe for concurrent access from request handlers.
func (p *Pool) GetBackends() []*Backend {
	p.mu.RLock()
	defer p.mu.RUnlock()

	// Return a copy of the slice header to prevent callers from
	// modifying the pool's internal slice. The Backend pointers
	// are shared intentionally — their mutable fields use atomics.
	result := make([]*Backend, len(p.backends))
	copy(result, p.backends)
	return result
}

// GetAliveBackends returns only backends that are currently healthy.
// This is the primary method used by load balancer strategies.
func (p *Pool) GetAliveBackends() []*Backend {
	p.mu.RLock()
	defer p.mu.RUnlock()

	var alive []*Backend
	for _, b := range p.backends {
		if b.IsAlive() {
			alive = append(alive, b)
		}
	}
	return alive
}

// MarkBackendStatus updates a backend's alive status by URL.
// Called by the health checker — acquires a write lock.
func (p *Pool) MarkBackendStatus(backendURL *url.URL, alive bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	for _, b := range p.backends {
		if b.URL.String() == backendURL.String() {
			b.SetAlive(alive)
			if alive {
				b.ResetFailures()
			}
			return
		}
	}
}

// AliveCount returns the number of healthy backends.
// Used by Prometheus metrics to track available capacity.
func (p *Pool) AliveCount() int {
	p.mu.RLock()
	defer p.mu.RUnlock()

	count := 0
	for _, b := range p.backends {
		if b.IsAlive() {
			count++
		}
	}
	return count
}

// Len returns the total number of backends in the pool.
func (p *Pool) Len() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.backends)
}
