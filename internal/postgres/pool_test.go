package postgres

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"carsharing/internal/config"
)

func TestConnectionURLPreservesCredentials(t *testing.T) {
	cfg := config.Database{
		Host: "::1", Port: 5432, Name: "test_db", User: "test@user",
		Password: "test password:/?&", SSLMode: "verify-full",
	}
	parsed, err := url.Parse(connectionURL(cfg))
	if err != nil {
		t.Fatal("connection URL is invalid")
	}
	password, present := parsed.User.Password()
	if !present || password != cfg.Password || parsed.User.Username() != cfg.User {
		t.Fatal("special characters in credentials were not preserved")
	}
	if parsed.Host != "[::1]:5432" || parsed.Query().Get("sslmode") != "verify-full" {
		t.Fatal("IPv6 host or TLS mode was changed")
	}
}

func TestOpenRespectsCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	pool, err := Open(ctx, config.Database{
		Host: "127.0.0.1", Port: 1, Name: "test_db", User: "test_user",
		Password: "test_password", SSLMode: "disable", MaxConnections: 1,
		ConnectTimeout: time.Second, MaxConnectionLifetime: time.Minute,
		MaxConnectionIdleTime: time.Minute,
	})
	if pool != nil {
		pool.Close()
		t.Fatal("cancelled startup returned a pool")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}
