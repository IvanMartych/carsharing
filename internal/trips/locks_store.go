package trips

import (
	"context"
	"errors"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/bookings"

	"github.com/jackc/pgx/v5"
)

func operationTime(ctx context.Context, tx pgx.Tx) (time.Time, error) {
	var moment time.Time
	err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&moment)
	return moment, err
}

func lockClient(ctx context.Context, tx pgx.Tx, id int64) error {
	var role access.Role
	var active bool
	if err := tx.QueryRow(ctx, "SELECT role,is_active FROM public.users WHERE id=$1 FOR UPDATE", id).Scan(&role, &active); err != nil {
		return err
	}
	if role != access.Client || !active {
		return apperr.Denied()
	}
	return nil
}

func lockCar(ctx context.Context, tx pgx.Tx, vin string) error {
	var existing string
	return tx.QueryRow(ctx, "SELECT vin FROM public.cars WHERE vin=$1 FOR UPDATE", vin).Scan(&existing)
}

func lockCarModel(ctx context.Context, tx pgx.Tx, vin string) error {
	var modelID int64
	if err := tx.QueryRow(ctx, "SELECT model_id FROM public.cars WHERE vin=$1", vin).Scan(&modelID); err != nil {
		return err
	}
	// Проверка вместимости бака в cars_guard тоже берёт SHARE на модель.
	// Берём её заранее, чтобы UPDATE машины не ждал новую блокировку после выбора времени.
	var existing int64
	return tx.QueryRow(ctx, "SELECT id FROM public.car_models WHERE id=$1 FOR SHARE", modelID).Scan(&existing)
}

func lockCarAndCategory(ctx context.Context, tx pgx.Tx, vin string) error {
	var category int64
	if err := tx.QueryRow(ctx, "SELECT tariff_category_id FROM public.cars WHERE vin=$1 FOR UPDATE", vin).Scan(&category); err != nil {
		return err
	}
	var existing int64
	return tx.QueryRow(ctx, "SELECT id FROM public.tariff_categories WHERE id=$1 FOR SHARE", category).Scan(&existing)
}

const ownedBookingSQL = `SELECT id,user_id,car_vin,created_at,expires_at,status,closed_at
	FROM public.bookings WHERE id=$1 AND user_id=$2`

func scanBooking(row pgx.Row) (bookings.Booking, error) {
	var booking bookings.Booking
	err := row.Scan(&booking.ID, &booking.UserID, &booking.CarVIN, &booking.CreatedAt, &booking.ExpiresAt, &booking.Status, &booking.ClosedAt)
	return booking, err
}

func readOwnedBooking(ctx context.Context, reader rowReader, userID, id int64) (bookings.Booking, error) {
	return scanBooking(reader.QueryRow(ctx, ownedBookingSQL, id, userID))
}

func lockBooking(ctx context.Context, tx pgx.Tx, userID, id int64) (bookings.Booking, error) {
	return scanBooking(tx.QueryRow(ctx, ownedBookingSQL+" FOR UPDATE", id, userID))
}

func lockTrip(ctx context.Context, tx pgx.Tx, id int64) error {
	var existing int64
	return tx.QueryRow(ctx, "SELECT id FROM public.trips WHERE id=$1 FOR UPDATE", id).Scan(&existing)
}

func lockTripForBooking(ctx context.Context, tx pgx.Tx, id int64) (int64, error) {
	var tripID int64
	err := tx.QueryRow(ctx, "SELECT id FROM public.trips WHERE booking_id=$1 FOR UPDATE", id).Scan(&tripID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return tripID, err
}

func lockFinishZone(ctx context.Context, tx pgx.Tx, command finishCommand) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `
		SELECT id FROM public.finish_zones WHERE is_active
			AND public.geo_distance_m(center_latitude::double precision,center_longitude::double precision,
				$1::text::double precision,$2::text::double precision)<=radius_m
		ORDER BY id LIMIT 1 FOR SHARE
	`, command.Latitude, command.Longitude).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return id, err
}
