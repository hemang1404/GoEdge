// Package metrics defines Prometheus metric collectors for GoEdge.
//
// All metrics follow Prometheus naming conventions:
//   - Counter: monotonically increasing (total requests, total failures)
//   - Histogram: distribution of values (request latency)
//   - Gauge: point-in-time value (alive backends)
//
// Metric names use the "goedge_" prefix to avoid collisions.
// Labels provide dimensionality (method, path, backend).
//
// IMPORTANT: We define metrics here but collect them in middleware.
// This separation ensures metrics definitions are centralized and
// can be imported by any package without circular dependencies.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// RequestsTotal counts all HTTP requests processed by GoEdge.
	// Labels: method (GET, POST, etc.), status (200, 502, etc.)
	RequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "goedge_requests_total",
		Help: "Total number of HTTP requests processed.",
	}, []string{"method", "status"})

	// RequestDuration tracks the latency distribution of requests.
	// Uses default buckets: .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10
	// Labels: method
	RequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "goedge_request_duration_seconds",
		Help:    "Histogram of request latencies in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"method"})

	// BackendFailuresTotal counts proxy errors per backend.
	// Used to identify unhealthy backends and trigger alerts.
	BackendFailuresTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "goedge_backend_failures_total",
		Help: "Total number of backend failures.",
	}, []string{"backend"})

	// RetriesTotal counts retry attempts.
	// A high retry rate indicates backend instability.
	RetriesTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "goedge_retries_total",
		Help: "Total number of retry attempts.",
	})

	// BackendsAlive tracks the number of healthy backends.
	// This is a gauge (can go up and down) unlike counters.
	BackendsAlive = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "goedge_backends_alive",
		Help: "Number of currently healthy backends.",
	})
)
