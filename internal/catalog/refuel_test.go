package catalog

import (
	"context"
	"testing"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
)

func TestRefuelFingerprintUsesCanonicalFuel(t *testing.T) {
	for _, value := range []string{"5", "05.0", "00005.000"} {
		normalized, err := normalizeRefuelFuel(value)
		if err != nil || normalized != "5.000" {
			t.Fatalf("fuel normalization failed: %q", value)
		}
	}
	for _, value := range []string{"NaN", "-1", "200.001", "5.0001"} {
		if _, err := normalizeRefuelFuel(value); err == nil {
			t.Fatalf("invalid fuel accepted: %q", value)
		}
	}
}

func TestRefuelRequiresOperator(t *testing.T) {
	service := &Service{}
	for _, role := range []access.Role{access.Client, access.Admin} {
		_, err := service.Refuel(context.Background(), access.Actor{UserID: 1, Role: role}, "refuel-key-000001", "XTA21900000000001", RefuelInput{FuelL: "40"})
		if apperr.Classify(err) == nil || apperr.Classify(err).Kind != apperr.Forbidden {
			t.Fatal("non-operator reached refuel SQL")
		}
	}
}
