CREATE FUNCTION public.trip_billable_minutes(started timestamptz, ended timestamptz)
RETURNS bigint LANGUAGE plpgsql IMMUTABLE STRICT PARALLEL SAFE
SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    IF NOT isfinite(started) OR NOT isfinite(ended) OR ended < started THEN
        RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'Invalid trip period';
    END IF;
    -- Секунды не усекаются: 60.000001 секунды уже означают две минуты.
    RETURN greatest(1, ceil(extract(epoch FROM ended - started) / 60))::bigint;
END;
$$;

CREATE FUNCTION public.calculate_trip_price(
    started timestamptz, ended timestamptz, rate_kopecks bigint, billing_rule text
) RETURNS bigint LANGUAGE plpgsql IMMUTABLE STRICT PARALLEL SAFE
SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    IF rate_kopecks <= 0 OR billing_rule <> 'ceil_minute_v1' THEN
        RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'Invalid billing conditions';
    END IF;
    -- numeric предотвращает промежуточное переполнение; bigint проверяет итог.
    RETURN (public.trip_billable_minutes(started, ended)::numeric * rate_kopecks)::bigint;
END;
$$;

CREATE FUNCTION public.calculate_fuel_used(distance_m numeric, consumption_l_per_100km numeric)
RETURNS numeric LANGUAGE plpgsql IMMUTABLE STRICT PARALLEL SAFE
SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    IF NOT (distance_m BETWEEN 0 AND 21000000)
       OR NOT (consumption_l_per_100km > 0 AND consumption_l_per_100km <= 100) THEN
        RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'Invalid fuel calculation arguments';
    END IF;
    -- Округление вверх до миллилитра; нулевой путь не расходует топливо.
    RETURN round(ceil(distance_m * consumption_l_per_100km / 100) / 1000, 3);
END;
$$;

REVOKE ALL ON FUNCTION public.trip_billable_minutes(timestamptz,timestamptz) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.calculate_trip_price(timestamptz,timestamptz,bigint,text) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.calculate_fuel_used(numeric,numeric) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.trip_billable_minutes(timestamptz,timestamptz) TO carsharing_runtime;
GRANT EXECUTE ON FUNCTION public.calculate_trip_price(timestamptz,timestamptz,bigint,text) TO carsharing_runtime;
GRANT EXECUTE ON FUNCTION public.calculate_fuel_used(numeric,numeric) TO carsharing_runtime;
