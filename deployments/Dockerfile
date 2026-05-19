# ============================================================================
# GoEdge — Multi-stage Docker build
# ============================================================================
# Stage 1: Build
# - Uses the official Go image for compilation
# - Produces a statically-linked binary (CGO_ENABLED=0) for Alpine
#
# Stage 2: Runtime
# - Uses minimal Alpine image (~5MB) for small attack surface
# - Runs as non-root user (security best practice)
# - Only contains the binary and config — no Go toolchain
# ============================================================================

# Build stage
FROM golang:1.22-alpine AS builder

WORKDIR /app

# Copy go mod files first — this layer is cached until dependencies change
# This optimization avoids re-downloading dependencies on every code change
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build statically-linked binary
# CGO_ENABLED=0: No C dependencies — pure Go binary
# -ldflags="-s -w": Strip debug info for smaller binary (~30% smaller)
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /goedge ./cmd/goedge

# Runtime stage
FROM alpine:3.19

# Install ca-certificates for HTTPS health checks
RUN apk --no-cache add ca-certificates

# Create non-root user
RUN addgroup -S goedge && adduser -S goedge -G goedge

WORKDIR /app

# Copy binary from builder
COPY --from=builder /goedge .

# Copy default config
COPY configs/goedge.yaml ./configs/

# Switch to non-root user
USER goedge

# Expose proxy port
EXPOSE 8080

# Health check
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- http://localhost:8080/metrics || exit 1

ENTRYPOINT ["./goedge"]
CMD ["serve", "--config", "configs/goedge.yaml"]
