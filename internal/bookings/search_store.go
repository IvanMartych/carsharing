package bookings

import (
	"context"

	"carsharing/internal/paging"
)

const availableCarsSQL = `
	WITH candidates AS (
		SELECT c.vin,c.registration_number,m.brand,m.model_name,m.model_year,m.transmission,m.seats,
			category.id AS tariff_category_id,category.name AS category_name,c.fuel_l,c.latitude,c.longitude,
			p.id AS tariff_price_id,p.price_per_minute_kopecks,p.billing_rule,
			public.geo_distance_m($1,$2,c.latitude::double precision,c.longitude::double precision) AS distance_m
		FROM public.cars c
		JOIN public.car_models m ON m.id=c.model_id
		JOIN public.tariff_categories category ON category.id=c.tariff_category_id
		JOIN public.tariff_prices p ON p.tariff_category_id=category.id
			AND p.valid_from<=$5 AND (p.valid_to IS NULL OR p.valid_to>$5)
		WHERE c.status='in_service' AND (c.unavailable_until IS NULL OR c.unavailable_until<=$5)
			AND c.fuel_l>=$4::text::numeric AND category.is_active
			AND ($6='' OR strpos(lower(m.brand||' '||m.model_name||' '||c.vin),lower($6))>0)
			AND ($7::bigint=0 OR category.id=$7) AND ($8='' OR m.transmission=$8)
			AND m.seats>=$9 AND ($10::bigint=0 OR p.price_per_minute_kopecks<=$10)
			AND NOT EXISTS(SELECT 1 FROM public.bookings b WHERE b.car_vin=c.vin AND b.status='active' AND b.expires_at>$5)
			AND NOT EXISTS(SELECT 1 FROM public.trips t JOIN public.bookings b ON b.id=t.booking_id
				WHERE b.car_vin=c.vin AND t.ended_at IS NULL)
	), eligible AS (SELECT vin,registration_number,brand,model_name,model_year,transmission,seats,
		tariff_category_id,category_name,fuel_l,latitude,longitude,tariff_price_id,price_per_minute_kopecks,billing_rule,distance_m
		FROM candidates WHERE distance_m<=$3::text::numeric)
`

func (s *Service) search(ctx context.Context, filter SearchFilter, order string) (SearchResult, error) {
	result := SearchResult{Page: paging.Empty[AvailableCar](filter.Query)}
	if err := s.pool.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&result.CheckedAt); err != nil {
		return result, err
	}
	arguments := []any{*filter.Latitude, *filter.Longitude, filter.RadiusM, s.options.MinimumFuelL, result.CheckedAt,
		filter.Search, filter.CategoryID, filter.Transmission, filter.MinimumSeats, filter.MaximumPriceKopecks}
	if err := s.pool.QueryRow(ctx, availableCarsSQL+" SELECT count(*) FROM eligible", arguments...).Scan(&result.Total); err != nil {
		return result, err
	}
	arguments = append(arguments, filter.Limit, filter.Offset)
	// Сортировка выполняется по numeric, преобразование в строку — только в проекции.
	rows, err := s.pool.Query(ctx, availableCarsSQL+`
		SELECT vin,registration_number,brand,model_name,model_year,transmission,seats,
			tariff_category_id,category_name,fuel_l::text,latitude::double precision,longitude::double precision,
			tariff_price_id,price_per_minute_kopecks,billing_rule,distance_m::text
		FROM eligible ORDER BY `+order+" LIMIT $11 OFFSET $12", arguments...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var car AvailableCar
		if err := rows.Scan(&car.VIN, &car.RegistrationNumber, &car.Brand, &car.ModelName, &car.ModelYear, &car.Transmission, &car.Seats,
			&car.TariffCategoryID, &car.CategoryName, &car.FuelL, &car.Latitude, &car.Longitude,
			&car.TariffPriceID, &car.PricePerMinuteKopecks, &car.BillingRule, &car.DistanceM); err != nil {
			return result, err
		}
		result.Items = append(result.Items, car)
	}
	return result, rows.Err()
}
