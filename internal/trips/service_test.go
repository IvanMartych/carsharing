package trips

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
)

func TestStaffCannotUseClientCommands(t *testing.T) {
	service := &Service{}
	for _, role := range []access.Role{access.Operator, access.Admin, ""} {
		actor := access.Actor{UserID: 1, Role: role}
		if _, err := service.Start(context.Background(), actor, "trip-key-00000001", 1); apperr.Classify(err) == nil || apperr.Classify(err).Kind != apperr.Forbidden {
			t.Fatal("staff reached start SQL")
		}
		if _, err := service.Finish(context.Background(), actor, "trip-key-00000002", 1, FinishInput{}); apperr.Classify(err) == nil || apperr.Classify(err).Kind != apperr.Forbidden {
			t.Fatal("staff reached finish SQL")
		}
	}
}

func TestFinishNormalizesPersistedPrecision(t *testing.T) {
	latitude, longitude := 55.7500004, 37.6100004
	command, err := (FinishInput{Latitude: &latitude, Longitude: &longitude}).normalize(1)
	if err != nil || command.Latitude != "55.750000" || command.Longitude != "37.610000" {
		t.Fatal("finish was not normalized to stored precision")
	}
	lat, lng := 55.75, 37.61
	if !command.matches(Trip{EndLatitude: &lat, EndLongitude: &lng}) {
		t.Fatal("same persisted point was rejected")
	}
	lat = 55.750001
	if command.matches(Trip{EndLatitude: &lat, EndLongitude: &lng}) {
		t.Fatal("different persisted point was accepted")
	}
	negativeZero := math.Copysign(0, -1)
	command, err = (FinishInput{Latitude: &negativeZero, Longitude: &negativeZero}).normalize(1)
	if err != nil || command.Latitude != "0.000000" {
		t.Fatal("negative zero changed command identity")
	}
}

func TestFinishRequiresBothFiniteCoordinates(t *testing.T) {
	zero := 0.0
	nan := math.NaN()
	for _, input := range []FinishInput{{}, {Latitude: &zero}, {Latitude: &nan, Longitude: &zero}} {
		if _, err := input.normalize(1); err == nil {
			t.Fatal("missing or nonfinite coordinate accepted")
		}
	}
}

func TestTripIDsRemainStringsIncludingNullableZone(t *testing.T) {
	zone := int64(9007199254740993)
	body, err := json.Marshal(Trip{ID: zone, FinishZoneID: &zone})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"id":"9007199254740993"`) || !strings.Contains(string(body), `"finish_zone_id":"9007199254740993"`) {
		t.Fatal("bigint identity lost its string encoding")
	}
}
