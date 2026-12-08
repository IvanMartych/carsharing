package config

import (
	"errors"
	"strconv"
	"time"

	"carsharing/internal/validation"
)

type Bookings struct {
	TTL              time.Duration
	MinimumFuelL     string
	IdempotencyTTL   time.Duration
	CleanupInterval  time.Duration
	CleanupBatchSize int
}

func loadBookings() (Bookings, error) {
	cfg := Bookings{MinimumFuelL: stringFromEnv("BOOKING_MINIMUM_FUEL_L", "5.000")}
	if !validation.Milli(cfg.MinimumFuelL, 1, 200000) {
		return Bookings{}, errors.New("BOOKING_MINIMUM_FUEL_L must be a decimal string greater than 0 and at most 200")
	}
	for _, setting := range []struct {
		name               string
		fallback, min, max time.Duration
		target             *time.Duration
	}{
		{"BOOKING_TTL", 15 * time.Minute, time.Second, 24 * time.Hour, &cfg.TTL},
		{"IDEMPOTENCY_TTL", 24 * time.Hour, time.Minute, 7 * 24 * time.Hour, &cfg.IdempotencyTTL},
		{"BOOKING_CLEANUP_INTERVAL", 30 * time.Second, time.Second, time.Hour, &cfg.CleanupInterval},
	} {
		value, err := durationFromEnv(setting.name, setting.fallback)
		if err != nil || value < setting.min || value > setting.max || value%time.Second != 0 {
			return Bookings{}, errors.New(setting.name + " must contain whole seconds within the allowed range")
		}
		*setting.target = value
	}
	// Этот отдельный предел не связан с размером пула соединений.
	value, err := strconv.Atoi(stringFromEnv("BOOKING_CLEANUP_BATCH_SIZE", "100"))
	if err != nil || value < 1 || value > 1000 {
		return Bookings{}, errors.New("BOOKING_CLEANUP_BATCH_SIZE must be between 1 and 1000")
	}
	cfg.CleanupBatchSize = value
	return cfg, nil
}
