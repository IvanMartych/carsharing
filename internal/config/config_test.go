package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMigrationCredentialsAreSeparate(t *testing.T) {
	setDefaultEnvironment(t)
	t.Setenv("DATABASE_PASSWORD", "")
	t.Setenv("MIGRATION_USER", "carsharing_migrator")
	t.Setenv("MIGRATION_PASSWORD", "migration-test-password")
	cfg, err := LoadMigrationDatabase()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.User != "carsharing_migrator" || cfg.Password != "migration-test-password" || cfg.MaxConnections != 1 {
		t.Fatal("migration connection used application credentials or pool settings")
	}
	t.Setenv("DATABASE_PASSWORD", "application-test-password")
	t.Setenv("MIGRATION_PASSWORD", "")
	if _, err := LoadMigrationDatabase(); err == nil || !strings.Contains(err.Error(), "MIGRATION_PASSWORD") {
		t.Fatal("application password was accepted as a migration password")
	}
}

func TestEnvFileDoesNotOverrideEnvironmentOrLeakParserInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.env")
	if err := os.WriteFile(path, []byte("DATABASE_PASSWORD=from-file\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATABASE_PASSWORD", "from-environment")
	if err := LoadEnvFile(path); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("DATABASE_PASSWORD") != "from-environment" {
		t.Fatal("environment was overwritten")
	}
	if err := os.WriteFile(path, []byte("BAD[KEY]=private-parser-detail\n"), 0600); err != nil {
		t.Fatal(err)
	}
	err := LoadEnvFile(path)
	if err == nil || strings.Contains(err.Error(), "private-parser-detail") {
		t.Fatal("invalid environment file was accepted or its content was exposed")
	}
}

func TestLoadDefaultsAndPreservesPassword(t *testing.T) {
	setDefaultEnvironment(t)
	password := "  test:password@with/special?characters  "
	t.Setenv("DATABASE_PASSWORD", password)

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.Password != password {
		t.Fatal("password was trimmed or changed")
	}
	if cfg.HTTP.Address != ":8080" || cfg.Database.Port != 5433 {
		t.Fatal("unexpected default addresses")
	}
	if cfg.Database.MinConnections != 0 || cfg.Database.MaxConnections != 10 {
		t.Fatal("unexpected default pool limits")
	}
	if cfg.HTTP.ShutdownTimeout != 10*time.Second {
		t.Fatal("unexpected shutdown timeout")
	}
}

func TestLoadRejectsInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name        string
		environment map[string]string
		problem     string
	}{
		{"missing password", map[string]string{"DATABASE_PASSWORD": ""}, "DATABASE_PASSWORD"},
		{"invalid port", map[string]string{"DATABASE_PORT": "65536"}, "DATABASE_PORT"},
		{"zero port", map[string]string{"DATABASE_PORT": "0"}, "DATABASE_PORT"},
		{"invalid address", map[string]string{"HTTP_ADDRESS": "localhost"}, "HTTP_ADDRESS"},
		{"ephemeral server port", map[string]string{"HTTP_ADDRESS": ":0"}, "HTTP_ADDRESS"},
		{"negative timeout", map[string]string{"DATABASE_CONNECT_TIMEOUT": "-1s"}, "DATABASE_CONNECT_TIMEOUT"},
		{"zero timeout", map[string]string{"HTTP_SHUTDOWN_TIMEOUT": "0s"}, "HTTP_SHUTDOWN_TIMEOUT"},
		{"invalid duration", map[string]string{"HTTP_IDLE_TIMEOUT": "tomorrow"}, "HTTP_IDLE_TIMEOUT"},
		{"empty pool", map[string]string{"DATABASE_MAX_CONNECTIONS": "0"}, "DATABASE_MAX_CONNECTIONS"},
		{"too large pool", map[string]string{"DATABASE_MAX_CONNECTIONS": "101"}, "DATABASE_MAX_CONNECTIONS"},
		{"minimum exceeds maximum", map[string]string{"DATABASE_MIN_CONNECTIONS": "11"}, "DATABASE_MIN_CONNECTIONS"},
		{"invalid TLS mode", map[string]string{"DATABASE_SSLMODE": "anything"}, "DATABASE_SSLMODE"},
		{"invalid log level", map[string]string{"LOG_LEVEL": "loud"}, "LOG_LEVEL"},
		{"ping exceeds response timeout", map[string]string{"DATABASE_PING_TIMEOUT": "15s"}, "DATABASE_PING_TIMEOUT"},
		{"headers exceed read timeout", map[string]string{"HTTP_READ_HEADER_TIMEOUT": "11s"}, "HTTP_READ_HEADER_TIMEOUT"},
		{"request exceeds write timeout", map[string]string{"HTTP_REQUEST_TIMEOUT": "15s"}, "HTTP_REQUEST_TIMEOUT"},
		{"short session", map[string]string{"AUTH_SESSION_TTL": "59s"}, "AUTH_SESSION_TTL"},
		{"long session", map[string]string{"AUTH_SESSION_TTL": "169h"}, "AUTH_SESSION_TTL"},
		{"fractional session", map[string]string{"AUTH_SESSION_TTL": "60.1s"}, "AUTH_SESSION_TTL"},
		{"invalid cookie flag", map[string]string{"AUTH_COOKIE_SECURE": "perhaps"}, "AUTH_COOKIE_SECURE"},
		{"invalid refuel delay", map[string]string{"REFUEL_UNAVAILABLE_DURATION": "0s"}, "REFUEL_UNAVAILABLE_DURATION"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setDefaultEnvironment(t)
			for name, value := range test.environment {
				t.Setenv(name, value)
			}
			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), test.problem) {
				t.Fatalf("expected an error naming %s, got %v", test.problem, err)
			}
		})
	}
}

func setDefaultEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"HTTP_ADDRESS", "HTTP_READ_HEADER_TIMEOUT", "HTTP_READ_TIMEOUT",
		"HTTP_WRITE_TIMEOUT", "HTTP_IDLE_TIMEOUT", "HTTP_SHUTDOWN_TIMEOUT",
		"DATABASE_HOST", "DATABASE_PORT", "DATABASE_NAME", "DATABASE_USER",
		"DATABASE_SSLMODE", "DATABASE_MAX_CONNECTIONS", "DATABASE_MIN_CONNECTIONS",
		"DATABASE_CONNECT_TIMEOUT", "DATABASE_PING_TIMEOUT",
		"DATABASE_MAX_CONNECTION_LIFETIME", "DATABASE_MAX_CONNECTION_IDLE_TIME", "LOG_LEVEL",
		"HTTP_REQUEST_TIMEOUT", "AUTH_SESSION_TTL", "AUTH_COOKIE_SECURE",
		"BOOKING_TTL", "BOOKING_MINIMUM_FUEL_L", "IDEMPOTENCY_TTL", "BOOKING_CLEANUP_INTERVAL", "BOOKING_CLEANUP_BATCH_SIZE",
		"REFUEL_UNAVAILABLE_DURATION",
	} {
		t.Setenv(name, "")
	}
	t.Setenv("DATABASE_PASSWORD", "test-password")
}
