package httpapi

import (
	"net/http"
	"strconv"

	"carsharing/internal/apperr"
	"carsharing/internal/bookings"
	"carsharing/internal/idempotency"
)

func (h *handler) searchCars(w http.ResponseWriter, r *http.Request) {
	query, ok := h.listQuery(w, r, "latitude", "longitude", "radius_m", "tariff_category_id", "transmission", "min_seats", "max_price_kopecks")
	if !ok {
		return
	}
	latitude, ok := h.coordinateQuery(w, r, "latitude")
	if !ok {
		return
	}
	longitude, ok := h.coordinateQuery(w, r, "longitude")
	if !ok {
		return
	}
	category, ok := h.idQuery(w, r, "tariff_category_id")
	if !ok {
		return
	}
	minimumSeats, ok := h.nonnegativeQuery(w, r, "min_seats", 9)
	if !ok {
		return
	}
	maximumPrice, ok := h.nonnegativeQuery(w, r, "max_price_kopecks", 1000000)
	if !ok {
		return
	}
	result, err := h.bookings.Search(r.Context(), currentActor(r), bookings.SearchFilter{
		Query: query, Latitude: latitude, Longitude: longitude, RadiusM: r.URL.Query().Get("radius_m"), CategoryID: category,
		Transmission: r.URL.Query().Get("transmission"), MinimumSeats: int(minimumSeats), MaximumPriceKopecks: maximumPrice,
	})
	h.writeResult(w, r, http.StatusOK, result, err)
}

func (h *handler) coordinateQuery(w http.ResponseWriter, r *http.Request, name string) (*float64, bool) {
	value, err := strconv.ParseFloat(r.URL.Query().Get(name), 64)
	if err != nil {
		h.writeApplicationError(w, r, apperr.Validation(name))
		return nil, false
	}
	return &value, true
}

func (h *handler) nonnegativeQuery(w http.ResponseWriter, r *http.Request, name string, maximum int64) (int64, bool) {
	text := r.URL.Query().Get(name)
	if text == "" {
		return 0, true
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil || value < 0 || value > maximum {
		h.writeApplicationError(w, r, apperr.Validation(name))
		return 0, false
	}
	return value, true
}

func (h *handler) commandKey(w http.ResponseWriter, r *http.Request) (string, bool) {
	values := r.Header.Values("Idempotency-Key")
	if len(values) != 1 || !idempotency.ValidKey(values[0]) {
		h.writeApplicationError(w, r, apperr.Validation("Idempotency-Key"))
		return "", false
	}
	return values[0], true
}

func (h *handler) createBooking(w http.ResponseWriter, r *http.Request) {
	key, ok := h.commandKey(w, r)
	if !ok {
		return
	}
	var input bookings.CreateInput
	if !h.decodeJSON(w, r, &input) {
		return
	}
	result, err := h.bookings.Create(r.Context(), currentActor(r), key, input)
	if err != nil {
		h.writeApplicationError(w, r, err)
		return
	}
	h.writeJSON(w, r, result.Status, result.Body)
}

func (h *handler) cancelBooking(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	key, ok := h.commandKey(w, r)
	if !ok {
		return
	}
	var input struct{}
	if !h.decodeJSON(w, r, &input) {
		return
	}
	result, err := h.bookings.Cancel(r.Context(), currentActor(r), key, id)
	if err != nil {
		h.writeApplicationError(w, r, err)
		return
	}
	h.writeJSON(w, r, result.Status, result.Body)
}

func (h *handler) getBooking(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	result, err := h.bookings.Get(r.Context(), currentActor(r), id)
	h.writeResult(w, r, http.StatusOK, result, err)
}

func (h *handler) currentBooking(w http.ResponseWriter, r *http.Request) {
	result, err := h.bookings.Current(r.Context(), currentActor(r))
	h.writeResult(w, r, http.StatusOK, result, err)
}

func (h *handler) listBookings(w http.ResponseWriter, r *http.Request) {
	query, ok := h.listQuery(w, r, "status")
	if !ok {
		return
	}
	result, err := h.bookings.List(r.Context(), currentActor(r), bookings.Filter{Query: query, Status: r.URL.Query().Get("status")})
	h.writeResult(w, r, http.StatusOK, result, err)
}
