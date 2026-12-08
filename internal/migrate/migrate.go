package migrate

import (
	"context"
	"errors"
	"fmt"
	"time"

	"carsharing/migrations"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const migrationLockID int64 = 773421116

type Status struct {
	Version   int
	Name      string
	Checksum  string
	AppliedAt *time.Time
}

// Up применяет все новые файлы одной транзакцией вместе с журналом версий.
func Up(ctx context.Context, pool *pgxpool.Pool) (applied []migrations.Migration, err error) {
	available, err := migrations.Load()
	if err != nil {
		return nil, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin migrations: %w", err)
	}
	defer rollback(tx, &err)
	if err := useOwner(ctx, tx); err != nil {
		return nil, err
	}
	// Блокировка освобождается самой БД при COMMIT или ROLLBACK, даже при отмене запроса.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", migrationLockID); err != nil {
		return nil, fmt.Errorf("lock migrations: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS public.schema_migrations (
			version integer CONSTRAINT schema_migrations_pk PRIMARY KEY,
			name text NOT NULL CONSTRAINT schema_migrations_name_unique UNIQUE,
			checksum text NOT NULL,
			applied_at timestamptz NOT NULL DEFAULT clock_timestamp(),
			CONSTRAINT schema_migrations_version_positive CHECK (version > 0),
			CONSTRAINT schema_migrations_checksum_format CHECK (checksum ~ '^[0-9a-f]{64}$')
		)
	`); err != nil {
		return nil, fmt.Errorf("create migration history: %w", err)
	}
	history, err := readHistory(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := validateHistory(available, history); err != nil {
		return nil, err
	}
	for _, migration := range available[len(history):] {
		// SQL встроен в бинарный файл; параметры пользователей сюда не подставляются.
		if _, err := tx.Exec(ctx, migration.SQL); err != nil {
			return nil, fmt.Errorf("apply migration %s: %w", migration.Name, err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.schema_migrations (version, name, checksum)
			VALUES ($1, $2, $3)
		`, migration.Version, migration.Name, migration.Checksum); err != nil {
			return nil, fmt.Errorf("record migration %s: %w", migration.Name, err)
		}
		applied = append(applied, migration)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit migrations: %w", err)
	}
	return applied, nil
}

// List не создаёт таблицу версий: до первого up все встроенные миграции ожидают применения.
func List(ctx context.Context, pool *pgxpool.Pool) (result []Status, err error) {
	available, err := migrations.Load()
	if err != nil {
		return nil, err
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("begin migration status: %w", err)
	}
	defer rollback(tx, &err)
	if err := useOwner(ctx, tx); err != nil {
		return nil, err
	}
	var tableExists bool
	if err := tx.QueryRow(ctx, "SELECT to_regclass('public.schema_migrations') IS NOT NULL").Scan(&tableExists); err != nil {
		return nil, fmt.Errorf("check migration history: %w", err)
	}
	var history []Status
	if tableExists {
		history, err = readHistory(ctx, tx)
		if err != nil {
			return nil, err
		}
	}
	if err := validateHistory(available, history); err != nil {
		return nil, err
	}
	for index, migration := range available {
		status := Status{Version: migration.Version, Name: migration.Name, Checksum: migration.Checksum}
		if index < len(history) {
			status.AppliedAt = history[index].AppliedAt
		}
		result = append(result, status)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("finish migration status: %w", err)
	}
	return result, nil
}

func useOwner(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE carsharing_owner"); err != nil {
		return fmt.Errorf("assume schema owner role; prepare the migration login with bootstrap SQL first: %w", err)
	}
	if _, err := tx.Exec(ctx, "SET LOCAL search_path = public, pg_catalog"); err != nil {
		return fmt.Errorf("set migration search path: %w", err)
	}
	return nil
}

func readHistory(ctx context.Context, tx pgx.Tx) ([]Status, error) {
	rows, err := tx.Query(ctx, "SELECT version, name, checksum, applied_at FROM public.schema_migrations ORDER BY version")
	if err != nil {
		return nil, fmt.Errorf("read migration history: %w", err)
	}
	defer rows.Close()
	var history []Status
	for rows.Next() {
		var status Status
		if err := rows.Scan(&status.Version, &status.Name, &status.Checksum, &status.AppliedAt); err != nil {
			return nil, fmt.Errorf("decode migration history: %w", err)
		}
		history = append(history, status)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate migration history: %w", err)
	}
	return history, nil
}

func validateHistory(available []migrations.Migration, history []Status) error {
	if len(history) > len(available) {
		return errors.New("database contains migrations absent from this application version")
	}
	for index, applied := range history {
		expected := available[index]
		if applied.Version != expected.Version || applied.Name != expected.Name || applied.Checksum != expected.Checksum {
			return fmt.Errorf("migration history differs at version %d; restore the original applied file instead of editing it", applied.Version)
		}
	}
	return nil
}

func rollback(tx pgx.Tx, result *error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		*result = errors.Join(*result, fmt.Errorf("rollback migrations: %w", err))
	}
}
