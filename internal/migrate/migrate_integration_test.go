package migrate

import (
	"context"
	"os"
	"testing"
	"time"

	"carsharing/internal/config"
	"carsharing/internal/postgres"
)

func TestRepeatedMigrationRunIntegration(t *testing.T) {
	if os.Getenv("RUN_MIGRATION_TESTS") != "1" {
		t.Skip("set RUN_MIGRATION_TESTS=1 to apply and check migrations with a migration login")
	}
	if err := config.LoadEnvFile("../../.env"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadMigrationDatabase()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := postgres.Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := Up(ctx, pool); err != nil {
		t.Fatal(err)
	}
	repeated, err := Up(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if len(repeated) != 0 {
		t.Fatal("already applied migrations were executed again")
	}
	statuses, err := List(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range statuses {
		if status.AppliedAt == nil {
			t.Fatalf("migration %s is still pending", status.Name)
		}
	}
}
