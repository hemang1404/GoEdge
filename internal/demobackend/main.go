// Demo backend service for testing GoEdge.
//
// This server simulates realistic backend behavior including:
//   - Normal responses (for basic proxy testing)
//   - Health endpoint (for health checker testing)
//   - Slow responses (for timeout testing)
//   - Failures (for retry testing)
//   - Flaky responses (for intermittent failure testing)
//
// In production, you'd replace this with your actual backend services.
// This exists purely for development and demonstration purposes.
package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func main() {
	// Get service name and port from environment
	serviceName := os.Getenv("SERVICE_NAME")
	if serviceName == "" {
		serviceName = "demo-backend"
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8081"
	}

	// Configure logging
	zerolog.SetGlobalLevel(zerolog.InfoLevel)
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})

	mux := http.NewServeMux()

	// Normal endpoint — returns service info
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		log.Info().
			Str("service", serviceName).
			Str("path", r.URL.Path).
			Str("method", r.Method).
			Msg("request received")

		response := map[string]interface{}{
			"service":   serviceName,
			"status":    "ok",
			"timestamp": time.Now().UTC().Format(time.RFC3339),
			"path":      r.URL.Path,
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	})

	// Health endpoint — always returns 200
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{
			"status":  "healthy",
			"service": serviceName,
		})
	})

	// Slow endpoint — simulates a slow backend (3-5 seconds delay)
	// Use this to test timeout middleware behavior
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		delay := time.Duration(3+rand.Intn(3)) * time.Second

		log.Warn().
			Str("service", serviceName).
			Dur("delay", delay).
			Msg("simulating slow response")

		time.Sleep(delay)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"service": serviceName,
			"status":  "slow_response",
			"delay":   delay.String(),
		})
	})

	// Fail endpoint — always returns 500 Internal Server Error
	// Use this to test retry middleware behavior
	mux.HandleFunc("/fail", func(w http.ResponseWriter, r *http.Request) {
		log.Error().
			Str("service", serviceName).
			Msg("simulating failure")

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"service": serviceName,
			"status":  "error",
			"message": "simulated backend failure",
		})
	})

	// Flaky endpoint — 50% chance of failure
	// Use this to test intermittent failure handling
	mux.HandleFunc("/flaky", func(w http.ResponseWriter, r *http.Request) {
		if rand.Float64() < 0.5 {
			log.Warn().
				Str("service", serviceName).
				Msg("flaky endpoint: returning error")

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"service": serviceName,
				"status":  "error",
				"message": "random failure (flaky endpoint)",
			})
			return
		}

		log.Info().
			Str("service", serviceName).
			Msg("flaky endpoint: returning success")

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"service": serviceName,
			"status":  "ok",
			"message": "flaky endpoint succeeded",
		})
	})

	addr := fmt.Sprintf(":%s", port)
	log.Info().
		Str("service", serviceName).
		Str("addr", addr).
		Msg("demo backend started")

	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal().Err(err).Msg("server failed")
	}
}
