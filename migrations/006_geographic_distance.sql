-- Одна формула для поиска, будущей проверки зон и расчёта поездки.
CREATE FUNCTION public.geo_distance_m(
    latitude_a double precision, longitude_a double precision,
    latitude_b double precision, longitude_b double precision
) RETURNS numeric
LANGUAGE plpgsql IMMUTABLE STRICT PARALLEL SAFE
SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    haversine double precision;
BEGIN
    IF NOT (latitude_a BETWEEN -90 AND 90 AND latitude_b BETWEEN -90 AND 90
        AND longitude_a BETWEEN -180 AND 180 AND longitude_b BETWEEN -180 AND 180) THEN
        RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'Invalid geographic coordinates';
    END IF;
    haversine := power(sin(radians(latitude_b - latitude_a) / 2), 2)
        + cos(radians(latitude_a)) * cos(radians(latitude_b))
        * power(sin(radians(longitude_b - longitude_a) / 2), 2);
    RETURN round((6371000.0 * 2 * asin(sqrt(greatest(0.0, least(1.0, haversine)))))::numeric, 3);
END;
$$;
REVOKE ALL ON FUNCTION public.geo_distance_m(double precision,double precision,double precision,double precision) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.geo_distance_m(double precision,double precision,double precision,double precision) TO carsharing_runtime;
