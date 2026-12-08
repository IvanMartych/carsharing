package catalog

import (
	"context"
	"github.com/jackc/pgx/v5"
)

func validateImportReferences(ctx context.Context, tx pgx.Tx, cars []importedCar, payload []byte) ([]ImportIssue, error) {
	modelIDs := make([]int64, 0, len(cars))
	for _, car := range cars {
		modelIDs = append(modelIDs, car.ModelID)
	}
	if _, err := tx.Exec(ctx, "SELECT id FROM public.car_models WHERE id=ANY($1::bigint[]) ORDER BY id FOR SHARE", modelIDs); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT x.line,CASE WHEN m.id IS NULL THEN 'model_id' WHEN c.id IS NULL THEN 'tariff_category_id'
			WHEN x.fuel::numeric>m.tank_capacity_l THEN 'fuel_l' ELSE 'duplicate' END
		FROM jsonb_to_recordset($1) AS x(line integer,vin text,registration text,model_id bigint,category_id bigint,fuel text)
		LEFT JOIN public.car_models m ON m.id=x.model_id LEFT JOIN public.tariff_categories c ON c.id=x.category_id
		WHERE m.id IS NULL OR c.id IS NULL OR x.fuel::numeric>m.tank_capacity_l
			OR EXISTS(SELECT 1 FROM public.cars existing WHERE existing.vin=x.vin OR existing.registration_number=x.registration)
		ORDER BY x.line
	`, payload)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	issues := make([]ImportIssue, 0)
	for rows.Next() {
		var line int
		var field string
		if err := rows.Scan(&line, &field); err != nil {
			return nil, err
		}
		issues = append(issues, ImportIssue{line, field, "Ссылка отсутствует, топливо выше бака или машина уже существует"})
	}
	return issues, rows.Err()
}

func insertImportedCars(ctx context.Context, tx pgx.Tx, payload []byte) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO public.cars(vin,registration_number,model_id,tariff_category_id,status,fuel_l,latitude,longitude,maintenance_note)
		SELECT vin,registration,model_id,category_id,status,fuel::numeric,latitude::numeric,longitude::numeric,maintenance_note
		FROM jsonb_to_recordset($1) AS x(vin text,registration text,model_id bigint,category_id bigint,status text,
			fuel text,latitude text,longitude text,maintenance_note text)
	`, payload)
	return err
}
