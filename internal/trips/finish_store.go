package trips

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type finishCalculation struct {
	DistanceM         string
	FuelUsedL         string
	TotalPriceKopecks int64
	FuelSufficient    bool
}

func calculateFinish(ctx context.Context, tx pgx.Tx, id int64, command finishCommand, moment time.Time) (finishCalculation, error) {
	var calculation finishCalculation
	err := tx.QueryRow(ctx, `
		WITH measured AS (
			SELECT t.start_fuel_l,t.consumption_l_per_100km,t.started_at,p.price_per_minute_kopecks,p.billing_rule,
				public.geo_distance_m(t.start_latitude::double precision,t.start_longitude::double precision,
					$2::text::double precision,$3::text::double precision) AS distance_m
			FROM public.trips t JOIN public.tariff_prices p ON p.id=t.tariff_price_id WHERE t.id=$1
		), calculated AS (
			SELECT distance_m,start_fuel_l,public.calculate_fuel_used(distance_m,consumption_l_per_100km) AS fuel_used_l,
				public.calculate_trip_price(started_at,$4,price_per_minute_kopecks,billing_rule) AS total
			FROM measured
		)
		SELECT distance_m::text,fuel_used_l::text,total,fuel_used_l<=start_fuel_l FROM calculated
	`, id, command.Latitude, command.Longitude, moment).Scan(&calculation.DistanceM, &calculation.FuelUsedL, &calculation.TotalPriceKopecks, &calculation.FuelSufficient)
	return calculation, err
}

func finishTrip(ctx context.Context, tx pgx.Tx, id, zoneID int64, command finishCommand, moment time.Time, calculation finishCalculation) error {
	_, err := tx.Exec(ctx, `
		UPDATE public.trips SET ended_at=$2,end_latitude=$3::text::numeric,end_longitude=$4::text::numeric,
			finish_zone_id=$5,distance_m=$6::text::numeric,fuel_used_l=$7::text::numeric,total_price_kopecks=$8
		WHERE id=$1
	`, id, moment, command.Latitude, command.Longitude, zoneID, calculation.DistanceM, calculation.FuelUsedL, calculation.TotalPriceKopecks)
	return err
}

func updateFinishedCar(ctx context.Context, tx pgx.Tx, id int64) error {
	_, err := tx.Exec(ctx, `
		UPDATE public.cars c SET latitude=t.end_latitude,longitude=t.end_longitude,
			fuel_l=t.start_fuel_l-t.fuel_used_l,location_updated_at=t.ended_at
		FROM public.trips t JOIN public.bookings b ON b.id=t.booking_id
		WHERE t.id=$1 AND c.vin=b.car_vin
	`, id)
	return err
}

func insertPayment(ctx context.Context, tx pgx.Tx, id int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO public.payments (trip_id,paid_at,amount_kopecks)
		SELECT id,ended_at,total_price_kopecks FROM public.trips WHERE id=$1
	`, id)
	return err
}
