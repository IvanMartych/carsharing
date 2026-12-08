package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTP        HTTP
	Database    Database
	LogLevel    slog.Level
	Auth        Auth
	Bookings    Bookings
	RefuelDelay time.Duration
}

type HTTP struct {
	Address           string
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	ShutdownTimeout   time.Duration
	RequestTimeout    time.Duration
}

type Auth struct {
	SessionTTL   time.Duration
	CookieSecure bool
}

type Database struct {
	Host                  string
	Port                  uint16
	Name                  string
	User                  string
	Password              string
	SSLMode               string
	MaxConnections        int32
	MinConnections        int32
	ConnectTimeout        time.Duration
	PingTimeout           time.Duration
	MaxConnectionLifetime time.Duration
	MaxConnectionIdleTime time.Duration
}

// Load читает окружение. Сам файл .env загружает точка входа приложения.
func Load() (Config, error) {
	httpConfig, err := loadHTTP()
	if err != nil {
		return Config{}, err
	}

	databaseConfig, err := loadDatabase()
	if err != nil {
		return Config{}, err
	}
	if databaseConfig.PingTimeout >= httpConfig.WriteTimeout {
		return Config{}, errors.New("DATABASE_PING_TIMEOUT must be less than HTTP_WRITE_TIMEOUT")
	}

	var logLevel slog.Level
	if err := logLevel.UnmarshalText([]byte(stringFromEnv("LOG_LEVEL", "INFO"))); err != nil {
		return Config{}, errors.New("LOG_LEVEL must be DEBUG, INFO, WARN or ERROR")
	}
	sessionTTL, err := durationFromEnv("AUTH_SESSION_TTL", 24*time.Hour)
	if err != nil || sessionTTL < time.Minute || sessionTTL > 7*24*time.Hour || sessionTTL%time.Second != 0 {
		return Config{}, errors.New("AUTH_SESSION_TTL must be whole seconds between 1m and 168h")
	}
	cookieSecure, err := strconv.ParseBool(stringFromEnv("AUTH_COOKIE_SECURE", "false"))
	if err != nil {
		return Config{}, errors.New("AUTH_COOKIE_SECURE must be true or false")
	}
	bookingConfig, err := loadBookings()
	if err != nil {
		return Config{}, err
	}
	refuelDelay, err := durationFromEnv("REFUEL_UNAVAILABLE_DURATION", 12*time.Hour)
	if err != nil || refuelDelay < time.Second || refuelDelay > 7*24*time.Hour || refuelDelay%time.Second != 0 {
		return Config{}, errors.New("REFUEL_UNAVAILABLE_DURATION must be whole seconds between 1s and 168h")
	}

	return Config{
		HTTP:        httpConfig,
		Database:    databaseConfig,
		LogLevel:    logLevel,
		Auth:        Auth{SessionTTL: sessionTTL, CookieSecure: cookieSecure},
		Bookings:    bookingConfig,
		RefuelDelay: refuelDelay,
	}, nil
}

func loadHTTP() (HTTP, error) {
	cfg := HTTP{Address: stringFromEnv("HTTP_ADDRESS", ":8080")}
	_, port, err := net.SplitHostPort(cfg.Address)
	if err != nil {
		return HTTP{}, errors.New("HTTP_ADDRESS must contain a host and port, for example :8080")
	}
	if _, err := parsePort("HTTP_ADDRESS", port); err != nil {
		return HTTP{}, err
	}

	settings := []struct {
		name     string
		fallback time.Duration
		target   *time.Duration
	}{
		{"HTTP_READ_HEADER_TIMEOUT", 5 * time.Second, &cfg.ReadHeaderTimeout},
		{"HTTP_READ_TIMEOUT", 10 * time.Second, &cfg.ReadTimeout},
		{"HTTP_WRITE_TIMEOUT", 15 * time.Second, &cfg.WriteTimeout},
		{"HTTP_IDLE_TIMEOUT", time.Minute, &cfg.IdleTimeout},
		{"HTTP_SHUTDOWN_TIMEOUT", 10 * time.Second, &cfg.ShutdownTimeout},
		{"HTTP_REQUEST_TIMEOUT", 10 * time.Second, &cfg.RequestTimeout},
	}
	for _, setting := range settings {
		value, err := durationFromEnv(setting.name, setting.fallback)
		if err != nil {
			return HTTP{}, err
		}
		*setting.target = value
	}
	if cfg.ReadHeaderTimeout > cfg.ReadTimeout {
		return HTTP{}, errors.New("HTTP_READ_HEADER_TIMEOUT must not exceed HTTP_READ_TIMEOUT")
	}
	if cfg.RequestTimeout >= cfg.WriteTimeout {
		return HTTP{}, errors.New("HTTP_REQUEST_TIMEOUT must be less than HTTP_WRITE_TIMEOUT")
	}
	return cfg, nil
}

