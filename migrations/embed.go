package migrations

import (
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
)

//go:embed *.sql
var files embed.FS

type Migration struct {
	Version  int
	Name     string
	SQL      string
	Checksum string
}

func Load() ([]Migration, error) {
	return readFiles(files)
}

func readFiles(source fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(source, ".")
	if err != nil {
		return nil, fmt.Errorf("list migrations: %w", err)
	}
	pattern := regexp.MustCompile(`^([0-9]{3})_[a-z0-9_]+\.sql$`)
	var result []Migration
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		parts := pattern.FindStringSubmatch(entry.Name())
		if parts == nil {
			return nil, fmt.Errorf("invalid migration filename %q", entry.Name())
		}
		version, err := strconv.Atoi(parts[1])
		if err != nil || version != len(result)+1 {
			return nil, fmt.Errorf("migrations must be numbered consecutively from 001: %s", entry.Name())
		}
		content, err := fs.ReadFile(source, entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", entry.Name(), err)
		}
		// Windows и Linux должны получать одинаковый checksum из одного SQL-файла.
		sql := strings.ReplaceAll(string(content), "\r\n", "\n")
		if strings.TrimSpace(sql) == "" {
			return nil, fmt.Errorf("migration %s is empty", entry.Name())
		}
		result = append(result, Migration{
			Version:  version,
			Name:     entry.Name(),
			SQL:      sql,
			Checksum: fmt.Sprintf("%x", sha256.Sum256([]byte(sql))),
		})
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("no SQL migrations found")
	}
	return result, nil
}
