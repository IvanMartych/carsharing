package bookings

import (
	"context"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/apperr"

	"github.com/jackc/pgx/v5"
)

const bookingColumns = `id,user_id,car_vin,created_at,expires_at,status,closed_at`

func scanBooking(row pgx.Row) (Booking, error) {
	var booking Booking
	err := row.Scan(&booking.ID, &booking.UserID, &booking.CarVIN, &booking.CreatedAt, &booking.ExpiresAt, &booking.Status, &booking.ClosedAt)
	return booking, err
}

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

func lockCarAndCategory(ctx context.Context, tx pgx.Tx, vin string) error {
	var categoryID int64
	if err := tx.QueryRow(ctx, "SELECT tariff_category_id FROM public.cars WHERE vin=$1 FOR UPDATE", vin).Scan(&categoryID); err != nil {
		return err
	}
	var existing int64
	return tx.QueryRow(ctx, "SELECT id FROM public.tariff_categories WHERE id=$1 FOR SHARE", categoryID).Scan(&existing)
}

func lockBooking(ctx context.Context, tx pgx.Tx, userID, id int64) (Booking, error) {
	return scanBooking(tx.QueryRow(ctx, "SELECT "+bookingColumns+" FROM public.bookings WHERE id=$1 AND user_id=$2 FOR UPDATE", id, userID))
}

func expireRelevant(ctx context.Context, tx pgx.Tx, userID int64, vin string, moment time.Time) error {
	// Истечение только освобождает ресурс. Дополнительных блокировок чужих клиентов
	// после машины здесь нет; строки броней всегда берутся по возрастанию id.
	_, err := tx.Exec(ctx, `
		WITH stale AS MATERIALIZED (
			SELECT id FROM public.bookings
			WHERE status='active' AND expires_at<=$3 AND (user_id=$1 OR car_vin=$2)
			ORDER BY id FOR UPDATE
		)
		UPDATE public.bookings b SET status='expired',closed_at=b.expires_at
		FROM stale WHERE b.id=stale.id AND b.status='active' AND b.expires_at<=$3
	`, userID, vin, moment)
	return err
}

func lockRelevantBookings(ctx context.Context, tx pgx.Tx, userID int64, vin string) error {
	_, err := tx.Exec(ctx, `
		SELECT id FROM public.bookings WHERE status='active' AND (user_id=$1 OR car_vin=$2)
		ORDER BY id FOR UPDATE
	`, userID, vin)
	return err
}

func checkAvailability(ctx context.Context, tx pgx.Tx, userID int64, vin string, moment time.Time, minimumFuel string) error {
	var clientBusy, carBusy, available bool
	err := tx.QueryRow(ctx, `
		SELECT
			EXISTS(SELECT 1 FROM public.bookings WHERE user_id=$1 AND status='active' AND expires_at>$3)
			OR EXISTS(SELECT 1 FROM public.trips t JOIN public.bookings b ON b.id=t.booking_id
				WHERE b.user_id=$1 AND t.ended_at IS NULL),
			EXISTS(SELECT 1 FROM public.bookings WHERE car_vin=$2 AND status='active' AND expires_at>$3)
			OR EXISTS(SELECT 1 FROM public.trips t JOIN public.bookings b ON b.id=t.booking_id
				WHERE b.car_vin=$2 AND t.ended_at IS NULL),
			EXISTS(SELECT 1 FROM public.cars c JOIN public.tariff_categories category ON category.id=c.tariff_category_id
				WHERE c.vin=$2 AND c.status='in_service' AND (c.unavailable_until IS NULL OR c.unavailable_until<=$3)
				AND c.fuel_l>=$4::text::numeric AND category.is_active
				AND EXISTS(SELECT 1 FROM public.tariff_prices p WHERE p.tariff_category_id=category.id
					AND p.valid_from<=$3 AND (p.valid_to IS NULL OR p.valid_to>$3)))
	`, userID, vin, moment, minimumFuel).Scan(&clientBusy, &carBusy, &available)
	if err != nil {
		return err
	}
	if clientBusy {
		return conflict("CLIENT_HAS_ACTIVE_RENTAL", "У вас уже есть действующая бронь или поездка")
	}
	if carBusy {
		return conflict("CAR_BUSY", "Автомобиль уже занят")
	}
	if !available {
		return conflict("CAR_UNAVAILABLE", "Автомобиль сейчас недоступен для бронирования")
	}
	return nil
}

func insertBooking(ctx context.Context, tx pgx.Tx, userID int64, vin string, moment time.Time, ttl time.Duration) (Booking, error) {
	return scanBooking(tx.QueryRow(ctx, `
		INSERT INTO public.bookings (user_id,car_vin,created_at,expires_at)
		VALUES ($1,$2,$3,$3::timestamptz+$4::bigint*interval '1 second') RETURNING `+bookingColumns,
		userID, vin, moment, int64(ttl/time.Second)))
}

func closeBooking(ctx context.Context, tx pgx.Tx, id int64, status string, moment time.Time) (Booking, error) {
	return scanBooking(tx.QueryRow(ctx, `
		UPDATE public.bookings SET status=$2,closed_at=$3 WHERE id=$1 RETURNING `+bookingColumns, id, status, moment))
}
