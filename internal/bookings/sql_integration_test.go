package bookings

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

func TestBookingSQLIntegration(t *testing.T) {
	if os.Getenv("RUN_DB_TESTS") != "1" {
		t.Skip("set RUN_DB_TESTS=1 to check booking constraints against PostgreSQL")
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
			t.Errorf("rollback booking fixtures: %v", err)
		}
	}()
	checks, err := os.ReadFile("testdata/booking_checks.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, string(checks)); err != nil {
		t.Fatal(err)
	}
	searchChecks, err := os.ReadFile("testdata/search_checks.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "PREPARE stage5_search_count AS "+availableCarsSQL+" SELECT count(*) FROM eligible;\n"+string(searchChecks)+"\nDEALLOCATE stage5_search_count;"); err != nil {
		t.Fatal(err)
	}
}
