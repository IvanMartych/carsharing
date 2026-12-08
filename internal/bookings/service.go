package bookings

import (
	"context"
	"errors"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/idempotency"
	"carsharing/internal/postgres"
	"carsharing/internal/validation"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Options struct {
	TTL            time.Duration
	MinimumFuelL   string
	IdempotencyTTL time.Duration
}

type Service struct {
	pool    *pgxpool.Pool
	options Options
	// В рабочем приложении время всегда читает PostgreSQL. В тестах экземпляру
	// можно передать фиксированное время, не ожидая реальных 15 минут.
	now func(context.Context, pgx.Tx) (time.Time, error)
}

func NewService(pool *pgxpool.Pool, options Options) (*Service, error) {
	if pool == nil || options.TTL < time.Second || options.TTL > 24*time.Hour || options.TTL%time.Second != 0 ||
		options.IdempotencyTTL < time.Minute || options.IdempotencyTTL > 7*24*time.Hour || options.IdempotencyTTL%time.Second != 0 ||
		!validation.Milli(options.MinimumFuelL, 1, 200000) {
		return nil, errors.New("bookings require a pool, valid TTLs and a positive fuel threshold up to 200 litres")
	}
	return &Service{pool: pool, options: options, now: operationTime}, nil
}

type Booking struct {
	ID        int64      `json:"id,string"`
	UserID    int64      `json:"user_id,string"`
	CarVIN    string     `json:"car_vin"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt time.Time  `json:"expires_at"`
	Status    string     `json:"status"`
	ClosedAt  *time.Time `json:"closed_at"`
}

type CreateInput struct {
	CarVIN string `json:"car_vin"`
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

func (s *Service) Create(ctx context.Context, actor access.Actor, key string, input CreateInput) (idempotency.Result, error) {
	if err := clientOnly(actor); err != nil {
		return idempotency.Result{}, err
	}
	if !idempotency.ValidKey(key) {
		return idempotency.Result{}, apperr.Validation("Idempotency-Key")
	}
	vin, valid := validation.VIN(input.CarVIN)
	if !valid {
		return idempotency.Result{}, apperr.Validation("car_vin")
	}
	input.CarVIN = vin
	hash, err := idempotency.Fingerprint(input)
	if err != nil {
		return idempotency.Result{}, err
	}
	var result idempotency.Result
	err = postgres.RetryConflict(ctx, func() error {
		return postgres.WithTransaction(ctx, s.pool, actor, func(tx pgx.Tx) error {
			if err := lockClient(ctx, tx, actor.UserID); err != nil {
				return err
			}
			if err := idempotency.Lock(ctx, tx, actor.UserID, "create_booking", key); err != nil {
				return err
			}
			replayTime, err := operationTime(ctx, tx)
			if err != nil {
				return err
			}
			cached, found, err := idempotency.Replay(ctx, tx, actor.UserID, "create_booking", key, hash, replayTime)
			if err != nil {
				return err
			}
			// Для повтора нужны только допуск клиента и его сохранённый результат.
			// Изменившаяся доступность машины не меняет уже выполненную команду.
			if found {
				result = cached
				return nil
			}
			if err := lockCarAndCategory(ctx, tx, vin); err != nil {
				return err
			}
			if err := lockRelevantBookings(ctx, tx, actor.UserID, vin); err != nil {
				return err
			}
			moment, err := s.now(ctx, tx)
			if err != nil {
				return err
			}
			if err := expireRelevant(ctx, tx, actor.UserID, vin, moment); err != nil {
				return err
			}
			if err := checkAvailability(ctx, tx, actor.UserID, vin, moment, s.options.MinimumFuelL); err != nil {
				return err
			}
			booking, err := insertBooking(ctx, tx, actor.UserID, vin, moment, s.options.TTL)
			if err != nil {
				return err
			}
			result, err = idempotency.Save(ctx, tx, actor.UserID, "create_booking", key, hash, moment, s.options.IdempotencyTTL, 201, booking)
			return err
		})
	})
	return result, err
}

func (s *Service) Cancel(ctx context.Context, actor access.Actor, key string, id int64) (idempotency.Result, error) {
	if err := clientOnly(actor); err != nil {
		return idempotency.Result{}, err
	}
	if !idempotency.ValidKey(key) {
		return idempotency.Result{}, apperr.Validation("Idempotency-Key")
	}
	initial, err := s.getOwned(ctx, actor.UserID, id)
	if err != nil {
		return idempotency.Result{}, err
	}
	hash, err := idempotency.Fingerprint(struct {
		BookingID int64 `json:"booking_id,string"`
	}{id})
	if err != nil {
		return idempotency.Result{}, err
	}
	var result idempotency.Result
	var businessError error
	err = postgres.RetryConflict(ctx, func() error {
		businessError = nil
		return postgres.WithTransaction(ctx, s.pool, actor, func(tx pgx.Tx) error {
			if err := lockClient(ctx, tx, actor.UserID); err != nil {
				return err
			}
			if err := idempotency.Lock(ctx, tx, actor.UserID, "cancel_booking", key); err != nil {
				return err
			}
			if err := lockCar(ctx, tx, initial.CarVIN); err != nil {
				return err
			}
			booking, err := lockBooking(ctx, tx, actor.UserID, id)
			if err != nil {
				return err
			}
			moment, err := s.now(ctx, tx)
			if err != nil {
				return err
			}
			cached, found, err := idempotency.Replay(ctx, tx, actor.UserID, "cancel_booking", key, hash, moment)
			if err != nil {
				return err
			}
			if found {
				result = cached
				return nil
			}
			switch {
			case booking.Status == "used":
				return conflict("BOOKING_ALREADY_USED", "Поездка уже начата; бронь нельзя отменить")
			case booking.Status == "expired" || booking.Status == "active" && !booking.ExpiresAt.After(moment):
				if booking.Status == "active" {
					if _, err := closeBooking(ctx, tx, id, "expired", booking.ExpiresAt); err != nil {
						return err
					}
				}
				// Фактическое истечение фиксируется, а ошибка возвращается после COMMIT.
				businessError = conflict("BOOKING_EXPIRED", "Срок брони истёк")
				return nil
			case booking.Status == "active":
				booking, err = closeBooking(ctx, tx, id, "cancelled", moment)
				if err != nil {
					return err
				}
			}
			result, err = idempotency.Save(ctx, tx, actor.UserID, "cancel_booking", key, hash, moment, s.options.IdempotencyTTL, 200, booking)
			return err
		})
	})
	if err != nil {
		return idempotency.Result{}, err
	}
	return result, businessError
}
