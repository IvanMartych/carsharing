package trips

import (
	"context"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/idempotency"
	"carsharing/internal/postgres"

	"github.com/jackc/pgx/v5"
)

func (s *Service) Finish(ctx context.Context, actor access.Actor, key string, id int64, input FinishInput) (idempotency.Result, error) {
	if err := clientOnly(actor); err != nil {
		return idempotency.Result{}, err
	}
	if !idempotency.ValidKey(key) {
		return idempotency.Result{}, apperr.Validation("Idempotency-Key")
	}
	command, err := input.normalize(id)
	if err != nil {
		return idempotency.Result{}, err
	}
	initial, err := readOwnedTrip(ctx, s.pool, actor.UserID, id)
	if err != nil {
		return idempotency.Result{}, err
	}
	hash, err := idempotency.Fingerprint(command)
	if err != nil {
		return idempotency.Result{}, err
	}
	var result idempotency.Result
	err = postgres.RetryConflict(ctx, func() error {
		return postgres.WithTransaction(ctx, s.pool, actor, func(tx pgx.Tx) error {
			if err := lockClient(ctx, tx, actor.UserID); err != nil {
				return err
			}
			if err := idempotency.Lock(ctx, tx, actor.UserID, "finish_trip", key); err != nil {
				return err
			}
			replayTime, err := operationTime(ctx, tx)
			if err != nil {
				return err
			}
			cached, found, err := idempotency.Replay(ctx, tx, actor.UserID, "finish_trip", key, hash, replayTime)
			if err != nil {
				return err
			}
			if found {
				result = cached
				return nil
			}
			if err := lockCarModel(ctx, tx, initial.CarVIN); err != nil {
				return err
			}
			if err := lockCar(ctx, tx, initial.CarVIN); err != nil {
				return err
			}
			// Зона берётся раньше брони/поездки. Повтор завершённой поездки не зависит
			// от последующего отключения зоны: её исторический результат уже сохранён.
			latest, err := readOwnedTrip(ctx, tx, actor.UserID, id)
			if err != nil {
				return err
			}
			var zoneID int64
			if latest.EndedAt == nil {
				zoneID, err = lockFinishZone(ctx, tx, command)
				if err != nil {
					return err
				}
			}
			if _, err := lockBooking(ctx, tx, actor.UserID, initial.BookingID); err != nil {
				return err
			}
			if err := lockTrip(ctx, tx, id); err != nil {
				return err
			}
			trip, err := readOwnedTrip(ctx, tx, actor.UserID, id)
			if err != nil {
				return err
			}
			moment, err := s.now(ctx, tx)
			if err != nil {
				return err
			}
			if trip.EndedAt != nil {
				if !command.matches(trip) {
					return conflict("TRIP_ALREADY_FINISHED", "Поездка уже завершена в другой точке")
				}
			} else {
				if zoneID == 0 {
					return conflict("OUTSIDE_FINISH_ZONE", "Завершить поездку можно только внутри действующей зоны")
				}
				if moment.Before(trip.StartedAt) {
					return conflict("TRIP_TIME_CONFLICT", "Время завершения предшествует началу поездки")
				}
				calculation, err := calculateFinish(ctx, tx, id, command, moment)
				if err != nil {
					return err
				}
				if !calculation.FuelSufficient {
					return conflict("INSUFFICIENT_FUEL", "Недостаточно топлива для выбранной конечной точки")
				}
				if err := finishTrip(ctx, tx, id, zoneID, command, moment, calculation); err != nil {
					return err
				}
				if err := updateFinishedCar(ctx, tx, id); err != nil {
					return err
				}
				if err := insertPayment(ctx, tx, id); err != nil {
					return err
				}
				trip, err = readOwnedTrip(ctx, tx, actor.UserID, id)
				if err != nil {
					return err
				}
			}
			result, err = idempotency.Save(ctx, tx, actor.UserID, "finish_trip", key, hash, moment, s.options.IdempotencyTTL, 200, trip)
			return err
		})
	})
	return result, err
}
