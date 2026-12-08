package httpapi

import (
	"context"
	"net/http"
)

func (h *handler) liveness(w http.ResponseWriter, r *http.Request) {
	h.writeJSON(w, r, http.StatusOK, struct {
		Status string `json:"status"`
	}{Status: "ok"})
}

func (h *handler) readiness(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.pingTimeout)
	defer cancel()

	if err := h.database.Ping(ctx); err != nil {
		h.logger.Warn("database readiness check failed", "request_id", requestID(r.Context()), "error", err)
		h.writeError(w, r, http.StatusServiceUnavailable, "DATABASE_UNAVAILABLE", "База данных временно недоступна")
		return
	}
	h.writeJSON(w, r, http.StatusOK, struct {
		Status   string `json:"status"`
		Database string `json:"database"`
	}{Status: "ready", Database: "ok"})
}
