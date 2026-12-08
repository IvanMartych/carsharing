package httpapi

import (
	"net/http"

	"carsharing/internal/apperr"
)

func (h *handler) writeResult(w http.ResponseWriter, r *http.Request, status int, payload any, err error) {
	if err != nil {
		h.writeApplicationError(w, r, err)
		return
	}
	if status == http.StatusNoContent {
		w.WriteHeader(status)
		return
	}
	h.writeJSON(w, r, status, payload)
}

func (h *handler) writeApplicationError(w http.ResponseWriter, r *http.Request, err error) {
	problem := apperr.Classify(err)
	if problem == nil {
		h.logger.Error("application request failed", "request_id", requestID(r.Context()), "error", err)
		h.writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Внутренняя ошибка сервера")
		return
	}
	status := http.StatusInternalServerError
	switch problem.Kind {
	case apperr.Invalid:
		status = http.StatusBadRequest
	case apperr.Unauthenticated:
		status = http.StatusUnauthorized
	case apperr.Forbidden:
		status = http.StatusForbidden
	case apperr.NotFound:
		status = http.StatusNotFound
	case apperr.Conflict:
		status = http.StatusConflict
	case apperr.Unavailable:
		status = http.StatusServiceUnavailable
	}
	h.writeJSON(w, r, status, errorResponse{Code: problem.Code, Message: problem.Message, Fields: problem.Fields, RequestID: requestID(r.Context())})
}
