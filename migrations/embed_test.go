package migrations

import (
	"testing"
	"testing/fstest"
)

func TestLoadCommittedMigrations(t *testing.T) {
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) == 0 {
		t.Fatal("no committed migrations were embedded")
	}
	for index, migration := range loaded {
		if migration.Version != index+1 || len(migration.Checksum) != 64 || migration.SQL == "" {
			t.Fatalf("incomplete migration metadata for %s", migration.Name)
		}
	}
}

func TestChecksumIsIndependentOfWindowsLineEndings(t *testing.T) {
	linux, err := readFiles(fstest.MapFS{"001_first.sql": {Data: []byte("SELECT 1;\nSELECT 2;\n")}})
	if err != nil {
		t.Fatal(err)
	}
	windows, err := readFiles(fstest.MapFS{"001_first.sql": {Data: []byte("SELECT 1;\r\nSELECT 2;\r\n")}})
	if err != nil {
		t.Fatal(err)
	}
	if linux[0].Checksum != windows[0].Checksum {
		t.Fatal("line-ending conversion made an unchanged migration incompatible")
	}
}

func TestRejectBrokenMigrationSequence(t *testing.T) {
	tests := map[string]fstest.MapFS{
		"empty":         {},
		"invalid name":  {"first.sql": {Data: []byte("SELECT 1;")}},
		"missing first": {"002_second.sql": {Data: []byte("SELECT 1;")}},
		"duplicate": {
			"001_first.sql": {Data: []byte("SELECT 1;")},
			"001_other.sql": {Data: []byte("SELECT 2;")},
		},
		"gap": {
			"001_first.sql": {Data: []byte("SELECT 1;")},
			"003_third.sql": {Data: []byte("SELECT 3;")},
		},
		"empty SQL": {"001_first.sql": {Data: []byte(" \n")}},
	}
	for name, source := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := readFiles(source); err == nil {
				t.Fatal("broken migration source was accepted")
			}
		})
	}
}

func TestChecksumChangesWhenFileIsEdited(t *testing.T) {
	source := fstest.MapFS{"001_first.sql": {Data: []byte("SELECT 1;")}}
	original, err := readFiles(source)
	if err != nil {
		t.Fatal(err)
	}
	source["001_first.sql"].Data = []byte("SELECT 2;")
	edited, err := readFiles(source)
	if err != nil {
		t.Fatal(err)
	}
	if original[0].Checksum == edited[0].Checksum {
		t.Fatal("a changed migration retained its checksum")
	}
}
