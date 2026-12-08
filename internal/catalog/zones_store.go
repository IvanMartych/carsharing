package catalog

import (
	"context"

	"carsharing/internal/apperr"
	"carsharing/internal/paging"
	"carsharing/internal/validation"

	"github.com/jackc/pgx/v5"
)

const zoneColumns = `id, name, center_latitude::double precision, center_longitude::double precision, radius_m::text, is_active, created_at, updated_at`

func scanZone(row pgx.Row) (Zone, error) {
	var zone Zone
	err := row.Scan(&zone.ID, &zone.Name, &zone.CenterLatitude, &zone.CenterLongitude, &zone.RadiusM, &zone.IsActive, &zone.CreatedAt, &zone.UpdatedAt)
	return zone, err
}

func (s *store) getZone(ctx context.Context, id int64) (Zone, error) {
	return scanZone(s.pool.QueryRow(ctx, "SELECT "+zoneColumns+" FROM public.finish_zones WHERE id = $1", id))
}

func (s *store) listZones(ctx context.Context, filter ActiveFilter) (paging.Page[Zone], error) {
	result := paging.Empty[Zone](filter.Query)
	order, err := filter.Query.Order(map[string]string{"id": "id", "name": "name", "radius_m": "radius_m"}, "id")
	if err != nil {
		return result, err
	}
	condition := ` WHERE ($1 = '' OR strpos(lower(name), lower($1)) > 0) AND ($2::boolean IS NULL OR is_active = $2) AND (NOT $3::boolean OR is_active)`
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM public.finish_zones"+condition, filter.Search, filter.IsActive, filter.clientOnly).Scan(&result.Total); err != nil {
		return result, err
	}
	rows, err := s.pool.Query(ctx, "SELECT "+zoneColumns+" FROM public.finish_zones"+condition+" ORDER BY "+order+" LIMIT $4 OFFSET $5", filter.Search, filter.IsActive, filter.clientOnly, filter.Limit, filter.Offset)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		zone, err := scanZone(rows)
		if err != nil {
			return result, err
		}
		result.Items = append(result.Items, zone)
	}
	return result, rows.Err()
}

func insertZone(ctx context.Context, tx pgx.Tx, input ZoneInput) (Zone, error) {
	return scanZone(tx.QueryRow(ctx, `
INSERT INTO public.finish_zones (name, center_latitude, center_longitude, radius_m, is_active)
VALUES ($1, $2::text::numeric, $3::text::numeric, $4::text::numeric, $5) RETURNING `+zoneColumns, input.Name, validation.CoordinateText(*input.CenterLatitude), validation.CoordinateText(*input.CenterLongitude), input.RadiusM, *input.IsActive))
}

func updateZone(ctx context.Context, tx pgx.Tx, id int64, input ZoneInput) (Zone, error) {
	return scanZone(tx.QueryRow(ctx, `
UPDATE public.finish_zones SET name = $2, center_latitude = $3::text::numeric, center_longitude = $4::text::numeric, radius_m = $5::text::numeric, is_active = $6
WHERE id = $1 RETURNING `+zoneColumns, id, input.Name, validation.CoordinateText(*input.CenterLatitude), validation.CoordinateText(*input.CenterLongitude), input.RadiusM, *input.IsActive))
}

func deleteZone(ctx context.Context, tx pgx.Tx, id int64) error {
	result, err := tx.Exec(ctx, "DELETE FROM public.finish_zones WHERE id = $1", id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return apperr.Missing()
	}
	return nil
}
