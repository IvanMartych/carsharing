package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"sort"
	"strconv"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/accounts"
	"carsharing/internal/apperr"
	"carsharing/internal/paging"
	"carsharing/internal/validation"
)

type userKey struct{}

const sessionCookieName = "carsharing_session"

func currentUser(r *http.Request) accounts.User {
	user, _ := r.Context().Value(userKey{}).(accounts.User)
	return user
}

func currentActor(r *http.Request) access.Actor {
	user := currentUser(r)
	return access.Actor{UserID: user.ID, Role: user.Role, RequestID: requestID(r.Context())}
}

func (h *handler) protectRequests(next http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := protection.Check(r); err != nil {
			h.writeError(w, r, http.StatusForbidden, "CROSS_ORIGIN_REQUEST", "Запрос с другого сайта запрещён")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), h.requestTimeout)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *handler) authorized(next http.HandlerFunc, roles ...access.Role) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil {
			h.writeApplicationError(w, r, apperr.NoSession())
			return
		}
		user, err := h.accounts.Authenticate(r.Context(), cookie.Value)
		if err != nil {
			h.writeApplicationError(w, r, err)
			return
		}
		if len(roles) > 0 && !access.Allowed(user.Role, roles...) {
			h.writeApplicationError(w, r, apperr.Denied())
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))
	}
}

func (h *handler) methods(handlers map[string]http.HandlerFunc) http.Handler {
	allowed := make([]string, 0, len(handlers)+1)
	for method := range handlers {
		allowed = append(allowed, method)
		if method == http.MethodGet {
			allowed = append(allowed, http.MethodHead)
		}
	}
	sort.Strings(allowed)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := r.Method
		if method == http.MethodHead {
			method = http.MethodGet
		}
		serve, exists := handlers[method]
		if !exists {
			w.Header().Set("Allow", joinMethods(allowed))
			h.writeError(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Метод запроса не поддерживается")
			return
		}
		serve(w, r)
	})
}

func joinMethods(methods []string) string {
	result := ""
	for i, method := range methods {
		if i > 0 {
			result += ", "
		}
		result += method
	}
	return result
}

func (h *handler) decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		h.writeError(w, r, http.StatusUnsupportedMediaType, "JSON_REQUIRED", "Тело запроса должно иметь Content-Type application/json")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	body, readErr := io.ReadAll(r.Body)
	var tooLarge *http.MaxBytesError
	if errors.As(readErr, &tooLarge) {
		h.writeError(w, r, http.StatusRequestEntityTooLarge, "REQUEST_TOO_LARGE", "Тело запроса слишком большое")
		return false
	}
	body = bytes.TrimSpace(body)
	if readErr != nil || len(body) == 0 || body[0] != '{' {
		h.writeError(w, r, http.StatusBadRequest, "INVALID_JSON", "Требуется JSON-объект")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	err = decoder.Decode(target)
	if err == nil {
		var extra any
		err = decoder.Decode(&extra)
		if errors.Is(err, io.EOF) {
			return true
		}
	}
	h.writeError(w, r, http.StatusBadRequest, "INVALID_JSON", "Проверьте JSON: допустим один объект без неизвестных полей")
	return false
}

func (h *handler) pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		h.writeApplicationError(w, r, apperr.Validation("id"))
		return 0, false
	}
	return id, true
}

func (h *handler) pathVIN(w http.ResponseWriter, r *http.Request) (string, bool) {
	vin, valid := validation.VIN(r.PathValue("vin"))
	if !valid {
		h.writeApplicationError(w, r, apperr.Validation("vin"))
	}
	return vin, valid
}

func (h *handler) listQuery(w http.ResponseWriter, r *http.Request, extra ...string) (paging.Query, bool) {
	query := paging.Query{Limit: 20}
	values := r.URL.Query()
	allowed := map[string]bool{"limit": true, "offset": true, "q": true, "sort": true, "order": true}
	for _, name := range extra {
		allowed[name] = true
	}
	for name, entries := range values {
		if !allowed[name] || len(entries) != 1 {
			h.writeApplicationError(w, r, apperr.Validation(name))
			return query, false
		}
	}
	var err error
	if value := values.Get("limit"); value != "" {
		query.Limit, err = strconv.Atoi(value)
		if err != nil {
			h.writeApplicationError(w, r, apperr.Validation("limit"))
			return query, false
		}
	}
	if value := values.Get("offset"); value != "" {
		query.Offset, err = strconv.Atoi(value)
		if err != nil {
			h.writeApplicationError(w, r, apperr.Validation("offset"))
			return query, false
		}
	}
	query.Search, query.Sort = values.Get("q"), values.Get("sort")
	switch values.Get("order") {
	case "", "asc":
	case "desc":
		query.Desc = true
	default:
		h.writeApplicationError(w, r, apperr.Validation("order"))
		return query, false
	}
	if query.Limit < 1 || query.Limit > 100 || query.Offset < 0 || query.Offset > 1000000 || len([]rune(query.Search)) > 100 {
		h.writeApplicationError(w, r, apperr.Validation("limit", "offset", "q"))
		return query, false
	}
	return query, true
}

func (h *handler) boolQuery(w http.ResponseWriter, r *http.Request, name string) (*bool, bool) {
	value := r.URL.Query().Get(name)
	if value == "" {
		return nil, true
	}
	if value != "true" && value != "false" {
		h.writeApplicationError(w, r, apperr.Validation(name))
		return nil, false
	}
	parsed := value == "true"
	return &parsed, true
}

func (h *handler) idQuery(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	value := r.URL.Query().Get(name)
	if value == "" {
		return 0, true
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		h.writeApplicationError(w, r, apperr.Validation(name))
		return 0, false
	}
	return id, true
}

func (h *handler) timeQuery(w http.ResponseWriter, r *http.Request, name string) (*time.Time, bool) {
	value := r.URL.Query().Get(name)
	if value == "" {
		return nil, true
	}
	moment, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		h.writeApplicationError(w, r, apperr.Validation(name))
		return nil, false
	}
	return &moment, true
}