func loadDatabase() (Database, error) {
	return loadDatabaseCredentials("DATABASE_USER", "DATABASE_PASSWORD", "carsharing_app")
}

// LoadMigrationDatabase не требует пароля приложения и не подменяет им пароль миграций.
func LoadMigrationDatabase() (Database, error) {
	cfg, err := loadDatabaseCredentials("MIGRATION_USER", "MIGRATION_PASSWORD", "carsharing_migrator")
	if err != nil {
		return Database{}, err
	}
	cfg.MaxConnections = 1
	cfg.MinConnections = 0
	return cfg, nil
}

func loadDatabaseCredentials(userVariable, passwordVariable, defaultUser string) (Database, error) {
	cfg := Database{
		Host:     stringFromEnv("DATABASE_HOST", "127.0.0.1"),
		Name:     stringFromEnv("DATABASE_NAME", "carsharing"),
		User:     stringFromEnv(userVariable, defaultUser),
		Password: os.Getenv(passwordVariable),
		SSLMode:  stringFromEnv("DATABASE_SSLMODE", "disable"),
	}
	if strings.TrimSpace(cfg.Password) == "" {
		return Database{}, fmt.Errorf("%s is required", passwordVariable)
	}
	switch cfg.SSLMode {
	case "disable", "require", "verify-ca", "verify-full":
	default:
		return Database{}, errors.New("DATABASE_SSLMODE must be disable, require, verify-ca or verify-full")
	}

	port, err := parsePort("DATABASE_PORT", stringFromEnv("DATABASE_PORT", "5433"))
	if err != nil {
		return Database{}, err
	}
	cfg.Port = port

	cfg.MaxConnections, err = connectionCountFromEnv("DATABASE_MAX_CONNECTIONS", 10, 1)
	if err != nil {
		return Database{}, err
	}
	cfg.MinConnections, err = connectionCountFromEnv("DATABASE_MIN_CONNECTIONS", 0, 0)
	if err != nil {
		return Database{}, err
	}
	if cfg.MinConnections > cfg.MaxConnections {
		return Database{}, errors.New("DATABASE_MIN_CONNECTIONS must not exceed DATABASE_MAX_CONNECTIONS")
	}

	settings := []struct {
		name     string
		fallback time.Duration
		target   *time.Duration
	}{
		{"DATABASE_CONNECT_TIMEOUT", 5 * time.Second, &cfg.ConnectTimeout},
		{"DATABASE_PING_TIMEOUT", 2 * time.Second, &cfg.PingTimeout},
		{"DATABASE_MAX_CONNECTION_LIFETIME", time.Hour, &cfg.MaxConnectionLifetime},
		{"DATABASE_MAX_CONNECTION_IDLE_TIME", 5 * time.Minute, &cfg.MaxConnectionIdleTime},
	}
	for _, setting := range settings {
		value, err := durationFromEnv(setting.name, setting.fallback)
		if err != nil {
			return Database{}, err
		}
		*setting.target = value
	}
	return cfg, nil
}

func stringFromEnv(name, fallback string) string {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	return value
}

func durationFromEnv(name string, fallback time.Duration) (time.Duration, error) {
	value := stringFromEnv(name, fallback.String())
	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration, for example 5s", name)
	}
	return duration, nil
}

func connectionCountFromEnv(name string, fallback, minimum int32) (int32, error) {
	value := stringFromEnv(name, strconv.FormatInt(int64(fallback), 10))
	count, err := strconv.ParseInt(value, 10, 32)
	if err != nil || count < int64(minimum) || count > 100 {
		return 0, fmt.Errorf("%s must be between %d and 100", name, minimum)
	}
	return int32(count), nil
}

func parsePort(name, value string) (uint16, error) {
	port, err := strconv.ParseUint(value, 10, 16)
	if err != nil || port == 0 {
		return 0, fmt.Errorf("%s must specify a port between 1 and 65535", name)
	}
	return uint16(port), nil
}
