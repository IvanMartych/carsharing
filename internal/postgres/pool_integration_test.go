package postgres

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"carsharing/internal/config"

	"github.com/joho/godotenv"
)

func TestConnectionIntegration(t *testing.T) {
	if os.Getenv("RUN_DB_TESTS") != "1" {
		t.Skip("set RUN_DB_TESTS=1 to check a real PostgreSQL instance")
	}
	if err := godotenv.Load("../../.env"); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal("cannot load local test configuration")
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var currentUser, timezone string
	var superuser, createDatabase, createRole, createSchema, createTable bool
	err = pool.QueryRow(ctx, `
		SELECT
			current_user,
			current_setting('timezone'),
			rolsuper,
			rolcreatedb,
			rolcreaterole,
			has_database_privilege(current_user, current_database(), 'CREATE'),
			has_schema_privilege(current_user, 'public', 'CREATE')
		FROM pg_roles
		WHERE rolname = current_user
	`).Scan(&currentUser, &timezone, &superuser, &createDatabase, &createRole, &createSchema, &createTable)
	if err != nil {
		t.Fatal(err)
	}
	if currentUser != cfg.Database.User || timezone != "UTC" {
		t.Fatalf("unexpected connection context: user %s, timezone %s", currentUser, timezone)
	}
	if superuser || createDatabase || createRole || createSchema || createTable {
		t.Fatal("application role has excessive privileges")
	}
}
