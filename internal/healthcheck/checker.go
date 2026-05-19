// Package healthcheck implements periodic backend health probing.
//
// How health checking works in production proxies:
//   - A background goroutine runs on a timer (e.g., every 10 seconds)
//   - For each backend, it sends an HTTP GET to a health endpoint
//   - If the response is 200 OK, the backend is marked alive
//   - If the request fails or times out, the backend is marked dead
//   - The proxy only routes traffic to alive backends
//
// This pattern is called "active health checking" (vs. passive, which
// infers health from request failures). Active checks catch problems
// before users are affected.
//
// Concurrency design:
//   - One goroutine owns the ticker loop
//   - Each health check iteration spawns N goroutines (one per backend)
//   - sync.WaitGroup ensures all checks complete before the next tick
//   - The checker respects context cancellation for graceful shutdown
package healthcheck

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/hemang1404/goedge/internal/backend"
	"github.com/hemang1404/goedge/internal/metrics"
	"github.com/rs/zerolog/log"
)

// Checker performs periodic health checks on backends.
type Checker struct {
	pool     *backend.Pool
	interval time.Duration
	timeout  time.Duration
	path     string
	client   *http.Client
}

// NewChecker creates a health checker with the given configuration.
func NewChecker(pool *backend.Pool, interval, timeout time.Duration, path string) *Checker {
	return &Checker{
		pool:     pool,
		interval: interval,
		timeout:  timeout,
		path:     path,
		client: &http.Client{
			Timeout: timeout,
		},
	}
}

// Start begins the health checking loop in a background goroutine.
// It runs until the context is cancelled (graceful shutdown).
//
// The goroutine lifecycle is:
//  1. Perform an initial check immediately (don't wait for the first tick)
//  2. Start ticker with configured interval
//  3. On each tick, check all backends concurrently
//  4. On context cancellation, stop the ticker and return
func (c *Checker) Start(ctx context.Context) {
	// Initial check — verify backends before accepting traffic
	c.checkAll()

	go func() {
		ticker := time.NewTicker(c.interval)
		defer ticker.Stop()

		log.Info().
			Dur("interval", c.interval).
			Dur("timeout", c.timeout).
			Str("path", c.path).
			Msg("health checker started")

		for {
			select {
			case <-ctx.Done():
				log.Info().Msg("health checker stopped")
				return
			case <-ticker.C:
				c.checkAll()
			}
		}
	}()
}

// checkAll probes every backend concurrently and updates their status.
// Uses sync.WaitGroup to wait for all checks to complete before returning.
func (c *Checker) checkAll() {
	backends := c.pool.GetBackends()

	var wg sync.WaitGroup
	for _, b := range backends {
		wg.Add(1)
		go func(b *backend.Backend) {
			defer wg.Done()
			c.checkBackend(b)
		}(b)
	}
	wg.Wait()

	// Update the alive backends gauge after all checks complete
	metrics.BackendsAlive.Set(float64(c.pool.AliveCount()))
}

// checkBackend sends an HTTP GET to the backend's health endpoint
// and updates its alive status based on the response.
func (c *Checker) checkBackend(b *backend.Backend) {
	healthURL := fmt.Sprintf("%s%s", b.URL.String(), c.path)

	resp, err := c.client.Get(healthURL)
	if err != nil {
		// Network error, DNS failure, timeout, etc.
		log.Warn().
			Str("backend", b.URL.String()).
			Err(err).
			Msg("health check failed")

		c.pool.MarkBackendStatus(b.URL, false)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		if !b.IsAlive() {
			// Backend recovered — log this important event
			log.Info().
				Str("backend", b.URL.String()).
				Msg("backend recovered")
		}
		c.pool.MarkBackendStatus(b.URL, true)
	} else {
		log.Warn().
			Str("backend", b.URL.String()).
			Int("status", resp.StatusCode).
			Msg("health check returned non-200")

		c.pool.MarkBackendStatus(b.URL, false)
	}
}
