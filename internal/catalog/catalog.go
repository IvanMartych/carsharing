package catalog

import (
	"context"
	"errors"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/paging"
	"carsharing/internal/postgres"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	store   *store
	options Options
	now     func(context.Context, pgx.Tx) (time.Time, error)
}

type Options struct {
	RefuelDelay    time.Duration
	IdempotencyTTL time.Duration
}

type store struct{ pool *pgxpool.Pool }

func NewService(pool *pgxpool.Pool, options Options) (*Service, error) {
	if pool == nil || options.RefuelDelay < time.Second || options.RefuelDelay > 7*24*time.Hour || options.RefuelDelay%time.Second != 0 ||
		options.IdempotencyTTL < time.Minute || options.IdempotencyTTL > 7*24*time.Hour || options.IdempotencyTTL%time.Second != 0 {
		return nil, errors.New("catalog requires a PostgreSQL pool and valid refuel/idempotency durations")
	}
	return &Service{store: &store{pool: pool}, options: options, now: refuelTime}, nil
}

type ActiveFilter struct {
	paging.Query
	IsActive   *bool
	clientOnly bool
}

func (s *Service) withWriteTransaction(ctx context.Context, actor access.Actor, role access.Role, action func(pgx.Tx) error) error {
	return postgres.WithTransaction(ctx, s.store.pool, actor, func(tx pgx.Tx) error {
		if err := access.RequireRole(ctx, tx, actor, role); err != nil {
			return err
		}
		return action(tx)
	})
}

func requireRead(actor access.Actor, roles ...access.Role) error {
	if !access.Allowed(actor.Role, roles...) {
		return apperr.Denied()
	}
	return nil
}
