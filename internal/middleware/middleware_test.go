package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestChain_OrderingCorrect verifies that middleware is applied in the correct order.
// The first middleware in the list should be the outermost wrapper.
func TestChain_OrderingCorrect(t *testing.T) {
	var order []string

	mw1 := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			order = append(order, "mw1_before")
			next.ServeHTTP(w, r)
			order = append(order, "mw1_after")
		})
	}

	mw2 := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			order = append(order, "mw2_before")
			next.ServeHTTP(w, r)
			order = append(order, "mw2_after")
		})
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		order = append(order, "handler")
		w.WriteHeader(http.StatusOK)
	})

	chain := Chain(handler, mw1, mw2)

	req := httptest.NewRequest("GET", "/test", nil)
	rec := httptest.NewRecorder()
	chain.ServeHTTP(rec, req)

	expected := []string{
		"mw1_before", "mw2_before", "handler", "mw2_after", "mw1_after",
	}

	if len(order) != len(expected) {
		t.Fatalf("expected %d calls, got %d: %v", len(expected), len(order), order)
	}

	for i, v := range expected {
		if order[i] != v {
			t.Errorf("position %d: expected %q, got %q", i, v, order[i])
		}
	}
}

// TestResponseCapture_CapturesStatusCode verifies that the response capture
// wrapper correctly records the status code.
func TestResponseCapture_CapturesStatusCode(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
	}{
		{"OK", http.StatusOK},
		{"NotFound", http.StatusNotFound},
		{"InternalServerError", http.StatusInternalServerError},
		{"BadGateway", http.StatusBadGateway},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			rc := newResponseCapture(rec)

			rc.WriteHeader(tt.statusCode)

			if rc.statusCode != tt.statusCode {
				t.Errorf("expected status %d, got %d", tt.statusCode, rc.statusCode)
			}
		})
	}
}

// TestTimeout_RequestCompletes verifies that requests completing within
// the timeout deadline are passed through normally.
func TestTimeout_RequestCompletes(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok")) //nolint:errcheck
	})

	mw := Timeout(5 * time.Second)(handler)

	req := httptest.NewRequest("GET", "/test", nil)
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
}

// TestRetryResponseWriter_IsRetryable verifies retry detection logic.
func TestRetryResponseWriter_IsRetryable(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		retryable  bool
	}{
		{"200 OK", http.StatusOK, false},
		{"201 Created", http.StatusCreated, false},
		{"400 Bad Request", http.StatusBadRequest, false},
		{"404 Not Found", http.StatusNotFound, false},
		{"500 Internal Server Error", http.StatusInternalServerError, true},
		{"502 Bad Gateway", http.StatusBadGateway, true},
		{"503 Service Unavailable", http.StatusServiceUnavailable, true},
		{"504 Gateway Timeout", http.StatusGatewayTimeout, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rw := newRetryResponseWriter()
			rw.WriteHeader(tt.statusCode)

			if rw.isRetryable() != tt.retryable {
				t.Errorf("status %d: expected retryable=%v, got %v",
					tt.statusCode, tt.retryable, rw.isRetryable())
			}
		})
	}
}

// TestRetry_SucceedsAfterFailure verifies that retry middleware retries
// failed requests and eventually succeeds.
func TestRetry_SucceedsAfterFailure(t *testing.T) {
	attempts := 0

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte("error")) //nolint:errcheck
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("success")) //nolint:errcheck
	})

	mw := Retry(3, 10*time.Millisecond)(handler)

	req := httptest.NewRequest("GET", "/test", nil)
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 after retries, got %d", rec.Code)
	}

	if attempts != 3 {
		t.Errorf("expected 3 attempts, got %d", attempts)
	}
}

// TestRetry_ExhaustsAttempts verifies that after all retries are exhausted,
// the last failure response is returned.
func TestRetry_ExhaustsAttempts(t *testing.T) {
	attempts := 0

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusBadGateway)
		w.Write([]byte("backend down")) //nolint:errcheck
	})

	mw := Retry(3, 10*time.Millisecond)(handler)

	req := httptest.NewRequest("GET", "/test", nil)
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Errorf("expected 502 after exhausted retries, got %d", rec.Code)
	}

	if attempts != 3 {
		t.Errorf("expected 3 attempts, got %d", attempts)
	}
}

// TestRetry_NoRetryOnClientError verifies that 4xx errors are not retried.
func TestRetry_NoRetryOnClientError(t *testing.T) {
	attempts := 0

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte("not found")) //nolint:errcheck
	})

	mw := Retry(3, 10*time.Millisecond)(handler)

	req := httptest.NewRequest("GET", "/test", nil)
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", rec.Code)
	}

	if attempts != 1 {
		t.Errorf("expected 1 attempt (no retry on 4xx), got %d", attempts)
	}
}
