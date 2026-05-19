// Package middleware provides composable HTTP middleware for GoEdge.
//
// Middleware pattern in Go:
//   A middleware is a function that takes an http.Handler and returns a new
//   http.Handler that wraps the original with additional behavior.
//
//   type Middleware func(http.Handler) http.Handler
//
//   This pattern is powerful because:
//   - Middleware are composable (stack them in any order)
//   - Each middleware has a single responsibility
//   - The handler chain is built at startup, not per-request
//   - No runtime overhead from dynamic dispatch
package middleware

import "net/http"

// Middleware is a function that wraps an http.Handler with additional behavior.
type Middleware func(http.Handler) http.Handler

// Chain applies middleware in the given order, where the first middleware
// is the outermost (executed first on request, last on response).
//
// Example:
//
//	handler := Chain(proxy, Logging, Metrics, Timeout, Retry)
//
// Request flow:  Logging → Metrics → Timeout → Retry → Proxy
// Response flow: Proxy → Retry → Timeout → Metrics → Logging
//
// This ordering matters:
//   - Logging is outermost to capture total latency including all middleware
//   - Metrics wraps timeout to record timeout events
//   - Timeout wraps retry to limit total time across all retry attempts
//   - Retry is innermost to only retry the proxy call, not the entire chain
func Chain(handler http.Handler, middlewares ...Middleware) http.Handler {
	// Apply in reverse order so the first middleware in the list
	// is the outermost wrapper (executed first).
	for i := len(middlewares) - 1; i >= 0; i-- {
		handler = middlewares[i](handler)
	}
	return handler
}
