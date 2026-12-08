package postgres

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strconv"

	"carsharing/internal/config"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Open проверяет соединение сразу: приложение не объявляет успешный старт без БД.
func Open(ctx context.Context, cfg config.Database) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(connectionURL(cfg))
	if err != nil {
		// Ошибка парсера может содержать исходный URL с паролем.
		return nil, fmt.Errorf("invalid PostgreSQL connection settings")
	}
	poolConfig.MaxConns = cfg.MaxConnections
	poolConfig.MinConns = cfg.MinConnections
	poolConfig.MaxConnLifetime = cfg.MaxConnectionLifetime
	poolConfig.MaxConnIdleTime = cfg.MaxConnectionIdleTime
	poolConfig.ConnConfig.ConnectTimeout = cfg.ConnectTimeout
	poolConfig.ConnConfig.RuntimeParams["timezone"] = "UTC"
	poolConfig.ConnConfig.RuntimeParams["application_name"] = "carsharing"

	connectCtx, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(connectCtx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("create PostgreSQL pool: %w", err)
	}
	if err := pool.Ping(connectCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	return pool, nil
}

func connectionURL(cfg config.Database) string {
	parameters := url.Values{}
	parameters.Set("sslmode", cfg.SSLMode)
	connection := url.URL{
		Scheme:   "postgres",
		Host:     net.JoinHostPort(cfg.Host, strconv.Itoa(int(cfg.Port))),
		User:     url.UserPassword(cfg.User, cfg.Password),
		Path:     "/" + cfg.Name,
		RawQuery: parameters.Encode(),
	}
	return connection.String()
}
