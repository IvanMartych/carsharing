package httpapi

import (
	"carsharing/internal/reports"
	"net/http"
)

func (h *handler) reportFilter(w http.ResponseWriter, r *http.Request, extras ...string) (reports.Filter, bool) {
	names := append([]string{"from", "to", "minimum"}, extras...)
	query, ok := h.listQuery(w, r, names...)
	if !ok {
		return reports.Filter{}, false
	}
	from, ok := h.timeQuery(w, r, "from")
	if !ok {
		return reports.Filter{}, false
	}
	to, ok := h.timeQuery(w, r, "to")
	if !ok {
		return reports.Filter{}, false
	}
	minimum, ok := h.nonnegativeQuery(w, r, "minimum", 1000000)
	if !ok {
		return reports.Filter{}, false
	}
	return reports.Filter{Query: query, From: from, To: to, Minimum: int(minimum)}, true
}

func (h *handler) report(w http.ResponseWriter, r *http.Request) {
	filter, ok := h.reportFilter(w, r)
	if !ok {
		return
	}
	result, err := h.reports.Report(r.Context(), currentActor(r), r.PathValue("name"), filter)
	h.writeResult(w, r, http.StatusOK, result, err)
}
func (h *handler) clientHistory(w http.ResponseWriter, r *http.Request) {
	filter, ok := h.reportFilter(w, r)
	if !ok {
		return
	}
	result, err := h.reports.ClientHistory(r.Context(), currentActor(r), filter)
	h.writeResult(w, r, http.StatusOK, result, err)
}
func (h *handler) carHistory(w http.ResponseWriter, r *http.Request) {
	vin, ok := h.pathVIN(w, r)
	if !ok {
		return
	}
	filter, ok := h.reportFilter(w, r)
	if !ok {
		return
	}
	result, err := h.reports.CarHistory(r.Context(), currentActor(r), vin, filter)
	h.writeResult(w, r, http.StatusOK, result, err)
}
func (h *handler) audit(w http.ResponseWriter, r *http.Request) {
	filter, ok := h.reportFilter(w, r, "entity_type", "operation", "actor_user_id")
	if !ok {
		return
	}
	actorID, ok := h.idQuery(w, r, "actor_user_id")
	if !ok {
		return
	}
	result, err := h.reports.Audit(r.Context(), currentActor(r), reports.AuditFilter{Filter: filter,
		Entity: r.URL.Query().Get("entity_type"), Operation: r.URL.Query().Get("operation"), ActorID: actorID})
	h.writeResult(w, r, http.StatusOK, result, err)
}
func (h *handler) refreshReport(w http.ResponseWriter, r *http.Request) {
	var input struct{}
	if !h.decodeJSON(w, r, &input) {
		return
	}
	refreshed, err := h.reports.Refresh(r.Context(), currentActor(r))
	h.writeResult(w, r, http.StatusOK, map[string]any{"refreshed_at": refreshed}, err)
}
