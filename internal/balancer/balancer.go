// Package balancer implements pluggable load balancing strategies.
//
// The Strategy interface decouples backend selection from the rest of the system.
// This means we can:
//   - Add new strategies (IP hash, weighted round-robin) without touching proxy code
//   - Test strategies in isolation with mock backends
//   - Swap strategies at runtime via configuration
//
// All strategies receive a slice of alive backends and must handle edge cases:
//   - Empty slice → return nil
//   - Single backend → always return it
//   - All backends equal → fair distribution
package balancer

import (
	"fmt"

	"github.com/hemang1404/goedge/internal/backend"
)

// Strategy defines the interface for load balancing algorithms.
// Implementations must be safe for concurrent use.
type Strategy interface {
	// Next selects the next backend from the given slice of alive backends.
	// Returns nil if no backends are available.
	Next(backends []*backend.Backend) *backend.Backend
}

// NewStrategy creates a Strategy based on the given name.
// This is a factory function that maps config strings to concrete implementations.
func NewStrategy(name string) (Strategy, error) {
	switch name {
	case "round_robin":
		return NewRoundRobin(), nil
	case "least_connections":
		return NewLeastConnections(), nil
	case "random":
		return NewRandom(), nil
	default:
		return nil, fmt.Errorf("unknown load balancing strategy: %q", name)
	}
}
