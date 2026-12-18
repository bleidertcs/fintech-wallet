package health

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/httpx"
	"github.com/go-chi/chi/v5"
)

// ReadinessChecker verifies downstream dependencies (e.g. PostgreSQL SELECT 1).
type ReadinessChecker func(ctx context.Context) error

// Handler serves /health/live, /health/ready, and /health/startup endpoints matching NestJS/K8s probes.
type Handler struct {
	serviceName string
	version     string
	readyCheck  ReadinessChecker
}

// NewHandler creates a health probe handler for a microservice.
func NewHandler(serviceName, version string, readyCheck ReadinessChecker) *Handler {
	if version == "" {
		version = "1.0.0"
	}
	return &Handler{
		serviceName: serviceName,
		version:     version,
		readyCheck:  readyCheck,
	}
}

// RegisterRoutes mounts /health/live, /health/ready, /health/startup, and /health on the router.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/health", h.Liveness)
	r.Get("/health/live", h.Liveness)
	r.Get("/health/ready", h.Readiness)
	r.Get("/health/startup", h.Startup)
}

// Liveness reports process liveness without querying external dependencies.
func (h *Handler) Liveness(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"service":   h.serviceName,
		"version":   h.version,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

// Readiness checks database/dependency connectivity and returns 503 if unhealthy.
func (h *Handler) Readiness(w http.ResponseWriter, r *http.Request) {
	if h.readyCheck != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := h.readyCheck(ctx); err != nil {
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{
				"status":   "error",
				"database": err.Error(),
				"service":  h.serviceName,
				"version":  h.version,
			})
			return
		}
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"database": "connected",
		"service":  h.serviceName,
		"version":  h.version,
	})
}

// Startup reports that service initialization is complete.
func (h *Handler) Startup(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"status":          "ok",
		"startupComplete": true,
		"service":         h.serviceName,
		"version":         h.version,
	})
}

// RunProbe executes an HTTP GET against local /health/live for -healthcheck CLI mode.
func RunProbe(port string) error {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%s/health/live", port))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("unhealthy status code: %d", resp.StatusCode)
	}
	return nil
}
