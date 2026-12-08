package trips

import (
	"context"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/idempotency"
	"carsharing/internal/postgres"

	"github.com/jackc/pgx/v5"
)

func (s *Service) Start(ctx context.Context, actor access.Actor, key string, bookingID int64) (idempotency.Result, error) {
	if err := clientOnly(actor); err != nil {
		return idempotency.Result{}, err
	}
	if !idempotency.ValidKey(key) {
		return idempotency.Result{}, apperr.Validation("Idempotency-Key")
	}
	if bookingID <= 0 {
		return idempotency.Result{}, apperr.Validation("id")
	}
	initial, err := readOwnedBooking(ctx, s.pool, actor.UserID, bookingID)
	if err != nil {
		return idempotency.Result{}, err
	}
	hash, err := idempotency.Fingerprint(struct {
		BookingID int64 `json:"booking_id,string"`
	}{bookingID})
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
			if err := idempotency.Lock(ctx, tx, actor.UserID, "start_trip", key); err != nil {
				return err
			}
			replayTime, err := operationTime(ctx, tx)
			if err != nil {
				return err
			}
			cached, found, err := idempotency.Replay(ctx, tx, actor.UserID, "start_trip", key, hash, replayTime)
			if err != nil {
				return err
			}
			if found {
				result = cached
				return nil
			}
			if err := lockCarAndCategory(ctx, tx, initial.CarVIN); err != nil {
				return err
			}
			booking, err := lockBooking(ctx, tx, actor.UserID, bookingID)
			if err != nil {
				return err
			}
			existingTrip, err := lockTripForBooking(ctx, tx, bookingID)
			if err != nil {
				return err
			}
			moment, err := s.now(ctx, tx)
			if err != nil {
				return err
			}
			status := 201
			tripID := existingTrip
			switch {
			case existingTrip != 0:
				status = 200
			case booking.Status == "expired" || booking.Status == "active" && !booking.ExpiresAt.After(moment):
				if booking.Status == "active" {
					if err := expireBooking(ctx, tx, bookingID); err != nil {
						return err
					}
				}
				businessError = conflict("BOOKING_EXPIRED", "Срок брони истёк")
				return nil
			case booking.Status != "active":
				return conflict("BOOKING_NOT_ACTIVE", "Эта бронь уже закрыта")
			default:
				priceID, err := chooseStartPrice(ctx, tx, actor.UserID, bookingID, initial.CarVIN, moment, s.options.MinimumFuelL)
				if err != nil {
					return err
				}
				if err := useBooking(ctx, tx, bookingID, moment); err != nil {
					return err
				}
				tripID, err = insertTrip(ctx, tx, bookingID, priceID, initial.CarVIN, moment)
				if err != nil {
					return err
				}
			}
			trip, err := readOwnedTrip(ctx, tx, actor.UserID, tripID)
			if err != nil {
				return err
			}
			result, err = idempotency.Save(ctx, tx, actor.UserID, "start_trip", key, hash, moment, s.options.IdempotencyTTL, status, trip)
			return err
		})
	})
	if err != nil {
		return idempotency.Result{}, err
	}
	return result, businessError
}
