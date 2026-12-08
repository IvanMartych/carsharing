package catalog

import (
	"strings"
	"testing"
)

func TestImportValidatesWholeFileBeforeWriting(t *testing.T) {
	header := "vin,registration_number,model_id,tariff_category_id,status,fuel_l,latitude,longitude,maintenance_note\n"
	valid := "XTA99999999999991,A001,1,1,in_service,20.000,55.75,37.61,Осмотр\n"
	cars, issues := parseImport(strings.NewReader(header + valid))
	if len(cars) != 1 || len(issues) != 0 {
		t.Fatal("valid import rejected", issues)
	}
	_, issues = parseImport(strings.NewReader(header + valid + valid))
	if len(issues) != 1 || issues[0].Line != 3 {
		t.Fatal("duplicate row was not reported")
	}
	_, issues = parseImport(strings.NewReader(header + "bad,A002,1,1,in_service,NaN,55.75,37.61,\n"))
	if len(issues) == 0 {
		t.Fatal("malformed car accepted")
	}
}
