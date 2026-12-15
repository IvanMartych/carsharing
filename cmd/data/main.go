package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"carsharing/internal/config"
	"carsharing/internal/dataset"
	"carsharing/internal/postgres"
)

func main() {
	if err := run(); err != nil {
		slog.Error("load dataset", "error", err)
		os.Exit(1)
	}
}

func run() error {
	profile := flag.String("profile", "demo", "control, demo or large")
	count := flag.Int("trips", 0, "number of completed trips")
	seed := flag.Int64("seed", 42, "deterministic business data seed")
	anchor := flag.String("anchor", "2026-11-28T00:00:00Z", "UTC anchor date")
	output := flag.String("sql-file", "", "write SQL without connecting; contains password hashes")
	flag.Parse()
	if err := config.LoadEnvFile(".env"); err != nil {
		return err
	}
	if *count == 0 {
		*count = 1000
		if *profile == "large" {
			*count = 32000
		}
	}
	if *profile == "control" {
		*count = 4
	}
	date, err := time.Parse(time.RFC3339, *anchor)
	if err != nil {
		return fmt.Errorf("invalid anchor date")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	script, err := dataset.SQL(ctx, dataset.Options{Profile: *profile, Trips: *count, Seed: *seed, Anchor: date}, dataset.CredentialsFromEnvironment())
	if err != nil {
		return err
	}
	if *output != "" {
		return os.WriteFile(*output, []byte(script), 0600)
	}
	cfg, err := config.LoadMigrationDatabase()
	if err != nil {
		return err
	}
	pool, err := postgres.Open(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	connection, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer connection.Release()
	if _, err := connection.Exec(ctx, script); err != nil {
		rollbackCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, rollbackErr := connection.Exec(rollbackCtx, "ROLLBACK"); rollbackErr != nil {
			return errors.Join(err, rollbackErr)
		}
		return err
	}
	slog.Info("dataset loaded", "profile", *profile, "completed_trips", *count)
	return nil
}
