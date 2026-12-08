package catalog

import (
	"context"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/paging"

	"github.com/jackc/pgx/v5"
)

func (s *Service) GetCategory(ctx context.Context, actor access.Actor, id int64) (Category, error) {
	if err := requireRead(actor, access.Operator, access.Admin, access.Client); err != nil {
		return Category{}, err
	}
	category, err := s.store.getCategory(ctx, id)
	if err != nil {
		return Category{}, err
	}
	if actor.Role == access.Client && !category.IsActive {
		return Category{}, apperr.Missing()
	}
	return category, nil
}

func (s *Service) ListCategories(ctx context.Context, actor access.Actor, filter ActiveFilter) (paging.Page[Category], error) {
	if err := requireRead(actor, access.Operator, access.Admin, access.Client); err != nil {
		return paging.Page[Category]{}, err
	}
	filter.clientOnly = actor.Role == access.Client
	return s.store.listCategories(ctx, filter)
}

func (s *Service) CreateCategory(ctx context.Context, actor access.Actor, input CategoryInput) (Category, error) {
	if err := input.normalize(); err != nil {
		return Category{}, err
	}
	var category Category
	err := s.withWriteTransaction(ctx, actor, access.Admin, func(tx pgx.Tx) error {
		var err error
		category, err = insertCategory(ctx, tx, input)
		return err
	})
	return category, err
}

func (s *Service) UpdateCategory(ctx context.Context, actor access.Actor, id int64, input CategoryInput) (Category, error) {
	if err := input.normalize(); err != nil {
		return Category{}, err
	}
	var category Category
	err := s.withWriteTransaction(ctx, actor, access.Admin, func(tx pgx.Tx) error {
		var err error
		category, err = updateCategory(ctx, tx, id, input)
		return err
	})
	return category, err
}

func (s *Service) DeleteCategory(ctx context.Context, actor access.Actor, id int64) error {
	return s.withWriteTransaction(ctx, actor, access.Admin, func(tx pgx.Tx) error { return deleteCategory(ctx, tx, id) })
}
