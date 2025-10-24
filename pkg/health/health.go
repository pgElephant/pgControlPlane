package health

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/pgElephant/pgControlPlane/pkg/database"
)

// Checker provides health check functionality
type Checker struct {
	db *database.Database
}

// NewChecker creates a new health checker
func NewChecker(db *database.Database) *Checker {
	return &Checker{db: db}
}

// LivenessHandler handles liveness probes
func (h *Checker) LivenessHandler(w http.ResponseWriter, r *http.Request) {
	// Simple liveness check - just return OK
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":    "ok",
		"timestamp": time.Now(),
	})
}

// ReadinessHandler handles readiness probes
func (h *Checker) ReadinessHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	// Check database connectivity
	if err := h.db.Health(ctx); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":    "not_ready",
			"reason":    "database_unavailable",
			"error":     err.Error(),
			"timestamp": time.Now(),
		})
		return
	}

	// All checks passed
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":    "ready",
		"timestamp": time.Now(),
		"checks": map[string]string{
			"database": "ok",
		},
	})
}
