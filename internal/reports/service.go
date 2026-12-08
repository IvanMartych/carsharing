package reports

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/paging"
	"carsharing/internal/postgres"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed queries/*.sql
var queryFiles embed.FS

type Service struct{ pool *pgxpool.Pool }
type Filter struct {
	paging.Query
	From, To *time.Time
	Minimum  int
}
type Snapshot struct {
	paging.Page[json.RawMessage]
	RefreshedAt *time.Time `json:"refreshed_at,omitempty"`
}

func NewService(pool *pgxpool.Pool) (*Service, error) {
	if pool == nil {
		return nil, errors.New("reports require a PostgreSQL pool")
	}
	return &Service{pool: pool}, nil
}

func (filter *Filter) normalize() error {
	until := time.Now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
	if filter.To != nil {
		until = filter.To.UTC()
	}
	since := until.AddDate(0, 0, -30)
	if filter.From != nil {
		since = filter.From.UTC()
	}
	if !since.Before(until) || until.Sub(since) > 366*24*time.Hour || filter.Minimum < 0 || filter.Minimum > 1000000 {
		return apperr.Validation("from", "to", "minimum")
	}
	filter.From, filter.To = &since, &until
	if filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 || filter.Offset > 1000000 {
		return apperr.Validation("limit", "offset")
	}
	return nil
}

// QuerySQL возвращает только встроенный запрос из закрытого списка.
// Этой же функцией пользуются контрольные проверки и исследование планов.
func QuerySQL(name string) (string, error) {
	switch name {
	case "revenue", "ranking", "conversion", "clients", "dynamics", "snapshot":
	default:
		return "", apperr.Missing()
	}
	content, err := queryFiles.ReadFile("queries/" + name + ".sql")
	return string(content), err
}

func (s *Service) Report(ctx context.Context, actor access.Actor, name string, filter Filter) (Snapshot, error) {
	if !access.Allowed(actor.Role, access.Operator, access.Admin) {
		return Snapshot{}, apperr.Denied()
	}
	if err := filter.normalize(); err != nil {
		return Snapshot{}, err
	}
	if filter.Search != "" || filter.Sort != "" || filter.Desc {
		return Snapshot{}, apperr.Validation("q", "sort", "order")
	}
	query, err := QuerySQL(name)
	if err != nil {
		return Snapshot{}, err
	}
	if name == "snapshot" {
		if !filter.From.Equal(filter.From.Truncate(24*time.Hour)) || !filter.To.Equal(filter.To.Truncate(24*time.Hour)) {
			return Snapshot{}, apperr.Validation("from", "to")
		}
	}
	// Данные и отметка обновления читаются одним SQL-снимком.
	return s.queryReport(ctx, name, query, filter)
}

func (s *Service) Refresh(ctx context.Context, actor access.Actor) (time.Time, error) {
	if actor.Role != access.Admin {
		return time.Time{}, apperr.Denied()
	}
	var refreshed time.Time
	err := postgres.WithTransaction(ctx, s.pool, actor, func(tx pgx.Tx) error {
		if err := access.RequireRole(ctx, tx, actor, access.Admin); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "SELECT public.refresh_daily_car_stats()").Scan(&refreshed)
	})
	return refreshed, err
}

func (s *Service) ClientHistory(ctx context.Context, actor access.Actor, filter Filter) (paging.Page[json.RawMessage], error) {
	if actor.Role != access.Client {
		return paging.Page[json.RawMessage]{}, apperr.Denied()
	}
	if err := filter.normalize(); err != nil {
		return paging.Page[json.RawMessage]{}, err
	}
	return s.clientHistory(ctx, actor.UserID, filter)
}

func (s *Service) CarHistory(ctx context.Context, actor access.Actor, vin string, filter Filter) (paging.Page[json.RawMessage], error) {
	if !access.Allowed(actor.Role, access.Operator, access.Admin) {
		return paging.Page[json.RawMessage]{}, apperr.Denied()
	}
	if err := filter.normalize(); err != nil {
		return paging.Page[json.RawMessage]{}, err
	}
	return s.carHistory(ctx, vin, filter)
}

type AuditFilter struct {
	Filter
	Entity, Operation string
	ActorID           int64
}

func (s *Service) Audit(ctx context.Context, actor access.Actor, filter AuditFilter) (paging.Page[json.RawMessage], error) {
	if actor.Role != access.Admin {
		return paging.Page[json.RawMessage]{}, apperr.Denied()
	}
	if err := filter.Filter.normalize(); err != nil {
		return paging.Page[json.RawMessage]{}, err
	}
	if filter.Entity != "" && filter.Entity != "cars" && filter.Entity != "bookings" && filter.Entity != "trips" && filter.Entity != "tariff_prices" {
		return paging.Page[json.RawMessage]{}, apperr.Validation("entity_type")
	}
	if filter.Operation != "" && filter.Operation != "INSERT" && filter.Operation != "UPDATE" && filter.Operation != "DELETE" {
		return paging.Page[json.RawMessage]{}, apperr.Validation("operation")
	}
	return s.audit(ctx, filter)
}
