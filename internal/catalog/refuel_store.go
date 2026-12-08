package catalog

import (
	"context"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/apperr"

	"github.com/jackc/pgx/v5"
)

func refuelTime(ctx context.Context, tx pgx.Tx) (time.Time, error) {
	var moment time.Time
	err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&moment)
	return moment, err
}

func lockRefuelOperator(ctx context.Context, tx pgx.Tx, id int64) error {
	var role access.Role
	var active bool
	if err := tx.QueryRow(ctx, "SELECT role,is_active FROM public.users WHERE id=$1 FOR UPDATE", id).Scan(&role, &active); err != nil {
		return err
	}
	if role != access.Operator || !active {
		return apperr.Denied()
	}
	return nil
}

func lockRefuelCar(ctx context.Context, tx pgx.Tx, vin string) error {
	var model int64
	if err := tx.QueryRow(ctx, "SELECT model_id FROM public.cars WHERE vin=$1", vin).Scan(&model); err != nil {
		return err
	}
	var existing int64
	if err := tx.QueryRow(ctx, "SELECT id FROM public.car_models WHERE id=$1 FOR SHARE", model).Scan(&existing); err != nil {
		return err
	}
	var status string
	if err := tx.QueryRow(ctx, "SELECT status FROM public.cars WHERE vin=$1 FOR UPDATE", vin).Scan(&status); err != nil {
		return err
	}
	if status == "retired" {
		return &apperr.Error{Kind: apperr.Conflict, Code: "CAR_RETIRED", Message: "Автомобиль выведен из эксплуатации"}
	}
	return nil
}

func checkRefuelAvailability(ctx context.Context, tx pgx.Tx, vin string, moment time.Time) error {
	var busy bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM public.bookings WHERE car_vin=$1 AND status='active' AND expires_at>$2)
			OR EXISTS(SELECT 1 FROM public.trips t JOIN public.bookings b ON b.id=t.booking_id
				WHERE b.car_vin=$1 AND t.ended_at IS NULL)
	`, vin, moment).Scan(&busy)
	if err != nil {
		return err
	}
	if busy {
		return &apperr.Error{Kind: apperr.Conflict, Code: "CAR_BUSY", Message: "Нельзя заправить автомобиль с действующей бронью или поездкой"}
	}
	return nil
}

func applyRefuel(ctx context.Context, tx pgx.Tx, vin, fuel string, moment time.Time, delay time.Duration) (Car, error) {
	return scanCar(tx.QueryRow(ctx, `
		UPDATE public.cars SET fuel_l=$2::text::numeric,unavailable_until=$3::timestamptz+$4::bigint*interval '1 second'
		WHERE vin=$1 RETURNING `+carColumns, vin, fuel, moment, int64(delay/time.Second)))
}
