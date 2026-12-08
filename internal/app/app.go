package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"carsharing/internal/accounts"
	"carsharing/internal/bookings"
	"carsharing/internal/catalog"
	"carsharing/internal/config"
	"carsharing/internal/httpapi"
	"carsharing/internal/postgres"
	"carsharing/internal/reports"
	"carsharing/internal/trips"
)

func Run(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	if logger == nil {
		return errors.New("application requires a logger")
	}
	pool, err := postgres.Open(ctx, cfg.Database)
	if err != nil {
		return err
	}
	defer pool.Close()
	logger.Info("PostgreSQL connection established")

	accountService, err := accounts.NewService(ctx, pool, cfg.Auth.SessionTTL)
	if err != nil {
		return err
	}
	catalogService, err := catalog.NewService(pool, catalog.Options{RefuelDelay: cfg.RefuelDelay, IdempotencyTTL: cfg.Bookings.IdempotencyTTL})
	if err != nil {
		return err
	}
	bookingService, err := bookings.NewService(pool, bookings.Options{
		TTL: cfg.Bookings.TTL, MinimumFuelL: cfg.Bookings.MinimumFuelL, IdempotencyTTL: cfg.Bookings.IdempotencyTTL,
	})
	if err != nil {
		return err
	}
	tripService, err := trips.NewService(pool, trips.Options{MinimumFuelL: cfg.Bookings.MinimumFuelL, IdempotencyTTL: cfg.Bookings.IdempotencyTTL})
	if err != nil {
		return err
	}
	reportService, err := reports.NewService(pool)
	if err != nil {
		return err
	}
	handler, err := httpapi.NewApplicationHandler(logger, pool, cfg.Database.PingTimeout, httpapi.ApplicationServices{
		Reports: reportService, Accounts: accountService, Catalog: catalogService, Bookings: bookingService, Trips: tripService,
		SessionTTL: cfg.Auth.SessionTTL, CookieSecure: cfg.Auth.CookieSecure, RequestTimeout: cfg.HTTP.RequestTimeout,
	})
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", cfg.HTTP.Address)
	if err != nil {
		return fmt.Errorf("listen for HTTP: %w", err)
	}
	workerCtx, stopWorker := context.WithCancel(ctx)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		if err := bookingService.RunCleanup(workerCtx, logger, cfg.Bookings.CleanupInterval, cfg.Bookings.CleanupBatchSize); err != nil {
			logger.Error("start booking cleanup", "error", err)
		}
	}()
	defer func() { stopWorker(); <-workerDone }()

	server := &http.Server{
		Addr:              cfg.HTTP.Address,
		Handler:           handler,
		ReadHeaderTimeout: cfg.HTTP.ReadHeaderTimeout,
		ReadTimeout:       cfg.HTTP.ReadTimeout,
		WriteTimeout:      cfg.HTTP.WriteTimeout,
		IdleTimeout:       cfg.HTTP.IdleTimeout,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
	return serveHTTP(ctx, server, listener, cfg.HTTP.ShutdownTimeout, logger)
}
