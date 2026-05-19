package middleware

import (
	"bytes"
	"net/http"
	"time"

	"github.com/hemang1404/goedge/internal/metrics"
	"github.com/rs/zerolog/log"
)

// retryResponseWriter captures the response so we can detect failures
// and retry with a fresh response writer. This is necessary because
// once headers are written to the real ResponseWriter, they can't be undone.
type retryResponseWriter struct {
	headers    http.Header
	body       bytes.Buffer
	statusCode int
	written    bool
}

func newRetryResponseWriter() *retryResponseWriter {
	return &retryResponseWriter{
		headers:    make(http.Header),
		statusCode: http.StatusOK,
	}
}

func (rw *retryResponseWriter) Header() http.Header {
	return rw.headers
}

func (rw *retryResponseWriter) WriteHeader(code int) {
	if !rw.written {
		rw.statusCode = code
		rw.written = true
	}
}

func (rw *retryResponseWriter) Write(b []byte) (int, error) {
	if !rw.written {
		rw.written = true
	}
	return rw.body.Write(b)
}

// isRetryable determines if a response indicates a backend failure
// that should trigger a retry.
func (rw *retryResponseWriter) isRetryable() bool {
	// Retry on server errors (5xx) which indicate backend problems.
	// Don't retry on client errors (4xx) since those won't succeed
	// on a different backend.
	return rw.statusCode >= 500
}

// writeTo copies the captured response to the real ResponseWriter.
func (rw *retryResponseWriter) writeTo(w http.ResponseWriter) {
	for key, values := range rw.headers {
		for _, v := range values {
			w.Header().Add(key, v)
		}
	}
	w.WriteHeader(rw.statusCode)
	w.Write(rw.body.Bytes()) //nolint:errcheck
}

// Retry returns middleware that retries failed requests on different backends.
//
// How it works:
//  1. Captures the response in a buffer (retryResponseWriter)
//  2. If the response is a 5xx error, discards it and retries
//  3. On retry, the proxy handler selects a different backend via the
//     load balancer strategy (round-robin naturally advances, least-conn
//     picks a different backend since the failed one has high failures)
//  4. After max attempts, returns the last failure response
//
// Why buffer the response?
//   - Once headers are written to the client, they can't be changed
//   - We need to inspect the status code before committing the response
//   - The buffer is small (error responses are typically <1KB)
//
// Trade-off: Buffering means we can't stream responses during retries.
// For GoEdge's use case (API proxying), this is acceptable.
// A streaming proxy (video/websocket) would need a different approach.
func Retry(maxAttempts int, delay time.Duration) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var lastResponse *retryResponseWriter

			for attempt := 0; attempt < maxAttempts; attempt++ {
				// Check if the request context is already cancelled
				if r.Context().Err() != nil {
					http.Error(w, "request cancelled", http.StatusGatewayTimeout)
					return
				}

				// Capture the response
				captured := newRetryResponseWriter()
				next.ServeHTTP(captured, r)

				lastResponse = captured

				// If the response is successful, write it immediately
				if !captured.isRetryable() {
					captured.writeTo(w)
					return
				}

				// Log the retry attempt
				log.Warn().
					Int("attempt", attempt+1).
					Int("max_attempts", maxAttempts).
					Int("status", captured.statusCode).
					Str("path", r.URL.Path).
					Msg("retrying request")

				// Record retry metric
				metrics.RetriesTotal.Inc()

				// Wait before retrying (except on the last attempt)
				if attempt < maxAttempts-1 {
					time.Sleep(delay)
				}
			}

			// All attempts exhausted — return the last response
			if lastResponse != nil {
				lastResponse.writeTo(w)
			}
		})
	}
}
