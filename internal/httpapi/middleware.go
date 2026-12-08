package httpapi

import (
	"context"
	"crypto/rand"
	"net/http"
	"runtime/debug"
	"time"
)

type requestIDKey struct{}

func requestID(ctx context.Context) string {
	value, ok := ctx.Value(requestIDKey{}).(string)
	if !ok {
		return ""
	}
	return value
}

func (h *handler) observeRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := time.Now()
		id := rand.Text()
		r = r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id))
		w.Header().Set("X-Request-ID", id)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		response := &responseWriter{ResponseWriter: w}

		defer func() {
			recovered := recover()
			responseStarted := response.status != 0
			if recovered != nil && recovered != http.ErrAbortHandler {
				// Не журналируем значение panic: оно может содержать данные запроса.
				h.logger.Error("HTTP handler panicked", "request_id", id, "stack", string(debug.Stack()))
				if response.status == 0 {
					h.writeError(response, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Внутренняя ошибка сервера")
				}
			}
			status := response.status
			if status == 0 {
				status = http.StatusOK
			}
			h.logger.Info("HTTP request",
				"request_id", id,
				"method", r.Method,
				"path", r.URL.Path,
				"status", status,
				"duration_ms", time.Since(startedAt).Milliseconds(),
			)
			if recovered != nil && (recovered == http.ErrAbortHandler || responseStarted) {
				// После отправки заголовков нельзя дописывать второй JSON-ответ.
				panic(http.ErrAbortHandler)
			}
		}()
		next.ServeHTTP(response, r)
	})
}

type responseWriter struct {
	http.ResponseWriter
	status int
}

func (w *responseWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

// Unwrap сохраняет работу http.ResponseController поверх обёртки журналирования.
func (w *responseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
