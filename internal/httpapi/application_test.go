package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"carsharing/internal/accounts"
	"carsharing/internal/bookings"
	"carsharing/internal/catalog"
	"carsharing/internal/reports"
	"carsharing/internal/trips"
)

// Неверные сессии и JSON должны отклоняться до первого обращения к БД.
func testApplicationHandler(t *testing.T) http.Handler {
	t.Helper()
	router, err := NewApplicationHandler(slog.New(slog.NewTextHandler(io.Discard, nil)),
		pingFunc(func(context.Context) error { return nil }), time.Second, ApplicationServices{
			Reports: &reports.Service{}, Accounts: &accounts.Service{}, Catalog: &catalog.Service{}, Bookings: &bookings.Service{}, Trips: &trips.Service{}, SessionTTL: time.Hour, RequestTimeout: time.Second,
		})
	if err != nil {
		t.Fatal(err)
	}
	return router
}

func TestProductRoutesRequireSession(t *testing.T) {
	router := testApplicationHandler(t)
	for _, path := range []string{"/api/v1/me", "/api/v1/admin/staff", "/api/v1/admin/clients", "/api/v1/car-models", "/api/v1/cars", "/api/v1/tariff-categories", "/api/v1/tariff-prices", "/api/v1/finish-zones/1", "/api/v1/available-cars", "/api/v1/bookings", "/api/v1/bookings/current", "/api/v1/bookings/1"} {
		for _, token := range []string{"", "invalid-session"} {
			request := httptest.NewRequest(http.MethodGet, path, nil)
			if token != "" {
				request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("%s: expected 401, got %d", path, response.Code)
			}
		}
	}
}

func TestCrossSiteMutationIsRejected(t *testing.T) {
	router := testApplicationHandler(t)
	for _, headers := range []map[string]string{
		{"Sec-Fetch-Site": "cross-site"},
		{"Origin": "https://other.example"},
	} {
		request := httptest.NewRequest(http.MethodPost, "http://carsharing.local/api/v1/auth/logout", nil)
		for key, value := range headers {
			request.Header.Set(key, value)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden || decodeError(t, response).Code != "CROSS_ORIGIN_REQUEST" {
			t.Fatalf("cross-site mutation was accepted: %d", response.Code)
		}
	}
}

func TestRequestJSONIsStrictAndBounded(t *testing.T) {
	h := &handler{}
	for _, test := range []struct {
		name, body, media string
		status            int
	}{
		{"role injection", `{"first_name":"Иван","last_name":"Иванов","role":"admin"}`, "application/json", 400},
		{"hash injection", `{"password_hash":"private"}`, "application/json", 400},
		{"several objects", `{} {}`, "application/json", 400},
		{"empty", ``, "application/json", 400},
		{"array", `[]`, "application/json", 400},
		{"null", `null`, "application/json", 400},
		{"too large", `{"first_name":"` + strings.Repeat("a", 65<<10) + `"}`, "application/json", 413},
		{"wrong media", `{}`, "text/plain", 415},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPut, "/api/v1/me", strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.media)
			response := httptest.NewRecorder()
			var input accounts.ProfileInput
			if h.decodeJSON(response, request, &input) || response.Code != test.status {
				t.Fatalf("expected %d, got %d", test.status, response.Code)
			}
		})
	}
}

func TestCookieFlagsAndIdempotentLogout(t *testing.T) {
	h := &handler{sessionTTL: time.Hour, cookieSecure: true}
	response := httptest.NewRecorder()
	h.setSessionCookie(response, accounts.Session{Token: "opaque", ExpiresAt: time.Now().Add(time.Hour)})
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteLaxMode || cookies[0].MaxAge != 3600 || cookies[0].Path != "/" {
		t.Fatalf("unexpected session cookie: %+v", cookies)
	}
	router := testApplicationHandler(t)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil))
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 || response.Result().Cookies()[0].MaxAge != -1 {
		t.Fatal("logout must clear the cookie even without an active session")
	}
}

func TestInvalidCollectionQuery(t *testing.T) {
	h := &handler{}
	for _, query := range []string{"limit=0", "limit=101", "offset=-1", "order=random", "role=admin", "limit=10&limit=20"} {
		response := httptest.NewRecorder()
		if _, valid := h.listQuery(response, httptest.NewRequest(http.MethodGet, "/?"+query, nil)); valid || response.Code != 400 {
			t.Fatalf("accepted invalid query %s", query)
		}
	}
}

func TestRequestContextHasDeadline(t *testing.T) {
	h := &handler{requestTimeout: time.Second}
	called := false
	h.protectRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		deadline, ok := r.Context().Deadline()
		if !ok || time.Until(deadline) > time.Second {
			t.Fatal("request has no bounded context")
		}
	})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if !called {
		t.Fatal("request was not dispatched")
	}
}
