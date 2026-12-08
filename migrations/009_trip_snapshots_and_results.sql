CREATE FUNCTION public.guard_trip_start_snapshot() RETURNS trigger
LANGUAGE plpgsql VOLATILE SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    eligible boolean;
BEGIN
    -- Завершённая история может загружаться отдельно: её снимки не обязаны
    -- совпадать с сегодняшним состоянием автомобиля.
    IF NEW.ended_at IS NOT NULL THEN RETURN NEW; END IF;
    -- trips_00_rental_lock уже заблокировал клиента, машину и категорию.
    SELECT u.is_active AND u.role = 'client' AND c.status = 'in_service'
        AND (c.unavailable_until IS NULL OR c.unavailable_until <= NEW.started_at)
        AND category.is_active AND p.tariff_category_id = c.tariff_category_id
        AND NEW.started_at >= b.created_at AND NEW.started_at < b.expires_at
        AND b.status IN ('active', 'used')
        AND ROW(NEW.start_latitude, NEW.start_longitude, NEW.start_fuel_l, NEW.consumption_l_per_100km)
            IS NOT DISTINCT FROM ROW(c.latitude, c.longitude, c.fuel_l, m.consumption_l_per_100km)
    INTO eligible
    FROM public.bookings b JOIN public.users u ON u.id = b.user_id
    JOIN public.cars c ON c.vin = b.car_vin
    JOIN public.car_models m ON m.id = c.model_id
    JOIN public.tariff_categories category ON category.id = c.tariff_category_id
    JOIN public.tariff_prices p ON p.id = NEW.tariff_price_id
    WHERE b.id = NEW.booking_id;
    IF FOUND AND NOT eligible THEN
        RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'trips_start_matches_car',
            MESSAGE = 'Trip start snapshot or eligibility does not match the locked car';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER trips_10_start_snapshot BEFORE INSERT ON public.trips
    FOR EACH ROW EXECUTE FUNCTION public.guard_trip_start_snapshot();

CREATE FUNCTION public.guard_trip_result() RETURNS trigger
LANGUAGE plpgsql VOLATILE SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    rate bigint;
    rule text;
    category_id bigint;
    expected_distance numeric;
    expected_fuel numeric;
    expected_price bigint;
    zone_valid boolean;
BEGIN
    IF NEW.ended_at IS NULL THEN RETURN NEW; END IF;
    IF TG_OP = 'UPDATE' THEN
        IF OLD.ended_at IS NOT NULL THEN RETURN NEW; END IF;
        -- При живом завершении текущая выбранная зона должна разрешать точку.
        PERFORM id FROM public.finish_zones WHERE id = NEW.finish_zone_id FOR SHARE;
        SELECT is_active AND public.geo_distance_m(center_latitude::double precision,
            center_longitude::double precision, NEW.end_latitude::double precision,
            NEW.end_longitude::double precision) <= radius_m
        INTO zone_valid FROM public.finish_zones WHERE id = NEW.finish_zone_id;
        IF NOT coalesce(zone_valid, false) THEN
            RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'trips_finish_zone_valid',
                MESSAGE = 'Trip must finish inside an active zone';
        END IF;
    ELSE
        -- Историческая вставка сверяется с тарифом, но не с сегодняшней зоной.
        SELECT tariff_category_id INTO category_id FROM public.tariff_prices WHERE id = NEW.tariff_price_id;
        PERFORM id FROM public.tariff_categories WHERE id = category_id FOR SHARE;
    END IF;
    SELECT price_per_minute_kopecks, billing_rule INTO rate, rule
    FROM public.tariff_prices WHERE id = NEW.tariff_price_id;
    IF NOT FOUND THEN RETURN NEW; END IF; -- Ошибку ссылки выдаст FK.
    expected_distance := public.geo_distance_m(NEW.start_latitude::double precision,
        NEW.start_longitude::double precision, NEW.end_latitude::double precision, NEW.end_longitude::double precision);
    expected_fuel := public.calculate_fuel_used(expected_distance, NEW.consumption_l_per_100km);
    expected_price := public.calculate_trip_price(NEW.started_at, NEW.ended_at, rate, rule);
    IF ROW(NEW.distance_m, NEW.fuel_used_l, NEW.total_price_kopecks)
       IS DISTINCT FROM ROW(expected_distance, expected_fuel, expected_price) THEN
        RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'trips_result_matches_calculation',
            MESSAGE = 'Stored trip results do not match the authoritative calculations';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER trips_20_result BEFORE INSERT OR UPDATE ON public.trips
    FOR EACH ROW EXECUTE FUNCTION public.guard_trip_result();
REVOKE ALL ON FUNCTION public.guard_trip_start_snapshot() FROM PUBLIC;
REVOKE ALL ON FUNCTION public.guard_trip_result() FROM PUBLIC;
