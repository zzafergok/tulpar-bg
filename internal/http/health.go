// Package httpserver wires the Chi router, OpenAPI validation middleware, and health endpoints.
package httpserver

import (
	"context"
	"net/http"
	"time"

	"github.com/tulpar/tulpar-bg/internal/http/respond"
)

// DependencyPinger verifies external infrastructure readiness (Postgres, Redis).
type DependencyPinger interface {
	Ping(ctx context.Context) error
}

// HealthHandler exposes /health/live and /health/ready endpoints.
type HealthHandler struct {
	pg    DependencyPinger
	redis DependencyPinger
}

// NewHealthHandler constructs a HealthHandler for Postgres and Redis readiness checks.
func NewHealthHandler(pg, redis DependencyPinger) *HealthHandler {
	return &HealthHandler{pg: pg, redis: redis}
}

// Live handles Kubernetes liveness probes without external IO.
func (h *HealthHandler) Live(w http.ResponseWriter, _ *http.Request) {
	respond.JSON(w, http.StatusOK, map[string]any{
		"status": "ok",
	})
}

// Ready handles readiness probes by verifying Postgres and Redis connectivity within 2s.
func (h *HealthHandler) Ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	checks := map[string]string{
		"postgres": "ok",
		"redis":    "ok",
	}
	healthy := true

	if h.pg != nil {
		if err := h.pg.Ping(ctx); err != nil {
			checks["postgres"] = "unhealthy"
			healthy = false
		}
	}
	if h.redis != nil {
		if err := h.redis.Ping(ctx); err != nil {
			checks["redis"] = "unhealthy"
			healthy = false
		}
	}

	status := http.StatusOK
	overall := "ready"
	if !healthy {
		status = http.StatusServiceUnavailable
		overall = "degraded"
	}

	respond.JSON(w, status, map[string]any{
		"status": overall,
		"checks": checks,
	})
}
