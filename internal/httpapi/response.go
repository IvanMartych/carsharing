package httpapi

import (
	"encoding/json"
	"net/http"
)

type errorResponse struct {
	Code      string   `json:"code"`
	Message   string   `json:"message"`
	Fields    []string `json:"fields,omitempty"`
	RequestID string   `json:"request_id"`
}

func (h *handler) writeError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	h.writeJSON(w, r, status, errorResponse{
		Code:      code,
		Message:   message,
		RequestID: requestID(r.Context()),
	})
}

func (h *handler) writeJSON(w http.ResponseWriter, r *http.Request, status int, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		h.logger.Error("encode HTTP response", "request_id", requestID(r.Context()))
		// Структура errorResponse состоит только из JSON-совместимых полей.
		h.writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Внутренняя ошибка сервера")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return
	}
	if _, err := w.Write(append(body, '\n')); err != nil {
		h.logger.Warn("write HTTP response", "request_id", requestID(r.Context()), "error", err)
	}
}
