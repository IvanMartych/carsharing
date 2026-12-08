package migrate

import (
	"testing"

	"carsharing/migrations"
)

func TestHistoryMustMatchOriginalFiles(t *testing.T) {
	available := []migrations.Migration{
		{Version: 1, Name: "001_first.sql", Checksum: "first"},
		{Version: 2, Name: "002_second.sql", Checksum: "second"},
	}
	tests := []struct {
		name    string
		history []Status
		valid   bool
	}{
		{"new database", nil, true},
		{"valid prefix", []Status{{Version: 1, Name: "001_first.sql", Checksum: "first"}}, true},
		{"edited file", []Status{{Version: 1, Name: "001_first.sql", Checksum: "changed"}}, false},
		{"renamed file", []Status{{Version: 1, Name: "001_renamed.sql", Checksum: "first"}}, false},
		{"missing old version", []Status{{Version: 2, Name: "002_second.sql", Checksum: "second"}}, false},
		{"unknown version", []Status{{Version: 1}, {Version: 2}, {Version: 3}}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateHistory(available, test.history)
			if (err == nil) != test.valid {
				t.Fatalf("unexpected history validation result: %v", err)
			}
		})
	}
}
