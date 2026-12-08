package catalog

import (
	"context"
	"testing"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
)

func TestCatalogRequiresExplicitBooleanAndCoordinates(t *testing.T) {
	active := false
	category := CategoryInput{Name: "  Эконом  ", IsActive: &active}
	if err := category.normalize(); err != nil || category.Name != "Эконом" {
		t.Fatal("explicit false category should be accepted")
	}
	if err := (&CategoryInput{Name: "Эконом"}).normalize(); err == nil {
		t.Fatal("missing is_active was silently interpreted as false")
	}
	zone := ZoneInput{Name: "Центр", RadiusM: "1000", IsActive: &active}
	if err := zone.normalize(); err == nil {
		t.Fatal("missing coordinates were interpreted as zero")
	}
	zero := 0.0
	zone.CenterLatitude = &zero
	zone.CenterLongitude = &zero
	if err := zone.normalize(); err != nil {
		t.Fatal("explicit zero coordinates should be accepted")
	}
}

func TestClientsCannotReadPrivateFleet(t *testing.T) {
	service := &Service{}
	if _, err := service.GetCar(context.Background(), access.Actor{Role: access.Client}, "TESTCAR0000000001"); apperr.Classify(err) == nil || apperr.Classify(err).Kind != apperr.Forbidden {
		t.Fatal("client reached private fleet storage")
	}
}
