package catalog

import (
	"context"

	"carsharing/internal/access"
	"carsharing/internal/paging"

	"github.com/jackc/pgx/v5"
)

func (s *Service) GetModel(ctx context.Context, actor access.Actor, id int64) (Model, error) {
	if err := requireRead(actor, access.Operator, access.Admin); err != nil {
		return Model{}, err
	}
	model, err := s.store.getModel(ctx, id)
	if err != nil {
		return Model{}, err
	}

	return model, nil
}

func (s *Service) ListModels(ctx context.Context, actor access.Actor, filter paging.Query) (paging.Page[Model], error) {
	if err := requireRead(actor, access.Operator, access.Admin); err != nil {
		return paging.Page[Model]{}, err
	}

	return s.store.listModels(ctx, filter)
}

func (s *Service) CreateModel(ctx context.Context, actor access.Actor, input ModelInput) (Model, error) {
	if err := input.normalize(); err != nil {
		return Model{}, err
	}
	var model Model
	err := s.withWriteTransaction(ctx, actor, access.Operator, func(tx pgx.Tx) error {
		var err error
		model, err = insertModel(ctx, tx, input)
		return err
	})
	return model, err
}

func (s *Service) UpdateModel(ctx context.Context, actor access.Actor, id int64, input ModelInput) (Model, error) {
	if err := input.normalize(); err != nil {
		return Model{}, err
	}
	var model Model
	err := s.withWriteTransaction(ctx, actor, access.Operator, func(tx pgx.Tx) error {
		var err error
		model, err = updateModel(ctx, tx, id, input)
		return err
	})
	return model, err
}

func (s *Service) DeleteModel(ctx context.Context, actor access.Actor, id int64) error {
	return s.withWriteTransaction(ctx, actor, access.Operator, func(tx pgx.Tx) error { return deleteModel(ctx, tx, id) })
}
