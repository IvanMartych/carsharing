package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"carsharing/internal/config"
	"carsharing/internal/migrate"
	"carsharing/internal/postgres"
)

func main() {
	if err := run(); err != nil {
		slog.Error("migration command failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 2 || (os.Args[1] != "up" && os.Args[1] != "status") {
		return errors.New("usage: migrate up | status")
	}
	if err := config.LoadEnvFile(".env"); err != nil {
		return err
	}
	cfg, err := config.LoadMigrationDatabase()
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	pool, err := postgres.Open(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()

	if os.Args[1] == "up" {
		applied, err := migrate.Up(ctx, pool)
		if err != nil {
			return err
		}
		for _, migration := range applied {
			logger.Info("migration applied", "version", migration.Version, "name", migration.Name)
		}
		logger.Info("database is up to date", "applied_count", len(applied))
		return nil
	}
	statuses, err := migrate.List(ctx, pool)
	if err != nil {
		return err
	}
	for _, status := range statuses {
		state := "pending"
		if status.AppliedAt != nil {
			state = "applied " + status.AppliedAt.UTC().Format(time.RFC3339)
		}
		if _, err := fmt.Fprintf(os.Stdout, "%03d %-40s %s\n", status.Version, status.Name, state); err != nil {
			return fmt.Errorf("write migration status: %w", err)
		}
	}
	return nil
}
