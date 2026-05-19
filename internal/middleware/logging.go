package middleware

import (
	"net/http"
	"time"

	"github.com/hemang1404/goedge/internal/proxy"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// responseCapture wraps http.ResponseWriter to capture the status code.
// Go's http.ResponseWriter doesn't expose the status code after WriteHeader,
// so we need this wrapper for logging and metrics.
type responseCapture struct {
	http.ResponseWriter
	statusCode int
	written    bool
}

func newResponseCapture(w http.ResponseWriter) *responseCapture {
	return &responseCapture{
		ResponseWriter: w,
		statusCode:     http.StatusOK, // Default if WriteHeader is never called
	}
}

func (rc *responseCapture) WriteHeader(code int) {
	if !rc.written {
		rc.statusCode = code
		rc.written = true
	}
	rc.ResponseWriter.WriteHeader(code)
}

func (rc *responseCapture) Write(b []byte) (int, error) {
	if !rc.written {
		rc.written = true
	}
	return rc.ResponseWriter.Write(b)
}

// Logging returns middleware that logs every request with structured fields.
//
// Log fields:
//   - method: HTTP method (GET, POST, etc.)
//   - path: Request URL path
//   - remote_addr: Client IP address
//   - status: HTTP response status code
//   - latency_ms: Request duration in milliseconds
//   - upstream: Selected backend URL
//
// Why structured logging?
//   - Machine-parseable (JSON) for log aggregation (ELK, Loki, Datadog)
//   - Queryable fields instead of regex-based parsing
//   - Consistent format across all log entries
//   - Production systems process millions of log lines — structure is essential
func Logging(level zerolog.Level) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			// Wrap the response writer to capture status code
			rc := newResponseCapture(w)

			// Process the request
			next.ServeHTTP(rc, r)

			// Calculate latency
			latency := time.Since(start)

			// Build the log event
			event := log.WithLevel(level).
				Str("method", r.Method).
				Str("path", r.URL.Path).
				Str("remote_addr", r.RemoteAddr).
				Int("status", rc.statusCode).
				Dur("latency", latency).
				Float64("latency_ms", float64(latency.Milliseconds()))

			// Add upstream backend if available
			if b := proxy.GetBackendFromContext(r.Context()); b != nil {
				event = event.Str("upstream", b.URL.String())
			}

			event.Msg("request completed")
		})
	}
}
