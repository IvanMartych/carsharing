package catalog

import (
	"context"
	"strings"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/idempotency"
	"carsharing/internal/postgres"
	"carsharing/internal/validation"

	"github.com/jackc/pgx/v5"
)

type RefuelInput struct {
	FuelL string `json:"fuel_l"`
}

func normalizeRefuelFuel(value string) (string, error) {
	if !validation.Milli(value, 0, 200000) {
		return "", apperr.Validation("fuel_l")
	}
	whole, fraction, _ := strings.Cut(value, ".")
	// Каноническая запись нужна для отпечатка: 05.0 и 5.000 — одна команда.
	whole = strings.TrimLeft(whole, "0")
	if whole == "" {
		whole = "0"
	}
	return whole + "." + fraction + strings.Repeat("0", 3-len(fraction)), nil
}

func (s *Service) Refuel(ctx context.Context, actor access.Actor, key, vin string, input RefuelInput) (idempotency.Result, error) {
	if actor.UserID <= 0 || actor.Role != access.Operator {
		return idempotency.Result{}, apperr.Denied()
	}
	if !idempotency.ValidKey(key) {
		return idempotency.Result{}, apperr.Validation("Idempotency-Key")
	}
	normalVIN, valid := validation.VIN(vin)
	if !valid {
		return idempotency.Result{}, apperr.Validation("vin")
	}
	fuel, err := normalizeRefuelFuel(input.FuelL)
	if err != nil {
		return idempotency.Result{}, err
	}
	hash, err := idempotency.Fingerprint(struct {
		VIN   string `json:"vin"`
		FuelL string `json:"fuel_l"`
	}{normalVIN, fuel})
	if err != nil {
		return idempotency.Result{}, err
	}
	var result idempotency.Result
	err = postgres.RetryConflict(ctx, func() error {
		return postgres.WithTransaction(ctx, s.store.pool, actor, func(tx pgx.Tx) error {
			if err := lockRefuelOperator(ctx, tx, actor.UserID); err != nil {
				return err
			}
			if err := idempotency.Lock(ctx, tx, actor.UserID, "refuel_car", key); err != nil {
				return err
			}
			replayTime, err := refuelTime(ctx, tx)
			if err != nil {
				return err
			}
			cached, found, err := idempotency.Replay(ctx, tx, actor.UserID, "refuel_car", key, hash, replayTime)
			if err != nil {
				return err
			}
			if found {
				result = cached
				return nil
			}
			if err := lockRefuelCar(ctx, tx, normalVIN); err != nil {
				return err
			}
			moment, err := s.now(ctx, tx)
			if err != nil {
				return err
			}
			if err := checkRefuelAvailability(ctx, tx, normalVIN, moment); err != nil {
				return err
			}
			car, err := applyRefuel(ctx, tx, normalVIN, fuel, moment, s.options.RefuelDelay)
			if err != nil {
				return err
			}
			result, err = idempotency.Save(ctx, tx, actor.UserID, "refuel_car", key, hash, moment, s.options.IdempotencyTTL, 200, car)
			return err
		})
	})
	return result, err
}
