package middleware

import (
	"context"
	"net/http"
	"time"
)

// Timeout returns middleware that enforces a maximum request duration.
//
// How it works:
//   - Wraps the request context with context.WithTimeout
//   - If the timeout expires before the backend responds, returns 504
//   - The context cancellation propagates to the backend connection,
//     which closes the upstream request (preventing resource leaks)
//
// Why context-based timeouts?
//   - Go's context.Context is the standard mechanism for deadline propagation
//   - net/http respects context cancellation in its Transport
//   - All goroutines spawned from the request can check ctx.Done()
//   - This is more reliable than http.TimeoutHandler because it cancels
//     the upstream connection, not just the response to the client
//
// Important: This timeout covers the ENTIRE request including all retries.
// That's why Timeout wraps Retry in the middleware chain.
func Timeout(duration time.Duration) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), duration)
			defer cancel()

			r = r.WithContext(ctx)

			// Channel to signal when the handler completes
			done := make(chan struct{})

			go func() {
				next.ServeHTTP(w, r)
				close(done)
			}()

			select {
			case <-done:
				// Handler completed normally
				return
			case <-ctx.Done():
				// Timeout exceeded — return 504 Gateway Timeout
				// The upstream request is cancelled via context propagation
				http.Error(w, "gateway timeout", http.StatusGatewayTimeout)
				return
			}
		})
	}
}
