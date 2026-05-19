package middleware

import (
	"fmt"
	"net/http"
	"time"

	"github.com/hemang1404/goedge/internal/metrics"
	"github.com/hemang1404/goedge/internal/proxy"
)

// Metrics returns middleware that records Prometheus metrics for every request.
//
// Metrics collected:
//   - goedge_requests_total: Counter incremented on every request (labels: method, status)
//   - goedge_request_duration_seconds: Histogram of request latency (labels: method)
//
// Why histograms over summaries?
//   - Histograms are aggregatable across instances (summaries are not)
//   - You can compute percentiles server-side in PromQL
//   - Histograms work correctly with Prometheus federation
//   - Trade-off: more time series per metric (one per bucket)
func Metrics() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			// Wrap response writer to capture status code
			rc := newResponseCapture(w)

			next.ServeHTTP(rc, r)

			duration := time.Since(start).Seconds()

			// Record request count with method and status labels
			metrics.RequestsTotal.WithLabelValues(
				r.Method,
				fmt.Sprintf("%d", rc.statusCode),
			).Inc()

			// Record request duration
			metrics.RequestDuration.WithLabelValues(r.Method).Observe(duration)

			// Record backend failure if one occurred
			if b := proxy.GetBackendFromContext(r.Context()); b != nil {
				if rc.statusCode >= 500 {
					metrics.BackendFailuresTotal.WithLabelValues(b.URL.String()).Inc()
				}
			}
		})
	}
}
