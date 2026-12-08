package accounts

import (
	"context"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/paging"
	"carsharing/internal/postgres"
	"carsharing/internal/validation"

	"github.com/jackc/pgx/v5"
)

func (s *Service) CreateStaff(ctx context.Context, actor access.Actor, input StaffInput) (User, error) {
	if !access.Allowed(input.Role, access.Operator, access.Admin) {
		return User{}, apperr.Validation("role")
	}
	if err := input.NewUser.normalize(); err != nil {
		return User{}, err
	}
	hash, err := s.passwords.Hash(ctx, input.Password)
	if err != nil {
		return User{}, err
	}
	var user User
	err = postgres.WithTransaction(ctx, s.pool, actor, func(tx pgx.Tx) error {
		if err := access.RequireRole(ctx, tx, actor, access.Admin); err != nil {
			return err
		}
		var err error
		user, err = insertUser(ctx, tx, input.NewUser, hash, input.Role, nil)
		return err
	})
	return user, err
}

func (s *Service) ListUsers(ctx context.Context, actor access.Actor, filter UserFilter, staff bool) (paging.Page[User], error) {
	if actor.Role != access.Admin {
		return paging.Page[User]{}, apperr.Denied()
	}
	if filter.Role != "" && !access.Allowed(filter.Role, access.Operator, access.Admin) {
		return paging.Page[User]{}, apperr.Validation("role")
	}
	if !staff {
		filter.Role = access.Client
	}
	return listUsers(ctx, s.pool, filter, staff)
}

func (s *Service) GetStaff(ctx context.Context, actor access.Actor, id int64) (User, error) {
	if actor.Role != access.Admin {
		return User{}, apperr.Denied()
	}
	return getStaff(ctx, s.pool, id)
}

func (s *Service) UpdateStaff(ctx context.Context, actor access.Actor, id int64, input StaffUpdate) (User, error) {
	if err := input.ProfileInput.normalize(); err != nil {
		return User{}, err
	}
	email, valid := validation.Email(input.Email)
	if !valid || input.IsActive == nil || !access.Allowed(input.Role, access.Operator, access.Admin) {
		return User{}, apperr.Validation("email", "is_active", "role")
	}
	var user User
	err := postgres.WithTransaction(ctx, s.pool, actor, func(tx pgx.Tx) error {
		target, err := lockAdminAndTarget(ctx, tx, actor, id, true)
		if err != nil {
			return err
		}
		if id == actor.UserID && (input.Role != target.Role || !*input.IsActive) {
			return selfAdminConflict()
		}
		user, err = updateStaff(ctx, tx, id, email, input)
		return err
	})
	return user, err
}

func (s *Service) SetActive(ctx context.Context, actor access.Actor, id int64, active bool, staff bool) (User, error) {
	var user User
	err := postgres.WithTransaction(ctx, s.pool, actor, func(tx pgx.Tx) error {
		if _, err := lockAdminAndTarget(ctx, tx, actor, id, staff); err != nil {
			return err
		}
		if id == actor.UserID && !active {
			return selfAdminConflict()
		}
		var err error
		user, err = setUserActive(ctx, tx, id, active)
		return err
	})
	return user, err
}

func selfAdminConflict() error {
	return &apperr.Error{Kind: apperr.Conflict, Code: "SELF_ADMIN_PROTECTED", Message: "Нельзя отключить себя или снять собственные права администратора"}
}

// BootstrapAdmin вызывается только локальной командой, публичного маршрута для него нет.
func (s *Service) BootstrapAdmin(ctx context.Context, input NewUser) (User, error) {
	if err := input.normalize(); err != nil {
		return User{}, err
	}
	hash, err := s.passwords.Hash(ctx, input.Password)
	if err != nil {
		return User{}, err
	}
	var user User
	err = postgres.WithTransaction(ctx, s.pool, access.Actor{}, func(tx pgx.Tx) error {
		exists, err := lockAdminBootstrap(ctx, tx)
		if err != nil {
			return err
		}
		if exists {
			return &apperr.Error{Kind: apperr.Conflict, Code: "ADMIN_ALREADY_EXISTS", Message: "Первый администратор уже создан"}
		}
		user, err = insertUser(ctx, tx, input, hash, access.Admin, nil)
		return err
	})
	return user, err
}
