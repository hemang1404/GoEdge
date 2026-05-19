// Package server wires together all GoEdge components and manages
// the HTTP server lifecycle including graceful shutdown.
//
// Graceful shutdown is critical in production:
//   - Kubernetes sends SIGTERM before killing a pod
//   - Load balancers need time to drain connections
//   - In-flight requests should complete, not be dropped
//
// Go's http.Server.Shutdown() handles this by:
//  1. Closing the listener (no new connections)
//  2. Waiting for in-flight requests to complete
//  3. Returning after all requests finish or the context deadline expires
package server

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hemang1404/goedge/internal/backend"
	"github.com/hemang1404/goedge/internal/balancer"
	"github.com/hemang1404/goedge/internal/config"
	"github.com/hemang1404/goedge/internal/healthcheck"
	"github.com/hemang1404/goedge/internal/middleware"
	"github.com/hemang1404/goedge/internal/proxy"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// Server is the main GoEdge application server.
type Server struct {
	cfg        *config.Config
	httpServer *http.Server
	pool       *backend.Pool
	cancel     context.CancelFunc
}

// New creates and configures a Server from the provided config.
// This is the main wiring point where all components are assembled.
func New(cfg *config.Config) (*Server, error) {
	// Configure logging
	configureLogging(cfg.Logging)

	// Build the backend pool
	pool, err := buildBackendPool(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to build backend pool: %w", err)
	}

	log.Info().
		Int("backends", pool.Len()).
		Msg("backend pool initialized")

	// Create load balancer strategy
	strategy, err := balancer.NewStrategy(cfg.LoadBalancer.Strategy)
	if err != nil {
		return nil, fmt.Errorf("failed to create load balancer: %w", err)
	}

	log.Info().
		Str("strategy", cfg.LoadBalancer.Strategy).
		Msg("load balancer strategy configured")

	// Build the proxy handler
	proxyHandler := proxy.NewHandler(pool, strategy)

	// Build the middleware chain
	// Order matters — outermost first:
	// Logging → Metrics → Timeout → Retry → Proxy
	handler := middleware.Chain(
		proxyHandler,
		middleware.Logging(zerolog.InfoLevel),
		middleware.Metrics(),
		middleware.Timeout(cfg.Server.WriteTimeout),
		middleware.Retry(cfg.Retry.MaxAttempts, cfg.Retry.Delay),
	)

	// Create the HTTP mux
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler()) // Prometheus metrics endpoint
	mux.Handle("/", handler)                   // All other requests go through the proxy

	// Configure the HTTP server with production timeouts
	httpServer := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:      mux,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	return &Server{
		cfg:        cfg,
		httpServer: httpServer,
		pool:       pool,
	}, nil
}

// Start begins serving HTTP traffic and blocks until shutdown.
//
// Lifecycle:
//  1. Set up signal handling (SIGINT, SIGTERM)
//  2. Start health checker in background goroutine
//  3. Start HTTP server
//  4. Wait for shutdown signal
//  5. Gracefully drain connections
func (s *Server) Start() error {
	// Create a context that cancels on SIGINT or SIGTERM.
	// This propagates to all background goroutines (health checker, etc.)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	s.cancel = cancel

	// Start health checker if enabled
	if s.cfg.HealthCheck.Enabled {
		checker := healthcheck.NewChecker(
			s.pool,
			s.cfg.HealthCheck.Interval,
			s.cfg.HealthCheck.Timeout,
			s.cfg.HealthCheck.Path,
		)
		checker.Start(ctx)
	}

	// Start HTTP server in a goroutine
	errCh := make(chan error, 1)
	go func() {
		log.Info().
			Int("port", s.cfg.Server.Port).
			Msg("GoEdge proxy server started")

		if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	// Wait for shutdown signal or server error
	select {
	case err := <-errCh:
		return fmt.Errorf("server error: %w", err)
	case <-ctx.Done():
		log.Info().Msg("shutdown signal received, draining connections...")
	}

	// Graceful shutdown with a 30-second deadline
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	if err := s.httpServer.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown failed: %w", err)
	}

	log.Info().Msg("server stopped gracefully")
	return nil
}

// buildBackendPool creates a BackendPool from the config's backend URLs.
func buildBackendPool(cfg *config.Config) (*backend.Pool, error) {
	backends := make([]*backend.Backend, 0, len(cfg.Backends))

	for _, bc := range cfg.Backends {
		b, err := backend.NewBackend(bc.URL)
		if err != nil {
			return nil, fmt.Errorf("invalid backend URL %q: %w", bc.URL, err)
		}
		backends = append(backends, b)
		log.Debug().
			Str("url", bc.URL).
			Msg("registered backend")
	}

	return backend.NewPool(backends), nil
}

// configureLogging sets up zerolog based on the configuration.
func configureLogging(cfg config.LoggingConfig) {
	// Set log level
	switch cfg.Level {
	case "debug":
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	case "info":
		zerolog.SetGlobalLevel(zerolog.InfoLevel)
	case "warn":
		zerolog.SetGlobalLevel(zerolog.WarnLevel)
	case "error":
		zerolog.SetGlobalLevel(zerolog.ErrorLevel)
	default:
		zerolog.SetGlobalLevel(zerolog.InfoLevel)
	}

	// Set output format
	if cfg.Format == "console" {
		log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
	}
	// JSON is the default zerolog output format — no configuration needed
}
