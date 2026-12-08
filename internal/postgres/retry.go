package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// RetryConflict повторяет целую операцию только после подтверждённого отката БД.
// Ошибка сети при COMMIT сюда не входит: её результат может быть неопределённым.
func RetryConflict(ctx context.Context, operation func() error) error {
	for attempt := 0; attempt < 3; attempt++ {
		err := operation()
		var database *pgconn.PgError
		if !errors.As(err, &database) || (database.Code != "40001" && database.Code != "40P01") || attempt == 2 {
			return err
		}
		timer := time.NewTimer(time.Duration(attempt+1) * 20 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return nil
}
