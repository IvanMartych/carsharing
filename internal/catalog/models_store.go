package catalog

import (
	"context"

	"carsharing/internal/apperr"
	"carsharing/internal/paging"

	"github.com/jackc/pgx/v5"
)

const modelColumns = `id, brand, model_name, model_year, transmission, seats, tank_capacity_l::text, consumption_l_per_100km::text, created_at, updated_at`

func scanModel(row pgx.Row) (Model, error) {
	var model Model
	err := row.Scan(&model.ID, &model.Brand, &model.ModelName, &model.ModelYear, &model.Transmission, &model.Seats, &model.TankCapacityL, &model.ConsumptionLPer100km, &model.CreatedAt, &model.UpdatedAt)
	return model, err
}

func (s *store) getModel(ctx context.Context, id int64) (Model, error) {
	return scanModel(s.pool.QueryRow(ctx, "SELECT "+modelColumns+" FROM public.car_models WHERE id = $1", id))
}

func (s *store) listModels(ctx context.Context, filter paging.Query) (paging.Page[Model], error) {
	result := paging.Empty[Model](filter)
	order, err := filter.Order(map[string]string{"id": "id", "brand": "brand", "model_name": "model_name", "model_year": "model_year"}, "id")
	if err != nil {
		return result, err
	}
	condition := ` WHERE ($1 = '' OR strpos(lower(brand || ' ' || model_name), lower($1)) > 0)`
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM public.car_models"+condition, filter.Search).Scan(&result.Total); err != nil {
		return result, err
	}
	rows, err := s.pool.Query(ctx, "SELECT "+modelColumns+" FROM public.car_models"+condition+" ORDER BY "+order+" LIMIT $2 OFFSET $3", filter.Search, filter.Limit, filter.Offset)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		model, err := scanModel(rows)
		if err != nil {
			return result, err
		}
		result.Items = append(result.Items, model)
	}
	return result, rows.Err()
}

func insertModel(ctx context.Context, tx pgx.Tx, input ModelInput) (Model, error) {
	return scanModel(tx.QueryRow(ctx, `
INSERT INTO public.car_models (brand, model_name, model_year, transmission, seats, tank_capacity_l, consumption_l_per_100km)
VALUES ($1, $2, $3, $4, $5, $6::text::numeric, $7::text::numeric) RETURNING `+modelColumns, input.Brand, input.ModelName, input.ModelYear, input.Transmission, input.Seats, input.TankCapacityL, input.ConsumptionLPer100km))
}

func updateModel(ctx context.Context, tx pgx.Tx, id int64, input ModelInput) (Model, error) {
	return scanModel(tx.QueryRow(ctx, `
UPDATE public.car_models SET brand = $2, model_name = $3, model_year = $4, transmission = $5, seats = $6, tank_capacity_l = $7::text::numeric, consumption_l_per_100km = $8::text::numeric
WHERE id = $1 RETURNING `+modelColumns, id, input.Brand, input.ModelName, input.ModelYear, input.Transmission, input.Seats, input.TankCapacityL, input.ConsumptionLPer100km))
}

func deleteModel(ctx context.Context, tx pgx.Tx, id int64) error {
	result, err := tx.Exec(ctx, "DELETE FROM public.car_models WHERE id = $1", id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return apperr.Missing()
	}
	return nil
}
