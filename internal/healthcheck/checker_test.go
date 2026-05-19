package healthcheck

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/hemang1404/goedge/internal/backend"
)

// TestChecker_HealthyBackendStaysAlive verifies that a backend responding
// with 200 OK remains in the alive state.
func TestChecker_HealthyBackendStaysAlive(t *testing.T) {
	// Create a test HTTP server that always returns 200
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	b, err := backend.NewBackend(ts.URL)
	if err != nil {
		t.Fatalf("failed to create backend: %v", err)
	}

	pool := backend.NewPool([]*backend.Backend{b})
	checker := NewChecker(pool, 100*time.Millisecond, 2*time.Second, "/health")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	checker.Start(ctx)

	// Wait for at least one health check cycle
	time.Sleep(200 * time.Millisecond)

	alive := pool.GetAliveBackends()
	if len(alive) != 1 {
		t.Errorf("expected 1 alive backend, got %d", len(alive))
	}
}

// TestChecker_UnhealthyBackendMarkedDead verifies that a backend returning
// non-200 responses is marked as dead.
func TestChecker_UnhealthyBackendMarkedDead(t *testing.T) {
	// Create a test server that always returns 500
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer ts.Close()

	b, err := backend.NewBackend(ts.URL)
	if err != nil {
		t.Fatalf("failed to create backend: %v", err)
	}

	pool := backend.NewPool([]*backend.Backend{b})
	checker := NewChecker(pool, 100*time.Millisecond, 2*time.Second, "/health")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	checker.Start(ctx)

	// Wait for health check to run
	time.Sleep(200 * time.Millisecond)

	alive := pool.GetAliveBackends()
	if len(alive) != 0 {
		t.Errorf("expected 0 alive backends, got %d", len(alive))
	}
}

// TestChecker_BackendRecovery verifies that a backend is restored to alive
// after it starts responding with 200 again.
func TestChecker_BackendRecovery(t *testing.T) {
	healthy := false

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if healthy {
			w.WriteHeader(http.StatusOK)
		} else {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer ts.Close()

	b, err := backend.NewBackend(ts.URL)
	if err != nil {
		t.Fatalf("failed to create backend: %v", err)
	}

	pool := backend.NewPool([]*backend.Backend{b})
	checker := NewChecker(pool, 100*time.Millisecond, 2*time.Second, "/health")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	checker.Start(ctx)

	// Wait for initial unhealthy check
	time.Sleep(200 * time.Millisecond)

	alive := pool.GetAliveBackends()
	if len(alive) != 0 {
		t.Errorf("expected 0 alive backends initially, got %d", len(alive))
	}

	// Make the backend healthy
	healthy = true

	// Wait for recovery check
	time.Sleep(200 * time.Millisecond)

	alive = pool.GetAliveBackends()
	if len(alive) != 1 {
		t.Errorf("expected 1 alive backend after recovery, got %d", len(alive))
	}
}

// TestChecker_UnreachableBackend verifies that a backend with a bad URL
// is marked as dead.
func TestChecker_UnreachableBackend(t *testing.T) {
	b, err := backend.NewBackend("http://localhost:1") // port 1 — should fail
	if err != nil {
		t.Fatalf("failed to create backend: %v", err)
	}

	pool := backend.NewPool([]*backend.Backend{b})
	checker := NewChecker(pool, 100*time.Millisecond, 1*time.Second, "/health")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	checker.Start(ctx)

	time.Sleep(300 * time.Millisecond)

	alive := pool.GetAliveBackends()
	if len(alive) != 0 {
		t.Errorf("expected 0 alive backends for unreachable host, got %d", len(alive))
	}
}

// TestChecker_StopsOnContextCancel verifies that the checker goroutine
// stops when the context is cancelled.
func TestChecker_StopsOnContextCancel(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	b, err := backend.NewBackend(ts.URL)
	if err != nil {
		t.Fatalf("failed to create backend: %v", err)
	}

	pool := backend.NewPool([]*backend.Backend{b})
	checker := NewChecker(pool, 50*time.Millisecond, 2*time.Second, "/health")

	ctx, cancel := context.WithCancel(context.Background())
	checker.Start(ctx)

	// Let it run briefly
	time.Sleep(100 * time.Millisecond)

	// Cancel should stop the goroutine cleanly
	cancel()

	// If the goroutine doesn't stop, the test will pass but the race detector
	// would catch any issues. The main verification here is no panic/deadlock.
	time.Sleep(100 * time.Millisecond)
}
