package catalog

import (
	"context"

	"carsharing/internal/apperr"
	"carsharing/internal/paging"
	"carsharing/internal/validation"

	"github.com/jackc/pgx/v5"
)

const carColumns = `vin, registration_number, model_id, tariff_category_id, status, fuel_l::text,
	latitude::double precision, longitude::double precision, location_updated_at, unavailable_until, created_at, updated_at, maintenance_note`

func scanCar(row pgx.Row) (Car, error) {
	var car Car
	err := row.Scan(&car.VIN, &car.RegistrationNumber, &car.ModelID, &car.TariffCategoryID, &car.Status, &car.FuelL,
		&car.Latitude, &car.Longitude, &car.LocationUpdatedAt, &car.UnavailableUntil, &car.CreatedAt, &car.UpdatedAt, &car.MaintenanceNote)
	return car, err
}

func (s *store) getCar(ctx context.Context, vin string) (Car, error) {
	return scanCar(s.pool.QueryRow(ctx, "SELECT "+carColumns+" FROM public.cars WHERE vin = $1", vin))
}

func (s *store) listCars(ctx context.Context, filter CarFilter) (paging.Page[Car], error) {
	result := paging.Empty[Car](filter.Query)
	order, err := filter.Order(map[string]string{"vin": "vin", "registration_number": "registration_number", "fuel_l": "fuel_l", "status": "status"}, "vin")
	if err != nil {
		return result, err
	}
	condition := ` WHERE ($1 = '' OR strpos(lower(vin || ' ' || registration_number), lower($1)) > 0)
		AND ($2 = '' OR (CASE WHEN unavailable_until > statement_timestamp() THEN 'maintenance' ELSE status END) = $2) AND ($3::bigint = 0 OR model_id = $3) AND ($4::bigint = 0 OR tariff_category_id = $4)`
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM public.cars"+condition,
		filter.Search, filter.Status, filter.ModelID, filter.CategoryID).Scan(&result.Total); err != nil {
		return result, err
	}
	rows, err := s.pool.Query(ctx, "SELECT "+carColumns+" FROM public.cars"+condition+" ORDER BY "+order+" LIMIT $5 OFFSET $6",
		filter.Search, filter.Status, filter.ModelID, filter.CategoryID, filter.Limit, filter.Offset)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		car, err := scanCar(rows)
		if err != nil {
			return result, err
		}
		result.Items = append(result.Items, car)
	}
	return result, rows.Err()
}

func insertCar(ctx context.Context, tx pgx.Tx, input NewCarInput) (Car, error) {
	return scanCar(tx.QueryRow(ctx, `
		INSERT INTO public.cars (vin, registration_number, model_id, tariff_category_id, status, fuel_l, latitude, longitude, unavailable_until, maintenance_note)
		VALUES ($1, $2, $3, $4, $5, $6::text::numeric, $7::text::numeric, $8::text::numeric, $9, $10)
		RETURNING `+carColumns, input.VIN, input.RegistrationNumber, input.ModelID, input.TariffCategoryID,
		input.Status, input.FuelL, validation.CoordinateText(*input.Latitude), validation.CoordinateText(*input.Longitude), input.UnavailableUntil, input.MaintenanceNote))
}

func updateCar(ctx context.Context, tx pgx.Tx, vin string, input CarInput) (Car, error) {
	return scanCar(tx.QueryRow(ctx, `
		UPDATE public.cars SET registration_number = $2, tariff_category_id = $3, status = $4, fuel_l = $5::text::numeric,
		    location_updated_at = CASE WHEN (latitude, longitude) IS DISTINCT FROM ($6::text::numeric, $7::text::numeric)
		        THEN clock_timestamp() ELSE location_updated_at END,
		    latitude = $6::text::numeric, longitude = $7::text::numeric, unavailable_until = $8, maintenance_note = $9
		WHERE vin = $1 RETURNING `+carColumns, vin, input.RegistrationNumber, input.TariffCategoryID, input.Status,
		input.FuelL, validation.CoordinateText(*input.Latitude), validation.CoordinateText(*input.Longitude), input.UnavailableUntil, input.MaintenanceNote))
}

func deleteCar(ctx context.Context, tx pgx.Tx, vin string) error {
	result, err := tx.Exec(ctx, "DELETE FROM public.cars WHERE vin = $1", vin)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return apperr.Missing()
	}
	return nil
}

func lockFreeCar(ctx context.Context, tx pgx.Tx, vin string) error {
	var existing string
	if err := tx.QueryRow(ctx, "SELECT vin FROM public.cars WHERE vin = $1 FOR UPDATE", vin).Scan(&existing); err != nil {
		return err
	}
	var busy bool
	if err := tx.QueryRow(ctx, `
		WITH moment AS (SELECT clock_timestamp() AS checked)
		SELECT EXISTS(SELECT 1 FROM public.bookings, moment WHERE car_vin = $1 AND status = 'active' AND expires_at > checked)
		    OR EXISTS(SELECT 1 FROM public.trips AS trip JOIN public.bookings AS booking ON booking.id = trip.booking_id
		        WHERE booking.car_vin = $1 AND trip.ended_at IS NULL)
	`, vin).Scan(&busy); err != nil {
		return err
	}
	if busy {
		return &apperr.Error{Kind: apperr.Conflict, Code: "CAR_BUSY", Message: "Нельзя изменять автомобиль с действующей бронью или поездкой"}
	}
	return nil
}
