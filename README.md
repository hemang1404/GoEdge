<p align="center">
  <h1 align="center">⚡ GoEdge</h1>
  <p align="center">
    <strong>A production-style reverse proxy and load balancer written in Go</strong>
  </p>
  <p align="center">
    <a href="#features">Features</a> •
    <a href="#architecture">Architecture</a> •
    <a href="#quick-start">Quick Start</a> •
    <a href="#configuration">Configuration</a> •
    <a href="#metrics">Metrics</a> •
    <a href="#testing">Testing</a>
  </p>
</p>

---

GoEdge is a lightweight, production-grade reverse proxy and load balancer that demonstrates systems programming concepts, networking fundamentals, and Go concurrency patterns. It's designed as professional infrastructure tooling — not a toy tutorial project.

Inspired by the architecture of **Traefik**, **Envoy**, **NGINX**, and **HAProxy**, GoEdge implements the core mechanics of modern reverse proxies with clean, idiomatic Go code.

## Features

| Feature | Description |
|---|---|
| 🔄 **Reverse Proxy** | HTTP request forwarding via `httputil.ReverseProxy` with header preservation |
| ⚖️ **Load Balancing** | Round Robin, Least Connections, and Random strategies |
| ❤️ **Health Checking** | Active background health probes with automatic failover and recovery |
| 🔁 **Retry Logic** | Configurable retry attempts with backoff on backend failures |
| ⏱️ **Timeouts** | Request, upstream, and idle timeout enforcement |
| 📊 **Prometheus Metrics** | Request counts, latency histograms, failure rates, backend health |
| 📝 **Structured Logging** | JSON-formatted logs with zerolog (method, path, latency, upstream, status) |
| 🧩 **Middleware Chain** | Composable middleware architecture (logging → metrics → timeout → retry) |
| 🐳 **Docker Compose** | Full containerized environment with proxy, backends, and Prometheus |
| 🛑 **Graceful Shutdown** | SIGINT/SIGTERM handling with connection draining |
| 🎯 **Failure Simulation** | Demo endpoints for testing slow, failing, and flaky backends |

## Architecture

### System Overview

```mermaid
graph TB
    Client["🌐 Client"] -->|HTTP Request| Proxy["GoEdge Proxy :8080"]

    subgraph "GoEdge Internals"
        Proxy --> MW1["Logging Middleware"]
        MW1 --> MW2["Metrics Middleware"]
        MW2 --> MW3["Timeout Middleware"]
        MW3 --> MW4["Retry Middleware"]
        MW4 --> LB["Load Balancer"]
        LB --> BE["Backend Pool"]
    end

    BE --> B1["Backend 1 :8081"]
    BE --> B2["Backend 2 :8082"]
    BE --> B3["Backend 3 :8083"]

    HC["Health Checker ⏰"] -.->|periodic goroutine| BE
    Metrics["Prometheus /metrics"] -.-> Proxy
```

### Request Flow

```mermaid
sequenceDiagram
    participant C as Client
    participant L as Logging MW
    participant M as Metrics MW
    participant T as Timeout MW
    participant R as Retry MW
    participant LB as Load Balancer
    participant B as Backend

    C->>L: HTTP Request
    L->>M: Wrap w/ log fields
    M->>T: Start latency timer
    T->>R: Apply context deadline
    R->>LB: Select backend
    LB->>B: Forward request
    alt Success
        B-->>LB: 200 OK
    else Backend fails
        B--xLB: 500/connection error
        LB-->>R: Error
        R->>LB: Retry (different backend)
        LB->>B: Forward request
        B-->>LB: 200 OK
    end
    LB-->>R: Response
    R-->>T: Response
    T-->>M: Record latency
    M-->>L: Record metrics
    L-->>C: Response
```

### Health Check Workflow

```mermaid
graph LR
    A["Ticker fires<br/>(every 10s)"] --> B["Spawn goroutine<br/>per backend"]
    B --> C{"GET /health<br/>returns 200?"}
    C -->|Yes| D["Mark Alive ✅"]
    C -->|No| E["Mark Dead ❌"]
    D --> F["Update Prometheus<br/>gauge"]
    E --> F
    F --> G["Wait for<br/>next tick"]
    G --> A
```

