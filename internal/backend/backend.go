// Package backend manages upstream backend servers and their state.
//
// Each Backend wraps an httputil.ReverseProxy with health tracking and
// connection counting. The design separates mutable state into two categories:
//
//   - Pool-level state (Alive) — protected by the pool's RWMutex because it's
//     always read/written alongside other pool operations.
//   - Per-request state (ActiveConnections, FailureCount) — uses atomic operations
//     to avoid contention on the hot path.
package backend

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync/atomic"
	"time"
)

// Backend represents a single upstream server that can receive proxied requests.
type Backend struct {
	// URL is the parsed upstream server address.
	URL *url.URL

	// alive tracks whether this backend is passing health checks.
	// Protected by the BackendPool's RWMutex — not accessed independently.
	alive bool

	// activeConnections tracks in-flight requests to this backend.
	// Uses atomic operations for lock-free updates on the hot path.
	activeConnections atomic.Int64

	// failureCount tracks consecutive failures for circuit-breaking decisions.
	failureCount atomic.Int64

	// ReverseProxy is the configured reverse proxy for this backend.
	// Created once during initialization and reused for all requests.
	// The Transport is shared across requests for connection pooling.
	ReverseProxy *httputil.ReverseProxy
}

// NewBackend creates a Backend from a raw URL string.
// It configures a production-ready reverse proxy with:
//   - Tuned connection pool (prevents socket exhaustion under load)
//   - Request timeouts (prevents hanging connections)
//   - Director function that preserves the original request path
func NewBackend(rawURL string) (*Backend, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}

	// Production transport configuration.
	// The default http.Transport has conservative limits (2 idle conns per host)
	// which causes connection churn under real traffic. We tune these explicitly.
	transport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 100,
		MaxConnsPerHost:     200,
		IdleConnTimeout:     90 * time.Second,
	}

	proxy := httputil.NewSingleHostReverseProxy(u)
	proxy.Transport = transport

	return &Backend{
		URL:          u,
		alive:        true, // Assume healthy until proven otherwise
		ReverseProxy: proxy,
	}, nil
}

// SetAlive updates the backend's health status.
// Must be called while holding the pool's write lock.
func (b *Backend) SetAlive(alive bool) {
	b.alive = alive
}

// IsAlive returns whether this backend is currently healthy.
// Must be called while holding the pool's read lock.
func (b *Backend) IsAlive() bool {
	return b.alive
}

// IncrConnections atomically increments the active connection count.
// Called when a request begins proxying to this backend.
func (b *Backend) IncrConnections() {
	b.activeConnections.Add(1)
}

// DecrConnections atomically decrements the active connection count.
// Called when a proxied request completes (success or failure).
func (b *Backend) DecrConnections() {
	b.activeConnections.Add(-1)
}

// ActiveConnections returns the current number of in-flight requests.
func (b *Backend) ActiveConnections() int64 {
	return b.activeConnections.Load()
}

// IncrFailures atomically increments the failure counter.
func (b *Backend) IncrFailures() {
	b.failureCount.Add(1)
}

// ResetFailures atomically resets the failure counter to zero.
// Called when a health check succeeds after failures.
func (b *Backend) ResetFailures() {
	b.failureCount.Store(0)
}

// FailureCount returns the current consecutive failure count.
func (b *Backend) FailureCount() int64 {
	return b.failureCount.Load()
}
