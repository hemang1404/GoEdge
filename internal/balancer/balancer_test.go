package balancer

import (
	"fmt"
	"testing"

	"github.com/hemang1404/goedge/internal/backend"
)

// createTestBackends is a helper that creates n test backends with sequential ports.
func createTestBackends(t *testing.T, n int, alive bool) []*backend.Backend {
	t.Helper()
	backends := make([]*backend.Backend, n)
	for i := 0; i < n; i++ {
		b, err := backend.NewBackend(fmt.Sprintf("http://backend%d:%d", i+1, 8081+i))
		if err != nil {
			t.Fatalf("failed to create test backend: %v", err)
		}
		b.SetAlive(alive)
		backends[i] = b
	}
	return backends
}

// TestRoundRobin_CyclesCorrectly verifies that round-robin visits each backend in order.
func TestRoundRobin_CyclesCorrectly(t *testing.T) {
	backends := createTestBackends(t, 3, true)
	rr := NewRoundRobin()

	// Track which backends we hit over 2 full cycles
	expected := []string{
		"http://backend2:8082", // idx 1 (counter starts at 0, first Add(1) = 1, 1%3=1)
		"http://backend3:8083", // idx 2
		"http://backend1:8081", // idx 0
		"http://backend2:8082", // idx 1
		"http://backend3:8083", // idx 2
		"http://backend1:8081", // idx 0
	}

	for i, want := range expected {
		got := rr.Next(backends)
		if got == nil {
			t.Fatalf("iteration %d: expected backend, got nil", i)
		}
		if got.URL.String() != want {
			t.Errorf("iteration %d: expected %s, got %s", i, want, got.URL.String())
		}
	}
}

// TestLeastConnections_SelectsLowest verifies least-connections picks the backend
// with the fewest active connections.
func TestLeastConnections_SelectsLowest(t *testing.T) {
	backends := createTestBackends(t, 3, true)

	// Simulate connection distribution:
	// backend1: 5 connections
	// backend2: 2 connections (should be selected)
	// backend3: 8 connections
	for i := 0; i < 5; i++ {
		backends[0].IncrConnections()
	}
	for i := 0; i < 2; i++ {
		backends[1].IncrConnections()
	}
	for i := 0; i < 8; i++ {
		backends[2].IncrConnections()
	}

	lc := NewLeastConnections()
	selected := lc.Next(backends)

	if selected == nil {
		t.Fatal("expected a backend, got nil")
	}
	if selected.URL.String() != "http://backend2:8082" {
		t.Errorf("expected backend2 (least connections), got %s", selected.URL.String())
	}
}

// TestStrategies_EmptyBackends verifies all strategies handle empty slices gracefully.
func TestStrategies_EmptyBackends(t *testing.T) {
	strategies := []struct {
		name     string
		strategy Strategy
	}{
		{"RoundRobin", NewRoundRobin()},
		{"LeastConnections", NewLeastConnections()},
		{"Random", NewRandom()},
	}

	for _, s := range strategies {
		t.Run(s.name, func(t *testing.T) {
			result := s.strategy.Next([]*backend.Backend{})
			if result != nil {
				t.Errorf("expected nil for empty backends, got %v", result.URL)
			}
		})
	}
}

// TestStrategies_SingleBackend verifies all strategies correctly handle a single backend.
func TestStrategies_SingleBackend(t *testing.T) {
	strategies := []struct {
		name     string
		strategy Strategy
	}{
		{"RoundRobin", NewRoundRobin()},
		{"LeastConnections", NewLeastConnections()},
		{"Random", NewRandom()},
	}

	for _, s := range strategies {
		t.Run(s.name, func(t *testing.T) {
			backends := createTestBackends(t, 1, true)
			for i := 0; i < 10; i++ {
				result := s.strategy.Next(backends)
				if result == nil {
					t.Fatal("expected a backend, got nil")
				}
				if result.URL.String() != "http://backend1:8081" {
					t.Errorf("expected backend1, got %s", result.URL.String())
				}
			}
		})
	}
}

// TestNewStrategy_Factory verifies the factory function creates correct strategies.
func TestNewStrategy_Factory(t *testing.T) {
	tests := []struct {
		name    string
		wantErr bool
	}{
		{"round_robin", false},
		{"least_connections", false},
		{"random", false},
		{"invalid", true},
		{"", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := NewStrategy(tt.name)
			if tt.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				if s != nil {
					t.Error("expected nil strategy on error")
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				if s == nil {
					t.Error("expected strategy, got nil")
				}
			}
		})
	}
}

// TestRandom_ReturnsValidBackend verifies random always returns a backend from the pool.
func TestRandom_ReturnsValidBackend(t *testing.T) {
	backends := createTestBackends(t, 5, true)
	r := NewRandom()

	urls := make(map[string]bool)
	for _, b := range backends {
		urls[b.URL.String()] = true
	}

	// Run many iterations to increase confidence
	for i := 0; i < 100; i++ {
		selected := r.Next(backends)
		if selected == nil {
			t.Fatal("expected a backend, got nil")
		}
		if !urls[selected.URL.String()] {
			t.Errorf("selected unknown backend: %s", selected.URL.String())
		}
	}
}

// TestLeastConnections_TiesSelectFirst verifies that when connections are equal,
// the first backend is selected (stable ordering).
func TestLeastConnections_TiesSelectFirst(t *testing.T) {
	backends := createTestBackends(t, 3, true)
	// All have 0 connections — should pick the first one
	lc := NewLeastConnections()
	selected := lc.Next(backends)
	if selected == nil {
		t.Fatal("expected a backend, got nil")
	}
	if selected.URL.String() != backends[0].URL.String() {
		t.Errorf("expected first backend on tie, got %s", selected.URL.String())
	}
}
