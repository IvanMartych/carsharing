package bookings

import (
	"context"
	"io"
	"log/slog"
	"math"
	"testing"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/paging"
)

func TestCommandsRejectWrongRoleAndKeyBeforeDatabase(t *testing.T) {
	service := &Service{}
	for _, role := range []access.Role{access.Operator, access.Admin, ""} {
		actor := access.Actor{UserID: 1, Role: role}
		if _, err := service.Create(context.Background(), actor, "valid-key-1234567", CreateInput{CarVIN: "XTA21900000000001"}); apperr.Classify(err) == nil || apperr.Classify(err).Kind != apperr.Forbidden {
			t.Fatal("staff can create a booking")
		}
		if _, err := service.Cancel(context.Background(), actor, "valid-key-1234567", 1); apperr.Classify(err) == nil || apperr.Classify(err).Kind != apperr.Forbidden {
			t.Fatal("staff can cancel a booking")
		}
	}
	if _, err := service.Create(context.Background(), access.Actor{UserID: 1, Role: access.Client}, "short", CreateInput{CarVIN: "XTA21900000000001"}); err == nil {
		t.Fatal("missing idempotency key reached SQL")
	}
}

func TestCleanupStopsOnCancelledContextBeforeDatabase(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service := &Service{}
	if err := service.RunCleanup(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Second, 100); err != nil {
		t.Fatal(err)
	}
}

func TestSearchBoundsAndExplicitCoordinates(t *testing.T) {
	zero := 0.0
	filter := SearchFilter{Query: paging.Query{Limit: 20}, Latitude: &zero, Longitude: &zero}
	if err := filter.normalize(); err != nil || filter.RadiusM != "5000" {
		t.Fatal("default radius or zero coordinates rejected")
	}
	for _, radius := range []string{"99.999", "50000.001", "NaN", "1e3", "-1"} {
		filter.RadiusM = radius
		if filter.normalize() == nil {
			t.Fatalf("invalid radius accepted: %s", radius)
		}
	}
	for _, radius := range []string{"100", "50000.000"} {
		filter.RadiusM = radius
		if err := filter.normalize(); err != nil {
			t.Fatal(err)
		}
	}
	filter.Latitude = nil
	if filter.normalize() == nil {
		t.Fatal("missing latitude became zero")
	}
	nan := math.NaN()
	filter.Latitude = &nan
	if filter.normalize() == nil {
		t.Fatal("NaN latitude accepted")
	}
}