## Project Structure

```
goedge/
├── cmd/goedge/
│   └── main.go              # CLI entrypoint (Cobra)
├── internal/
│   ├── config/
│   │   └── config.go         # YAML config loading + validation
│   ├── backend/
│   │   ├── backend.go        # Backend struct + reverse proxy setup
│   │   └── pool.go           # Concurrency-safe backend pool
│   ├── balancer/
│   │   ├── balancer.go       # Strategy interface + factory
│   │   ├── roundrobin.go     # Atomic round-robin selection
│   │   ├── leastconn.go      # Least-connections selection
│   │   ├── random.go         # Random selection
│   │   └── balancer_test.go  # Strategy tests
│   ├── proxy/
│   │   └── proxy.go          # Core reverse proxy handler
│   ├── middleware/
│   │   ├── chain.go          # Middleware composition
│   │   ├── logging.go        # Structured logging
│   │   ├── metrics.go        # Prometheus instrumentation
│   │   ├── timeout.go        # Request timeout enforcement
│   │   ├── retry.go          # Retry with response buffering
│   │   └── middleware_test.go # Middleware tests
│   ├── healthcheck/
│   │   ├── checker.go        # Active health checking
│   │   └── checker_test.go   # Health check tests
│   ├── metrics/
│   │   └── prometheus.go     # Metric definitions
│   ├── server/
│   │   └── server.go         # Server wiring + graceful shutdown
│   └── demobackend/
│       └── main.go           # Demo backend with failure simulation
├── configs/
│   └── goedge.yaml           # Default configuration
├── deployments/
│   ├── Dockerfile            # Multi-stage build (GoEdge)
│   ├── Dockerfile.backend    # Multi-stage build (demo backend)
│   ├── docker-compose.yml    # Full stack orchestration
│   └── prometheus.yml        # Prometheus scrape config
├── go.mod
└── go.sum
```

## Quick Start

### Prerequisites

- Go 1.22+
- Docker & Docker Compose

### Run with Docker Compose (Recommended)

```bash
# Clone the repository
git clone https://github.com/hemang1404/goedge.git
cd goedge

# Start the full stack (proxy + 3 backends + Prometheus)
docker-compose -f deployments/docker-compose.yml up --build
```

### Run Locally

```bash
# Build
go build -o goedge ./cmd/goedge

# Run (with default config)
./goedge serve --config configs/goedge.yaml

# Or specify a custom config
./goedge serve --config /path/to/config.yaml
```

### Example Requests

```bash
# Normal proxy request (distributed across backends)
curl http://localhost:8080/

# Test slow backend (triggers timeout handling)
curl http://localhost:8080/slow

# Test failing backend (triggers retry logic)
curl http://localhost:8080/fail

# Test intermittent failures (50% failure rate)
curl http://localhost:8080/flaky

# View Prometheus metrics
curl http://localhost:8080/metrics

# Prometheus UI
open http://localhost:9090
```

### Test Failover

```bash
# Stop a backend and watch GoEdge route around it
docker-compose -f deployments/docker-compose.yml stop backend2

# Wait for health check cycle (10 seconds)
sleep 15

# Requests still succeed via remaining backends
curl http://localhost:8080/

# Restart the backend — GoEdge auto-recovers it
docker-compose -f deployments/docker-compose.yml start backend2
```

## Configuration

GoEdge uses YAML configuration with environment variable overrides:

```yaml
server:
  port: 8080
  read_timeout: 15s
  write_timeout: 15s
  idle_timeout: 60s

load_balancer:
  strategy: round_robin  # round_robin | least_connections | random

health_check:
  enabled: true
  interval: 10s
  timeout: 2s
  path: /health

retry:
  max_attempts: 3
  delay: 100ms

backends:
  - url: http://backend1:8081
  - url: http://backend2:8082
  - url: http://backend3:8083

logging:
  level: info    # debug | info | warn | error
  format: json   # json | console
```

### Environment Variable Overrides

All config values can be overridden via environment variables with the `GOEDGE_` prefix:

