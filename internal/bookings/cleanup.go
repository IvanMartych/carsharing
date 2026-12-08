package bookings

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/postgres"

	"github.com/jackc/pgx/v5"
)

type CleanupResult struct {
	ExpiredBookings int64
	RemovedResults  int64
}

func (s *Service) Cleanup(ctx context.Context, limit int) (CleanupResult, error) {
	if limit < 1 || limit > 1000 {
		return CleanupResult{}, errors.New("cleanup batch size must be between 1 and 1000")
	}
	var result CleanupResult
	err := postgres.WithTransaction(ctx, s.pool, access.Actor{RequestID: "booking-expiration"}, func(tx pgx.Tx) error {
		moment, err := s.now(ctx, tx)
		if err != nil {
			return err
		}
		closed, err := tx.Exec(ctx, `
			WITH stale AS MATERIALIZED (
				SELECT id FROM public.bookings WHERE status='active' AND expires_at<=$1
				ORDER BY id LIMIT $2 FOR UPDATE SKIP LOCKED
			)
			UPDATE public.bookings b SET status='expired',closed_at=b.expires_at
			FROM stale WHERE b.id=stale.id AND b.status='active' AND b.expires_at<=$1
		`, moment, limit)
		if err != nil {
			return err
		}
		removed, err := tx.Exec(ctx, `
			WITH stale AS MATERIALIZED (
				SELECT id FROM public.idempotency_records WHERE expires_at<=$1
				ORDER BY id LIMIT $2 FOR UPDATE SKIP LOCKED
			)
			DELETE FROM public.idempotency_records r USING stale WHERE r.id=stale.id
		`, moment, limit)
		if err != nil {
			return err
		}
		result = CleanupResult{ExpiredBookings: closed.RowsAffected(), RemovedResults: removed.RowsAffected()}
		return nil
	})
	return result, err
}

// RunCleanup обслуживает небольшую порцию за проход и завершается по контексту.
// SKIP LOCKED позволяет нескольким экземплярам приложения работать одновременно.
func (s *Service) RunCleanup(ctx context.Context, logger *slog.Logger, interval time.Duration, batchSize int) error {
	if logger == nil || interval < time.Second || batchSize < 1 || batchSize > 1000 {
		return errors.New("invalid booking cleanup settings")
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return nil
		}
		batchCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		result, err := s.Cleanup(batchCtx, batchSize)
		cancel()
		if err != nil && ctx.Err() == nil {
			logger.Warn("booking cleanup failed", "error", err)
		}
		if err == nil && (result.ExpiredBookings > 0 || result.RemovedResults > 0) {
			logger.Info("booking cleanup completed", "expired_bookings", result.ExpiredBookings, "removed_results", result.RemovedResults)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
