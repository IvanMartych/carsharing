package trips

import (
	"context"
	"errors"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/validation"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Options struct {
	MinimumFuelL   string
	IdempotencyTTL time.Duration
}

type Service struct {
	pool    *pgxpool.Pool
	options Options
	// Рабочие часы читают PostgreSQL после блокировок. Замена нужна только
	// для управляемых временных границ в тестах, а не для клиентского времени.
	now func(context.Context, pgx.Tx) (time.Time, error)
}

func NewService(pool *pgxpool.Pool, options Options) (*Service, error) {
	if pool == nil || !validation.Milli(options.MinimumFuelL, 1, 200000) || options.IdempotencyTTL < time.Minute ||
		options.IdempotencyTTL > 7*24*time.Hour || options.IdempotencyTTL%time.Second != 0 {
		return nil, errors.New("trips require a pool, valid fuel threshold and idempotency TTL")
	}
	return &Service{pool: pool, options: options, now: operationTime}, nil
}

func clientOnly(actor access.Actor) error {
	if actor.UserID <= 0 || actor.Role != access.Client {
		return apperr.Denied()
	}
	return nil
}

func conflict(code, message string) error {
	return &apperr.Error{Kind: apperr.Conflict, Code: code, Message: message}
}

func (s *Service) Get(ctx context.Context, actor access.Actor, id int64) (Trip, error) {
	if err := clientOnly(actor); err != nil {
		return Trip{}, err
	}
	return readOwnedTrip(ctx, s.pool, actor.UserID, id)
}

func (s *Service) Current(ctx context.Context, actor access.Actor) (Current, error) {
	if err := clientOnly(actor); err != nil {
		return Current{}, err
	}
	return s.readCurrent(ctx, actor.UserID)
}
