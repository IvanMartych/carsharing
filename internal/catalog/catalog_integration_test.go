package catalog

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"carsharing/internal/config"
	"carsharing/internal/postgres"

	"github.com/jackc/pgx/v5"
)

func TestCatalogSQLIntegration(t *testing.T) {
	if os.Getenv("RUN_DB_TESTS") != "1" {
		t.Skip("set RUN_DB_TESTS=1 to check tariff schedule and catalog SQL against PostgreSQL")
	}
	if err := config.LoadEnvFile("../../.env"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := postgres.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		rollbackCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if err := tx.Rollback(rollbackCtx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Errorf("rollback catalog fixtures: %v", err)
		}
	}()
	checks, err := os.ReadFile("testdata/catalog_checks.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, string(checks)); err != nil {
		t.Fatalf("catalog SQL checks: %v", err)
	}
}
