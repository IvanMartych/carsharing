package trips

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const tripColumns = `t.id,t.booking_id,b.user_id,b.car_vin,t.tariff_price_id,p.tariff_category_id,
	p.price_per_minute_kopecks,p.billing_rule,t.started_at,t.start_latitude::double precision,
	t.start_longitude::double precision,t.start_fuel_l::text,t.consumption_l_per_100km::text,
	t.ended_at,t.end_latitude::double precision,t.end_longitude::double precision,t.finish_zone_id,
	t.distance_m::text,t.fuel_used_l::text,t.total_price_kopecks,
	public.trip_billable_minutes(t.started_at,t.ended_at),
	extract(epoch FROM t.ended_at-t.started_at)::numeric(20,6)::text,
	c.registration_number,m.brand,m.model_name,
	payment.id,payment.trip_id,payment.paid_at,payment.amount_kopecks`

const tripJoins = ` FROM public.trips t JOIN public.bookings b ON b.id=t.booking_id
	JOIN public.tariff_prices p ON p.id=t.tariff_price_id
	JOIN public.cars c ON c.vin=b.car_vin JOIN public.car_models m ON m.id=c.model_id
	LEFT JOIN public.payments payment ON payment.trip_id=t.id `

// Один список столбцов обслуживает чтение поездки и текущую поездку с часами сервера.
func scanTrip(row pgx.Row, trailing ...any) (Trip, error) {
	var trip Trip
	var paymentID, paymentTripID, amount *int64
	var paidAt *time.Time
	targets := []any{&trip.ID, &trip.BookingID, &trip.UserID, &trip.CarVIN, &trip.TariffPriceID, &trip.TariffCategoryID,
		&trip.PricePerMinuteKopecks, &trip.BillingRule, &trip.StartedAt, &trip.StartLatitude, &trip.StartLongitude,
		&trip.StartFuelL, &trip.ConsumptionLPer100km, &trip.EndedAt, &trip.EndLatitude, &trip.EndLongitude,
		&trip.FinishZoneID, &trip.DistanceM, &trip.FuelUsedL, &trip.TotalPriceKopecks, &trip.BillableMinutes, &trip.DurationSeconds,
		&trip.CarRegistrationNumber, &trip.CarBrand, &trip.CarModelName,
		&paymentID, &paymentTripID, &paidAt, &amount}
	err := row.Scan(append(targets, trailing...)...)
	if err != nil {
		return Trip{}, err
	}
	if paymentID != nil {
		trip.Payment = &Payment{ID: *paymentID, TripID: *paymentTripID, PaidAt: *paidAt, AmountKopecks: *amount}
	}
	return trip, nil
}

// Пул и транзакция имеют общую настоящую границу — чтение SQL-строки.
type rowReader interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func readOwnedTrip(ctx context.Context, reader rowReader, userID, id int64) (Trip, error) {
	return scanTrip(reader.QueryRow(ctx, "SELECT "+tripColumns+tripJoins+" WHERE t.id=$1 AND b.user_id=$2", id, userID))
}

func (s *Service) readCurrent(ctx context.Context, userID int64) (Current, error) {
	var current Current
	trip, err := scanTrip(s.pool.QueryRow(ctx, "SELECT "+tripColumns+",clock_timestamp()"+tripJoins+
		" WHERE b.user_id=$1 AND t.ended_at IS NULL", userID), &current.ServerTime)
	if errors.Is(err, pgx.ErrNoRows) {
		err = s.pool.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&current.ServerTime)
		return current, err
	}
	if err != nil {
		return current, err
	}
	current.Trip = &trip
	return current, nil
}
