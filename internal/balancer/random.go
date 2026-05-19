package balancer

import (
	"math/rand"

	"github.com/hemang1404/goedge/internal/backend"
)

// Random implements a random backend selection strategy.
//
// How it works:
//   - Uses Go's math/rand to pick a random index
//   - Uniform distribution across all alive backends
//
// When to use this:
//   - When backends are stateless and equivalent
//   - When you want to avoid the sequential patterns of round-robin
//     (which can cause correlated load spikes in some architectures)
//   - For testing and chaos engineering scenarios
//
// Note: math/rand is safe for concurrent use since Go 1.21+
// (the global source uses a locked random source).
type Random struct{}

// NewRandom creates a new Random strategy.
func NewRandom() *Random {
	return &Random{}
}

// Next returns a randomly selected backend.
func (r *Random) Next(backends []*backend.Backend) *backend.Backend {
	n := len(backends)
	if n == 0 {
		return nil
	}

	return backends[rand.Intn(n)]
}
