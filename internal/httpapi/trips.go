package httpapi

import (
	"net/http"

	"carsharing/internal/catalog"
	"carsharing/internal/trips"
)

func (h *handler) startTrip(w http.ResponseWriter, r *http.Request) {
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
	result, err := h.trips.Start(r.Context(), currentActor(r), key, id)
	if err != nil {
		h.writeApplicationError(w, r, err)
		return
	}
	h.writeJSON(w, r, result.Status, result.Body)
}

func (h *handler) finishTrip(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	key, ok := h.commandKey(w, r)
	if !ok {
		return
	}
	var input trips.FinishInput
	if !h.decodeJSON(w, r, &input) {
		return
	}
	result, err := h.trips.Finish(r.Context(), currentActor(r), key, id, input)
	if err != nil {
		h.writeApplicationError(w, r, err)
		return
	}
	h.writeJSON(w, r, result.Status, result.Body)
}

func (h *handler) getTrip(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	result, err := h.trips.Get(r.Context(), currentActor(r), id)
	h.writeResult(w, r, http.StatusOK, result, err)
}

func (h *handler) currentTrip(w http.ResponseWriter, r *http.Request) {
	result, err := h.trips.Current(r.Context(), currentActor(r))
	h.writeResult(w, r, http.StatusOK, result, err)
}

func (h *handler) refuelCar(w http.ResponseWriter, r *http.Request) {
	vin, ok := h.pathVIN(w, r)
	if !ok {
		return
	}
	key, ok := h.commandKey(w, r)
	if !ok {
		return
	}
	var input catalog.RefuelInput
	if !h.decodeJSON(w, r, &input) {
		return
	}
	result, err := h.catalog.Refuel(r.Context(), currentActor(r), key, vin, input)
	if err != nil {
		h.writeApplicationError(w, r, err)
		return
	}
	h.writeJSON(w, r, result.Status, result.Body)
}
