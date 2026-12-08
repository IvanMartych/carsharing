package httpapi

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"net/http"
)

func (h *handler) importCars(w http.ResponseWriter, r *http.Request) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "text/csv" {
		h.writeError(w, r, 415, "CSV_REQUIRED", "Требуется Content-Type text/csv")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 5<<20)
	payload, err := io.ReadAll(r.Body)
	var large *http.MaxBytesError
	if errors.As(err, &large) {
		h.writeError(w, r, 413, "REQUEST_TOO_LARGE", "Пакет превышает 5 МиБ")
		return
	}
	if err != nil {
		h.writeError(w, r, 400, "INVALID_CSV", "Не удалось прочитать пакет")
		return
	}
	result, err := h.catalog.Import(r.Context(), currentActor(r), bytes.NewReader(payload))
	if err != nil {
		h.writeApplicationError(w, r, err)
		return
	}
	if len(result.Errors) > 0 {
		h.writeJSON(w, r, 400, map[string]any{"code": "IMPORT_INVALID", "message": "Пакет не загружен", "request_id": requestID(r.Context()), "imported": 0, "errors": result.Errors})
		return
	}
	h.writeJSON(w, r, 201, result)
}