```bash
GOEDGE_SERVER_PORT=9090
GOEDGE_LOAD_BALANCER_STRATEGY=least_connections
GOEDGE_HEALTH_CHECK_INTERVAL=5s
GOEDGE_RETRY_MAX_ATTEMPTS=5
```

### Load Balancing Strategies

| Strategy | Algorithm | Best For |
|---|---|---|
| `round_robin` | Sequential rotation (atomic counter) | Equal-capacity backends |
| `least_connections` | Routes to backend with fewest active connections | Mixed-capacity backends |
| `random` | Uniform random selection | Stateless services, chaos testing |

## Metrics

GoEdge exposes Prometheus metrics at `/metrics`:

| Metric | Type | Description |
|---|---|---|
| `goedge_requests_total` | Counter | Total HTTP requests (labels: method, status) |
| `goedge_request_duration_seconds` | Histogram | Request latency distribution (labels: method) |
| `goedge_backend_failures_total` | Counter | Backend failure count (labels: backend) |
| `goedge_retries_total` | Counter | Total retry attempts |
| `goedge_backends_alive` | Gauge | Number of healthy backends |

### Example PromQL Queries

```promql
# Request rate (last 5 minutes)
rate(goedge_requests_total[5m])

# 95th percentile latency
histogram_quantile(0.95, rate(goedge_request_duration_seconds_bucket[5m]))

# Error rate
rate(goedge_requests_total{status=~"5.."}[5m]) / rate(goedge_requests_total[5m])

# Backend failure rate
rate(goedge_backend_failures_total[5m])
```

## Testing

```bash
# Run all tests
go test -v ./...

# Run tests for specific packages
go test -v ./internal/balancer/...
go test -v ./internal/middleware/...
go test -v ./internal/healthcheck/...

# Run with race detector (requires CGO)
CGO_ENABLED=1 go test -race -v ./...

# Run go vet
go vet ./...
```

### Test Coverage

| Package | Tests | Coverage |
|---|---|---|
| `balancer` | Strategy selection, empty pools, ties, factory | All 3 strategies |
| `middleware` | Chain ordering, retry behavior, timeout, status capture | Core middleware |
| `healthcheck` | Healthy/unhealthy/recovery/unreachable backends | Full lifecycle |

## Concurrency Design

GoEdge uses several Go concurrency primitives, each chosen for the specific problem it solves:

| Concern | Primitive | Rationale |
|---|---|---|
| Backend pool access | `sync.RWMutex` | Many readers (requests) vs. rare writers (health checks) |
| Connection counting | `atomic.Int64` | Lock-free, high-frequency per-request updates |
| Round-robin counter | `atomic.Uint64` | Lock-free sequential selection |
| Health checking | Goroutine + `time.Ticker` | Periodic background task |
| Concurrent health probes | `sync.WaitGroup` | Fan-out to all backends simultaneously |
| Graceful shutdown | `context.Context` + `os/signal` | Idiomatic cancellation propagation |
| Metrics updates | Prometheus atomics | Library-managed thread safety |

## Tech Stack

| Component | Technology |
|---|---|
| Language | Go 1.22+ |
| Reverse Proxy | `net/http/httputil.ReverseProxy` |
| CLI | [Cobra](https://github.com/spf13/cobra) |
| Configuration | [Viper](https://github.com/spf13/viper) |
| Logging | [zerolog](https://github.com/rs/zerolog) |
| Metrics | [Prometheus Go Client](https://github.com/prometheus/client_golang) |
| Containers | Docker + Docker Compose |

## Future Improvements

- [ ] Weighted round-robin strategy
- [ ] IP hash sticky sessions
- [ ] TLS termination
- [ ] Rate limiting middleware
- [ ] WebSocket proxying
- [ ] Circuit breaker pattern
- [ ] Dynamic backend discovery (Consul/etcd)
- [ ] Request/response body transformation
- [ ] OpenTelemetry distributed tracing
- [ ] Admin API for runtime configuration
- [ ] Prometheus alerting rules
- [ ] Horizontal scaling with shared state

## License

MIT

---

<p align="center">
  <sub>Built with ❤️ as a systems engineering portfolio project</sub>
</p>
