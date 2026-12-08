package paging

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSortIsWhitelistedAndStableForVIN(t *testing.T) {
	columns := map[string]string{"vin": "vin", "fuel_l": "fuel_l"}
	order, err := (Query{Limit: 20, Sort: "fuel_l", Desc: true}).Order(columns, "vin")
	if err != nil || order != "fuel_l DESC, vin DESC" {
		t.Fatalf("unstable car order: %s %v", order, err)
	}
	if _, err := (Query{Limit: 20, Sort: "fuel_l; DROP TABLE cars"}).Order(columns, "vin"); err == nil {
		t.Fatal("untrusted SQL sort accepted")
	}
}
func TestEmptyPageIsArray(t *testing.T) {
	body, err := json.Marshal(Empty[int](Query{Limit: 20}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"items":[]`) {
		t.Fatal("empty items must be an array")
	}
}
