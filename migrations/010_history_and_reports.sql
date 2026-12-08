CREATE VIEW public.v_trip_details AS
SELECT t.id AS trip_id,b.id AS booking_id,b.user_id,b.car_vin,p.id AS tariff_price_id,
    p.tariff_category_id,p.price_per_minute_kopecks,p.billing_rule,t.started_at,t.ended_at,
    t.start_latitude,t.start_longitude,t.end_latitude,t.end_longitude,t.start_fuel_l,
    t.consumption_l_per_100km,t.finish_zone_id,t.distance_m,t.fuel_used_l,t.total_price_kopecks,
    public.trip_billable_minutes(t.started_at,t.ended_at) AS billable_minutes,
    extract(epoch FROM t.ended_at-t.started_at) AS duration_seconds,
    pay.id AS payment_id,pay.paid_at,pay.amount_kopecks
FROM public.trips t JOIN public.bookings b ON b.id=t.booking_id
JOIN public.tariff_prices p ON p.id=t.tariff_price_id
LEFT JOIN public.payments pay ON pay.trip_id=t.id;

CREATE VIEW public.v_car_orders AS
SELECT b.id AS booking_id,b.user_id,b.car_vin,b.created_at,b.expires_at,
    CASE WHEN b.status='active' AND b.expires_at<=statement_timestamp() THEN 'expired' ELSE b.status END AS booking_status,
    CASE WHEN b.status='active' AND b.expires_at<=statement_timestamp() THEN b.expires_at ELSE b.closed_at END AS closed_at,
    t.id AS trip_id,t.started_at,t.ended_at,t.tariff_price_id,p.tariff_category_id,
    t.total_price_kopecks,t.distance_m,t.fuel_used_l,pay.id AS payment_id,pay.paid_at,pay.amount_kopecks
FROM public.bookings b LEFT JOIN public.trips t ON t.booking_id=b.id
LEFT JOIN public.tariff_prices p ON p.id=t.tariff_price_id
LEFT JOIN public.payments pay ON pay.trip_id=t.id;

CREATE MATERIALIZED VIEW public.mv_daily_car_stats AS
SELECT (t.ended_at AT TIME ZONE 'UTC')::date AS day,b.car_vin,p.tariff_category_id,
    count(*) AS completed_trips,sum(t.total_price_kopecks)::bigint AS revenue_kopecks,
    sum(extract(epoch FROM t.ended_at-t.started_at)) AS duration_seconds,
    sum(t.distance_m) AS distance_m
FROM public.trips t JOIN public.bookings b ON b.id=t.booking_id
JOIN public.tariff_prices p ON p.id=t.tariff_price_id
WHERE t.ended_at IS NOT NULL
GROUP BY (t.ended_at AT TIME ZONE 'UTC')::date,b.car_vin,p.tariff_category_id;
CREATE UNIQUE INDEX mv_daily_car_stats_identity ON public.mv_daily_car_stats(day,car_vin,tariff_category_id);

CREATE TABLE public.report_refresh_state (
    name text PRIMARY KEY,
    refreshed_at timestamptz NOT NULL
);
INSERT INTO public.report_refresh_state VALUES ('daily_car_stats',clock_timestamp());
CREATE FUNCTION public.refresh_daily_car_stats() RETURNS timestamptz
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public,pg_temp AS $$
DECLARE refreshed timestamptz;
BEGIN
    IF NOT pg_try_advisory_xact_lock(773421118) THEN
        RAISE EXCEPTION USING ERRCODE='55P03',MESSAGE='Report refresh already running';
    END IF;
    REFRESH MATERIALIZED VIEW CONCURRENTLY public.mv_daily_car_stats;
    refreshed:=clock_timestamp();
    UPDATE public.report_refresh_state SET refreshed_at=refreshed WHERE name='daily_car_stats';
    RETURN refreshed;
END;
$$;
REVOKE ALL ON FUNCTION public.refresh_daily_car_stats() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.refresh_daily_car_stats() TO carsharing_runtime;
GRANT SELECT ON public.v_trip_details,public.v_car_orders,public.mv_daily_car_stats,public.report_refresh_state TO carsharing_runtime;
