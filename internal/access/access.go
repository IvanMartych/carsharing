package access

import (
	"context"

	"carsharing/internal/apperr"

	"github.com/jackc/pgx/v5"
)

type Role string

const (
	Client   Role = "client"
	Operator Role = "operator"
	Admin    Role = "admin"
)

type Actor struct {
	UserID    int64
	Role      Role
	RequestID string
}

func Allowed(role Role, roles ...Role) bool {
	for _, allowed := range roles {
		if role == allowed {
			return true
		}
	}
	return false
}

// RequireRole перечитывает права под блокировкой: смена роли не обгоняет запись данных.
func RequireRole(ctx context.Context, tx pgx.Tx, actor Actor, roles ...Role) error {
	var role Role
	var active bool
	if err := tx.QueryRow(ctx, "SELECT role, is_active FROM public.users WHERE id = $1 FOR SHARE", actor.UserID).Scan(&role, &active); err != nil {
		return err
	}
	if !active || !Allowed(role, roles...) {
		return apperr.Denied()
	}
	return nil
}
