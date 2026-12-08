package idempotency

import (
	"bytes"
	"strings"
	"testing"
)

func TestKeyAlphabetAndBounds(t *testing.T) {
	for _, key := range []string{"", strings.Repeat("a", 15), strings.Repeat("a", 129), "unicode-ключ-1234567", "a key with spaces", "abcdefghijklmn!p"} {
		if ValidKey(key) {
			t.Fatalf("invalid key accepted: %q", key)
		}
	}
	for _, key := range []string{"Abcdefgh123456_-", strings.Repeat("a", 128)} {
		if !ValidKey(key) {
			t.Fatalf("valid key rejected: %q", key)
		}
	}
}

func TestFingerprintUsesCommandValues(t *testing.T) {
	first, err := Fingerprint(struct {
		VIN string `json:"car_vin"`
	}{"XTA21900000000001"})
	if err != nil {
		t.Fatal(err)
	}
	same, err := Fingerprint(struct {
		VIN string `json:"car_vin"`
	}{"XTA21900000000001"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := Fingerprint(struct {
		VIN string `json:"car_vin"`
	}{"XTA21900000000002"})
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 32 || !bytes.Equal(first, same) || bytes.Equal(first, other) {
		t.Fatal("command fingerprint is unstable or ignores the VIN")
	}
}
