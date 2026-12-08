package catalog

import (
	"context"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/paging"

	"github.com/jackc/pgx/v5"
)

func (s *Service) GetZone(ctx context.Context, actor access.Actor, id int64) (Zone, error) {
	if err := requireRead(actor, access.Operator, access.Admin, access.Client); err != nil {
		return Zone{}, err
	}
	zone, err := s.store.getZone(ctx, id)
	if err != nil {
		return Zone{}, err
	}
	if actor.Role == access.Client && !zone.IsActive {
		return Zone{}, apperr.Missing()
	}
	return zone, nil
}

func (s *Service) ListZones(ctx context.Context, actor access.Actor, filter ActiveFilter) (paging.Page[Zone], error) {
	if err := requireRead(actor, access.Operator, access.Admin, access.Client); err != nil {
		return paging.Page[Zone]{}, err
	}
	filter.clientOnly = actor.Role == access.Client
	return s.store.listZones(ctx, filter)
}

func (s *Service) CreateZone(ctx context.Context, actor access.Actor, input ZoneInput) (Zone, error) {
	if err := input.normalize(); err != nil {
		return Zone{}, err
	}
	var zone Zone
	err := s.withWriteTransaction(ctx, actor, access.Admin, func(tx pgx.Tx) error {
		var err error
		zone, err = insertZone(ctx, tx, input)
		return err
	})
	return zone, err
}

func (s *Service) UpdateZone(ctx context.Context, actor access.Actor, id int64, input ZoneInput) (Zone, error) {
	if err := input.normalize(); err != nil {
		return Zone{}, err
	}
	var zone Zone
	err := s.withWriteTransaction(ctx, actor, access.Admin, func(tx pgx.Tx) error {
		var err error
		zone, err = updateZone(ctx, tx, id, input)
		return err
	})
	return zone, err
}

func (s *Service) DeleteZone(ctx context.Context, actor access.Actor, id int64) error {
	return s.withWriteTransaction(ctx, actor, access.Admin, func(tx pgx.Tx) error { return deleteZone(ctx, tx, id) })
}
