package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"carsharing/internal/access"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// WithTransaction фиксирует действие и аудит вместе; callback явно задаёт порядок SQL-операций.
func WithTransaction(ctx context.Context, pool *pgxpool.Pool, actor access.Actor, action func(pgx.Tx) error) (err error) {
	// После ожидания блокировок следующие SQL-команды должны видеть новый снимок,
	// независимо от default_transaction_isolation во внешней PostgreSQL.
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return fmt.Errorf("begin operation: %w", err)
	}
	defer func() {
		rollbackCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if rollbackErr := tx.Rollback(rollbackCtx); rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			err = errors.Join(err, fmt.Errorf("rollback operation: %w", rollbackErr))
		}
	}()
	if actor.UserID > 0 || actor.RequestID != "" {
		userID := ""
		if actor.UserID > 0 {
			userID = fmt.Sprint(actor.UserID)
		}
		if _, err := tx.Exec(ctx, `
			SELECT set_config('carsharing.actor_user_id', $1, true),
			       set_config('carsharing.request_id', $2, true)
		`, userID, actor.RequestID); err != nil {
			return fmt.Errorf("set audit context: %w", err)
		}
	}
	if err := action(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit operation: %w", err)
	}
	return nil
}
