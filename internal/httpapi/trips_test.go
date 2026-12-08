package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"carsharing/internal/access"
	"carsharing/internal/accounts"
	"carsharing/internal/catalog"
	"carsharing/internal/trips"
)

func TestTripCommandsRejectClientSuppliedResults(t *testing.T) {
	h := &handler{trips: &trips.Service{}, catalog: &catalog.Service{}}
	for _, test := range []struct {
		path, body string
		serve      http.HandlerFunc
	}{
		{"/api/v1/bookings/1/start", `{"tariff_price_id":"1"}`, h.startTrip},
		{"/api/v1/trips/1/finish", `{"latitude":55.75,"longitude":37.61,"total_price_kopecks":1}`, h.finishTrip},
		{"/api/v1/trips/1/finish", `{"latitude":55.75,"longitude":37.61,"finish_zone_id":"1"}`, h.finishTrip},
		{"/api/v1/cars/XTA21900000000001/refuel", `{"fuel_l":"40","unavailable_until":"2000-01-01T00:00:00Z"}`, h.refuelCar},
	} {
		req := httptest.NewRequest(http.MethodPost, test.path, strings.NewReader(test.body))
		req.SetPathValue("id", "1")
		req.SetPathValue("vin", "XTA21900000000001")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "trip-http-command-001")
		req = req.WithContext(context.WithValue(req.Context(), userKey{}, accounts.User{ID: 1, Role: access.Client}))
		response := httptest.NewRecorder()
		test.serve(response, req)
		if response.Code != 400 {
			t.Fatalf("extra result fields were accepted: %d", response.Code)
		}
	}
}

func TestTripRoutesRequireSession(t *testing.T) {
	router := testApplicationHandler(t)
	for _, test := range []struct{ method, path string }{
		{"POST", "/api/v1/bookings/1/start"}, {"GET", "/api/v1/trips/current"}, {"GET", "/api/v1/trips/1"},
		{"POST", "/api/v1/trips/1/finish"}, {"POST", "/api/v1/cars/XTA21900000000001/refuel"},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))
		if response.Code != 401 {
			t.Fatalf("%s: expected 401, got %d", test.path, response.Code)
		}
	}
}
