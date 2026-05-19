// Package proxy implements the core reverse proxy handler.
//
// This is the heart of GoEdge — it receives an HTTP request, selects a
// backend via the load balancer strategy, and forwards the request using
// Go's httputil.ReverseProxy.
//
// Key design decisions:
//   - We create one ReverseProxy per backend (not per request) for connection reuse
//   - The Director function rewrites the request URL to target the selected backend
//   - Custom ErrorHandler captures backend failures for retry middleware
//   - X-Forwarded-For and other proxy headers are handled automatically
package proxy

import (
	"context"
	"fmt"
	"net/http"

	"github.com/hemang1404/goedge/internal/backend"
	"github.com/hemang1404/goedge/internal/balancer"
)

// contextKey is an unexported type for context keys to avoid collisions.
type contextKey string

const (
	// ContextKeyBackend stores the selected backend in the request context.
	// This allows downstream middleware (logging, metrics) to know which
	// backend handled the request.
	ContextKeyBackend contextKey = "backend"

	// ContextKeyError stores any proxy error in the request context.
	// Used by the retry middleware to detect failures.
	ContextKeyError contextKey = "proxy_error"
)

// Handler implements http.Handler and proxies requests to backends.
type Handler struct {
	pool     *backend.Pool
	strategy balancer.Strategy
}

// NewHandler creates a proxy handler with the given backend pool and strategy.
func NewHandler(pool *backend.Pool, strategy balancer.Strategy) *Handler {
	return &Handler{
		pool:     pool,
		strategy: strategy,
	}
}

// ServeHTTP selects a backend and proxies the request.
//
// Request flow:
//  1. Get alive backends from pool
//  2. Use strategy to select one
//  3. Track the active connection count
//  4. Store selected backend in context (for logging/metrics)
//  5. Forward via ReverseProxy
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	backends := h.pool.GetAliveBackends()
	if len(backends) == 0 {
		http.Error(w, "no healthy backends available", http.StatusServiceUnavailable)
		return
	}

	selected := h.strategy.Next(backends)
	if selected == nil {
		http.Error(w, "no backend selected", http.StatusServiceUnavailable)
		return
	}

	// Store the selected backend in context for downstream middleware.
	ctx := context.WithValue(r.Context(), ContextKeyBackend, selected)
	r = r.WithContext(ctx)

	// Track active connections for least-connections balancing.
	selected.IncrConnections()
	defer selected.DecrConnections()

	// Configure the reverse proxy's director to rewrite the request URL.
	// We use the backend's pre-configured ReverseProxy but override the
	// Director per-request to set the correct target URL and preserve
	// the original request path.
	selected.ReverseProxy.Director = func(req *http.Request) {
		req.URL.Scheme = selected.URL.Scheme
		req.URL.Host = selected.URL.Host
		req.Host = selected.URL.Host

		// Preserve the original request path and query
		// The client's path is forwarded as-is to the backend.
		if _, ok := req.Header["User-Agent"]; !ok {
			// Prevent sending the default User-Agent header
			req.Header.Set("User-Agent", "")
		}
	}

	// Custom error handler to capture backend failures.
	// Without this, httputil.ReverseProxy writes a generic 502 and we
	// lose the ability to retry with a different backend.
	selected.ReverseProxy.ErrorHandler = func(rw http.ResponseWriter, req *http.Request, err error) {
		selected.IncrFailures()

		// Store the error in context so retry middleware can detect it
		*req = *req.WithContext(context.WithValue(req.Context(), ContextKeyError, err))

		http.Error(rw, fmt.Sprintf("proxy error: %v", err), http.StatusBadGateway)
	}

	selected.ReverseProxy.ServeHTTP(w, r)
}

// GetBackendFromContext extracts the selected backend from the request context.
// Used by logging and metrics middleware.
func GetBackendFromContext(ctx context.Context) *backend.Backend {
	b, _ := ctx.Value(ContextKeyBackend).(*backend.Backend)
	return b
}

// GetErrorFromContext extracts a proxy error from the request context.
// Returns nil if no error occurred.
func GetErrorFromContext(ctx context.Context) error {
	err, _ := ctx.Value(ContextKeyError).(error)
	return err
}
