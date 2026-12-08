package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"carsharing/internal/accounts"
	"carsharing/internal/config"
	"carsharing/internal/postgres"
)

func main() {
	if err := run(); err != nil {
		slog.Error("create first administrator", "error", err)
		os.Exit(1)
	}
}
func run() error {
	if err := config.LoadEnvFile(".env"); err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := postgres.Open(ctx, cfg.Database)
	if err != nil {
		return err
	}
	defer pool.Close()
	service, err := accounts.NewService(ctx, pool, cfg.Auth.SessionTTL)
	if err != nil {
		return err
	}
	first, last := os.Getenv("BOOTSTRAP_ADMIN_FIRST_NAME"), os.Getenv("BOOTSTRAP_ADMIN_LAST_NAME")
	if first == "" {
		first = "Администратор"
	}
	if last == "" {
		last = "Системы"
	}
	user, err := service.BootstrapAdmin(ctx, accounts.NewUser{Email: os.Getenv("BOOTSTRAP_ADMIN_EMAIL"), Password: os.Getenv("BOOTSTRAP_ADMIN_PASSWORD"), FirstName: first, LastName: last})
	if err != nil {
		return err
	}
	slog.Info("first administrator created", "id", user.ID, "email", user.Email)
	return nil
}
