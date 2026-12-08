package trips

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

func chooseStartPrice(ctx context.Context, tx pgx.Tx, userID, bookingID int64, vin string, moment time.Time, minimumFuel string) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `
		SELECT p.id FROM public.cars c
		JOIN public.tariff_categories category ON category.id=c.tariff_category_id
		JOIN public.tariff_prices p ON p.tariff_category_id=category.id
		WHERE c.vin=$1 AND c.status='in_service' AND (c.unavailable_until IS NULL OR c.unavailable_until<=$2)
			AND c.fuel_l>=$3::text::numeric AND category.is_active
			AND p.valid_from<=$2 AND (p.valid_to IS NULL OR p.valid_to>$2)
			AND NOT EXISTS(SELECT 1 FROM public.bookings b WHERE b.id<>$4 AND b.status='active'
				AND b.expires_at>$2 AND (b.user_id=$5 OR b.car_vin=$1))
			AND NOT EXISTS(SELECT 1 FROM public.trips t JOIN public.bookings b ON b.id=t.booking_id
				WHERE t.ended_at IS NULL AND (b.user_id=$5 OR b.car_vin=$1))
	`, vin, moment, minimumFuel, bookingID, userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, conflict("CAR_UNAVAILABLE", "Автомобиль сейчас недоступен для начала поездки")
	}
	return id, err
}

func useBooking(ctx context.Context, tx pgx.Tx, id int64, moment time.Time) error {
	_, err := tx.Exec(ctx, "UPDATE public.bookings SET status='used',closed_at=$2 WHERE id=$1", id, moment)
	return err
}

func expireBooking(ctx context.Context, tx pgx.Tx, id int64) error {
	_, err := tx.Exec(ctx, "UPDATE public.bookings SET status='expired',closed_at=expires_at WHERE id=$1 AND status='active'", id)
	return err
}

func insertTrip(ctx context.Context, tx pgx.Tx, bookingID, priceID int64, vin string, moment time.Time) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `
		INSERT INTO public.trips (booking_id,tariff_price_id,started_at,start_latitude,start_longitude,start_fuel_l,consumption_l_per_100km)
		SELECT $1,$2,$3,c.latitude,c.longitude,c.fuel_l,m.consumption_l_per_100km
		FROM public.cars c JOIN public.car_models m ON m.id=c.model_id WHERE c.vin=$4
		RETURNING id
	`, bookingID, priceID, moment, vin).Scan(&id)
	return id, err
}
