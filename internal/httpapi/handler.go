package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"carsharing/api"
	"carsharing/internal/accounts"
	"carsharing/internal/bookings"
	"carsharing/internal/catalog"
	"carsharing/internal/reports"
	"carsharing/internal/trips"
	"carsharing/web"
)

// DatabasePinger — граница проверки готовности; её реализует настоящий пул PostgreSQL.
type DatabasePinger interface {
	Ping(context.Context) error
}

type handler struct {
	reports        *reports.Service
	logger         *slog.Logger
	database       DatabasePinger
	pingTimeout    time.Duration
	accounts       *accounts.Service
	catalog        *catalog.Service
	bookings       *bookings.Service
	trips          *trips.Service
	sessionTTL     time.Duration
	cookieSecure   bool
	requestTimeout time.Duration
}

type ApplicationServices struct {
	Reports        *reports.Service
	Accounts       *accounts.Service
	Catalog        *catalog.Service
	Bookings       *bookings.Service
	Trips          *trips.Service
	SessionTTL     time.Duration
	CookieSecure   bool
	RequestTimeout time.Duration
}

func NewHandler(logger *slog.Logger, database DatabasePinger, pingTimeout time.Duration) (http.Handler, error) {
	return newHandler(logger, database, pingTimeout, nil)
}

func NewApplicationHandler(logger *slog.Logger, database DatabasePinger, pingTimeout time.Duration, services ApplicationServices) (http.Handler, error) {
	if services.Accounts == nil || services.Catalog == nil || services.Bookings == nil || services.Trips == nil || services.Reports == nil || services.SessionTTL <= 0 || services.RequestTimeout <= 0 {
		return nil, errors.New("application HTTP handler requires account, catalog, booking, trip and report services and positive timeouts")
	}
	return newHandler(logger, database, pingTimeout, &services)
}

func newHandler(logger *slog.Logger, database DatabasePinger, pingTimeout time.Duration, services *ApplicationServices) (http.Handler, error) {
	if logger == nil || database == nil {
		return nil, errors.New("HTTP handler requires a logger and database")
	}
	if pingTimeout <= 0 {
		return nil, errors.New("database ping timeout must be positive")
	}
	h := &handler{logger: logger, database: database, pingTimeout: pingTimeout}
	h.requestTimeout = 10 * time.Second
	if services != nil {
		h.accounts, h.catalog = services.Accounts, services.Catalog
		h.bookings = services.Bookings
		h.trips = services.Trips
		h.reports = services.Reports
		h.sessionTTL, h.cookieSecure, h.requestTimeout = services.SessionTTL, services.CookieSecure, services.RequestTimeout
	}
	mux := http.NewServeMux()
	mux.Handle("/healthz", h.readOnly(http.HandlerFunc(h.liveness)))
	mux.Handle("/readyz", h.readOnly(http.HandlerFunc(h.readiness)))
	mux.Handle("/api/v1", h.readOnly(http.HandlerFunc(h.index)))
	mux.Handle("/openapi.yaml", h.readOnly(api.Handler()))
	if services != nil {
		h.registerApplicationRoutes(mux)
	}
	if services != nil {
		mux.Handle("/", web.Handler())
	} else {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/" {
				h.writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Запрошенный ресурс не найден")
				return
			}
			h.readOnly(http.HandlerFunc(h.index)).ServeHTTP(w, r)
		})
	}
	return h.observeRequests(h.protectRequests(mux)), nil
}

func (h *handler) index(w http.ResponseWriter, r *http.Request) {
	h.writeJSON(w, r, http.StatusOK, struct {
		Service string `json:"service"`
		API     string `json:"api"`
		Health  string `json:"health"`
		Ready   string `json:"ready"`
		OpenAPI string `json:"openapi"`
	}{
		Service: "carsharing",
		API:     "/api/v1",
		Health:  "/healthz",
		Ready:   "/readyz",
		OpenAPI: "/openapi.yaml",
	})
}

func (h *handler) readOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			h.writeError(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Метод запроса не поддерживается")
			return
		}
		next.ServeHTTP(w, r)
	})
}
