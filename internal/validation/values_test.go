package validation

import (
	"math"
	"testing"
)

func TestDecimalInputIsExactAndBounded(t *testing.T) {
	for _, value := range []string{"0", "0.001", "25.10", "200.000"} {
		if !Milli(value, 0, 200000) {
			t.Fatalf("valid decimal rejected: %s", value)
		}
	}
	for _, value := range []string{"", "-1", "NaN", "Inf", "1e2", "25.0001", "200.001", "99999999999999999999999"} {
		if Milli(value, 0, 200000) {
			t.Fatalf("invalid decimal accepted: %s", value)
		}
	}
}
func TestEmailNormalizationRejectsDisplayNamesAndUnicode(t *testing.T) {
	value, valid := Email("  USER@Example.Test  ")
	if !valid || value != "user@example.test" {
		t.Fatal("email normalization failed")
	}
	for _, value := range []string{"Name <a@example.test>", "a@b@c.test", "пользователь@example.test", "a@localhost"} {
		if _, valid := Email(value); valid {
			t.Fatalf("invalid email accepted: %s", value)
		}
	}
}
func TestVINAndLicensePreserveIdentity(t *testing.T) {
	vin, valid := VIN(" testcar0000000001 ")
	if !valid || vin != "TESTCAR0000000001" {
		t.Fatal("VIN normalization failed")
	}
	if _, valid := VIN("TESTCAR00000000I1"); valid {
		t.Fatal("ambiguous VIN character accepted")
	}
	if !Digits("0012345678", 10) || Digits("１２３４５６７８９０", 10) {
		t.Fatal("license digits were not kept as ASCII text")
	}
}
func TestCoordinatesRequirePresenceAndFiniteRange(t *testing.T) {
	zero := 0.0
	nan := math.NaN()
	tooFar := 90.0001
	if !Coordinate(&zero, 90) || Coordinate(nil, 90) || Coordinate(&nan, 90) || Coordinate(&tooFar, 90) {
		t.Fatal("invalid coordinate handling")
	}
	if CoordinateText(55.1234567) != "55.123457" {
		t.Fatal("coordinate precision is inconsistent")
	}
}
