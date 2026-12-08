package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"carsharing/internal/access"
	"carsharing/internal/accounts"
	"carsharing/internal/bookings"
)

func TestBookingCommandRejectsKeyAndOwnerInjection(t *testing.T) {
	h := &handler{bookings: &bookings.Service{}}
	for _, test := range []struct {
		body string
		keys []string
	}{
		{`{"car_vin":"XTA21900000000001"}`, nil},
		{`{"car_vin":"XTA21900000000001"}`, []string{"short"}},
		{`{"car_vin":"XTA21900000000001"}`, []string{"valid-key-000001", "valid-key-000002"}},
		{`{"car_vin":"XTA21900000000001","user_id":"999"}`, []string{"valid-key-000001"}},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/bookings", strings.NewReader(test.body))
		req.Header.Set("Content-Type", "application/json")
		for _, key := range test.keys {
			req.Header.Add("Idempotency-Key", key)
		}
		req = req.WithContext(context.WithValue(req.Context(), userKey{}, accounts.User{ID: 1, Role: access.Client}))
		response := httptest.NewRecorder()
		h.createBooking(response, req)
		if response.Code != 400 {
			t.Fatalf("invalid booking command accepted: %d", response.Code)
		}
	}
}

func TestCurrentBookingRouteIsNotParsedAsID(t *testing.T) {
	router := testApplicationHandler(t)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/bookings/current", nil))
	if response.Code != 401 {
		t.Fatal("current booking route was parsed as an id")
	}
}
