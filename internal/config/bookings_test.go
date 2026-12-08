package config

import (
	"strings"
	"testing"
	"time"
)

func TestBookingConfiguration(t *testing.T) {
	setDefaultEnvironment(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Bookings.TTL != 15*time.Minute || cfg.Bookings.MinimumFuelL != "5.000" || cfg.Bookings.CleanupBatchSize != 100 || cfg.Bookings.IdempotencyTTL != 24*time.Hour {
		t.Fatal("unexpected booking defaults")
	}
	for name, value := range map[string]string{
		"BOOKING_TTL": "0.5s", "BOOKING_MINIMUM_FUEL_L": "NaN", "IDEMPOTENCY_TTL": "169h", "BOOKING_CLEANUP_INTERVAL": "0s", "BOOKING_CLEANUP_BATCH_SIZE": "1001",
	} {
		t.Run(name, func(t *testing.T) {
			setDefaultEnvironment(t)
			t.Setenv(name, value)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("invalid %s accepted: %v", name, err)
			}
		})
	}
}
