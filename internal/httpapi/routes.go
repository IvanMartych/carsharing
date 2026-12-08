package httpapi

import (
	"net/http"

	"carsharing/internal/access"
)

func (h *handler) registerApplicationRoutes(mux *http.ServeMux) {
	mux.Handle("/api/v1/cars/import", h.methods(map[string]http.HandlerFunc{"POST": h.authorized(h.importCars, access.Operator)}))
	mux.Handle("/api/v1/history/trips", h.methods(map[string]http.HandlerFunc{"GET": h.authorized(h.clientHistory, access.Client)}))
	mux.Handle("/api/v1/cars/{vin}/orders", h.methods(map[string]http.HandlerFunc{"GET": h.authorized(h.carHistory, access.Operator, access.Admin)}))
	mux.Handle("/api/v1/reports/{name}", h.methods(map[string]http.HandlerFunc{"GET": h.authorized(h.report, access.Operator, access.Admin)}))
	mux.Handle("/api/v1/admin/audit", h.methods(map[string]http.HandlerFunc{"GET": h.authorized(h.audit, access.Admin)}))
	mux.Handle("/api/v1/admin/reports/refresh", h.methods(map[string]http.HandlerFunc{"POST": h.authorized(h.refreshReport, access.Admin)}))
	mux.Handle("/api/v1/bookings/{id}/start", h.methods(map[string]http.HandlerFunc{"POST": h.authorized(h.startTrip, access.Client)}))
	mux.Handle("/api/v1/trips/current", h.methods(map[string]http.HandlerFunc{"GET": h.authorized(h.currentTrip, access.Client)}))
	mux.Handle("/api/v1/trips/{id}", h.methods(map[string]http.HandlerFunc{"GET": h.authorized(h.getTrip, access.Client)}))
	mux.Handle("/api/v1/trips/{id}/finish", h.methods(map[string]http.HandlerFunc{"POST": h.authorized(h.finishTrip, access.Client)}))
	mux.Handle("/api/v1/cars/{vin}/refuel", h.methods(map[string]http.HandlerFunc{"POST": h.authorized(h.refuelCar, access.Operator)}))
	mux.Handle("/api/v1/available-cars", h.methods(map[string]http.HandlerFunc{"GET": h.authorized(h.searchCars)}))
	mux.Handle("/api/v1/bookings", h.methods(map[string]http.HandlerFunc{
		"GET":  h.authorized(h.listBookings, access.Client),
		"POST": h.authorized(h.createBooking, access.Client),
	}))
	mux.Handle("/api/v1/bookings/current", h.methods(map[string]http.HandlerFunc{"GET": h.authorized(h.currentBooking, access.Client)}))
	mux.Handle("/api/v1/bookings/{id}", h.methods(map[string]http.HandlerFunc{"GET": h.authorized(h.getBooking, access.Client)}))
	mux.Handle("/api/v1/bookings/{id}/cancel", h.methods(map[string]http.HandlerFunc{"POST": h.authorized(h.cancelBooking, access.Client)}))
	mux.Handle("/api/v1/auth/register", h.methods(map[string]http.HandlerFunc{"POST": h.register}))
	mux.Handle("/api/v1/auth/login", h.methods(map[string]http.HandlerFunc{"POST": h.login}))
	mux.Handle("/api/v1/auth/logout", h.methods(map[string]http.HandlerFunc{"POST": h.logout}))
	mux.Handle("/api/v1/me", h.methods(map[string]http.HandlerFunc{
		"GET": h.authorized(h.me),
		"PUT": h.authorized(h.updateProfile),
	}))
	mux.Handle("/api/v1/admin/staff", h.methods(map[string]http.HandlerFunc{
		"GET":  h.authorized(h.listStaff, access.Admin),
		"POST": h.authorized(h.createStaff, access.Admin),
	}))
	mux.Handle("/api/v1/admin/staff/{id}", h.methods(map[string]http.HandlerFunc{
		"GET":    h.authorized(h.getStaff, access.Admin),
		"PUT":    h.authorized(h.updateStaff, access.Admin),
		"DELETE": h.authorized(h.disableStaff, access.Admin),
	}))
	mux.Handle("/api/v1/admin/clients", h.methods(map[string]http.HandlerFunc{"GET": h.authorized(h.listClients, access.Admin)}))
	mux.Handle("/api/v1/admin/clients/{id}/status", h.methods(map[string]http.HandlerFunc{"PUT": h.authorized(h.setClientActive, access.Admin)}))
	mux.Handle("/api/v1/car-models", h.methods(map[string]http.HandlerFunc{
		"GET":  h.authorized(h.listModels, access.Operator, access.Admin),
		"POST": h.authorized(h.createModel, access.Operator),
	}))
	mux.Handle("/api/v1/car-models/{id}", h.methods(map[string]http.HandlerFunc{
		"GET":    h.authorized(h.getModel, access.Operator, access.Admin),
		"PUT":    h.authorized(h.updateModel, access.Operator),
		"DELETE": h.authorized(h.deleteModel, access.Operator),
	}))
	mux.Handle("/api/v1/cars", h.methods(map[string]http.HandlerFunc{
		"GET":  h.authorized(h.listCars, access.Operator, access.Admin),
		"POST": h.authorized(h.createCar, access.Operator),
	}))
	mux.Handle("/api/v1/cars/{vin}", h.methods(map[string]http.HandlerFunc{
		"GET":    h.authorized(h.getCar, access.Operator, access.Admin),
		"PUT":    h.authorized(h.updateCar, access.Operator),
		"DELETE": h.authorized(h.deleteCar, access.Operator),
	}))
	mux.Handle("/api/v1/tariff-categories", h.methods(map[string]http.HandlerFunc{
		"GET":  h.authorized(h.listCategories),
		"POST": h.authorized(h.createCategory, access.Admin),
	}))
	mux.Handle("/api/v1/tariff-categories/{id}", h.methods(map[string]http.HandlerFunc{
		"GET":    h.authorized(h.getCategory),
		"PUT":    h.authorized(h.updateCategory, access.Admin),
		"DELETE": h.authorized(h.deleteCategory, access.Admin),
	}))
	mux.Handle("/api/v1/tariff-prices", h.methods(map[string]http.HandlerFunc{
		"GET":  h.authorized(h.listPrices, access.Operator, access.Admin),
		"POST": h.authorized(h.createPrice, access.Admin),
	}))
	mux.Handle("/api/v1/tariff-prices/{id}", h.methods(map[string]http.HandlerFunc{
		"GET":    h.authorized(h.getPrice, access.Operator, access.Admin),
		"PUT":    h.authorized(h.updatePrice, access.Admin),
		"DELETE": h.authorized(h.deletePrice, access.Admin),
	}))
	mux.Handle("/api/v1/finish-zones", h.methods(map[string]http.HandlerFunc{
		"GET":  h.authorized(h.listZones),
		"POST": h.authorized(h.createZone, access.Admin),
	}))
	mux.Handle("/api/v1/finish-zones/{id}", h.methods(map[string]http.HandlerFunc{
		"GET":    h.authorized(h.getZone),
		"PUT":    h.authorized(h.updateZone, access.Admin),
		"DELETE": h.authorized(h.deleteZone, access.Admin),
	}))
}
