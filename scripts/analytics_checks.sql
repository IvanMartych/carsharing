BEGIN;SET LOCAL ROLE carsharing_runtime;
PREPARE check_revenue(timestamptz,timestamptz,integer) AS WITH parameters AS (SELECT $1 AS since,$2 AS until,$3 AS minimum),result AS (SELECT (ended_at AT TIME ZONE 'UTC')::date::text AS day,
    tariff_category_id::text AS tariff_category_id,
    count(*) AS completed_trips,sum(total_price_kopecks)::bigint AS revenue_kopecks
FROM public.v_trip_details
WHERE ended_at >= (SELECT since FROM parameters) AND ended_at < (SELECT until FROM parameters)
GROUP BY (ended_at AT TIME ZONE 'UTC')::date,tariff_category_id
ORDER BY day,tariff_category_id
) SELECT coalesce(jsonb_agg(to_jsonb(result)),'[]'::jsonb) FROM result;
PREPARE check_ranking(timestamptz,timestamptz,integer) AS WITH parameters AS (SELECT $1 AS since,$2 AS until,$3 AS minimum),result AS (WITH period AS (
    SELECT car_vin,total_price_kopecks,duration_seconds FROM public.v_trip_details
    WHERE ended_at >= (SELECT since FROM parameters) AND ended_at < (SELECT until FROM parameters)
), totals AS (
    SELECT car_vin,count(*) AS completed_trips,sum(total_price_kopecks)::bigint AS revenue_kopecks,
        sum(duration_seconds) AS duration_seconds FROM period GROUP BY car_vin
), fleet AS (
    SELECT c.vin,c.registration_number,coalesce(t.completed_trips,0) AS completed_trips,
        coalesce(t.revenue_kopecks,0)::bigint AS revenue_kopecks,
        coalesce(t.duration_seconds,0) AS duration_seconds
    FROM public.cars c LEFT JOIN totals t ON t.car_vin=c.vin
)
SELECT rank() OVER (ORDER BY revenue_kopecks DESC,duration_seconds DESC) AS rank,
    vin,registration_number,completed_trips,revenue_kopecks,duration_seconds::text
FROM fleet ORDER BY rank,vin
) SELECT coalesce(jsonb_agg(to_jsonb(result)),'[]'::jsonb) FROM result;
PREPARE check_conversion(timestamptz,timestamptz,integer) AS WITH parameters AS (SELECT $1 AS since,$2 AS until,$3 AS minimum),result AS (SELECT (created_at AT TIME ZONE 'UTC')::date::text AS day,count(*) AS bookings,
    count(*) FILTER (WHERE booking_status='used') AS used,
    count(*) FILTER (WHERE booking_status='cancelled') AS cancelled,
    count(*) FILTER (WHERE booking_status='expired') AS expired,
    count(*) FILTER (WHERE booking_status='active') AS active,
    round(100.0*count(*) FILTER (WHERE booking_status='used')/count(*),2)::text AS conversion_percent
FROM public.v_car_orders
WHERE created_at >= (SELECT since FROM parameters) AND created_at < (SELECT until FROM parameters)
GROUP BY (created_at AT TIME ZONE 'UTC')::date
HAVING count(*) >= (SELECT minimum FROM parameters)
ORDER BY day
) SELECT coalesce(jsonb_agg(to_jsonb(result)),'[]'::jsonb) FROM result;
PREPARE check_clients(timestamptz,timestamptz,integer) AS WITH parameters AS (SELECT $1 AS since,$2 AS until,$3 AS minimum),result AS (WITH visits AS (
    SELECT user_id,started_at,ended_at,total_price_kopecks,
        lag(started_at) OVER (PARTITION BY user_id ORDER BY started_at,trip_id) AS previous_start
    FROM public.v_trip_details
    WHERE ended_at >= (SELECT since FROM parameters) AND ended_at < (SELECT until FROM parameters)
)
SELECT user_id::text AS user_id,count(*) AS completed_trips,
    sum(total_price_kopecks)::bigint AS total_kopecks,
    count(previous_start) AS repeated_visits,
    round(avg(extract(epoch FROM started_at-previous_start)),6)::text AS average_interval_seconds
FROM visits GROUP BY user_id ORDER BY completed_trips DESC,user_id
) SELECT coalesce(jsonb_agg(to_jsonb(result)),'[]'::jsonb) FROM result;
PREPARE check_dynamics(timestamptz,timestamptz,integer) AS WITH parameters AS (SELECT $1 AS since,$2 AS until,$3 AS minimum),result AS (WITH days AS (
    SELECT day::date AS day FROM generate_series(
        ((SELECT since FROM parameters) AT TIME ZONE 'UTC')::date,
        (((SELECT until FROM parameters)-interval '1 microsecond') AT TIME ZONE 'UTC')::date,
        interval '1 day') AS day
), totals AS (
    SELECT (ended_at AT TIME ZONE 'UTC')::date AS day,count(*) AS completed_trips,
        sum(total_price_kopecks)::bigint AS revenue_kopecks,count(DISTINCT car_vin) AS used_cars
    FROM public.v_trip_details
    WHERE ended_at >= (SELECT since FROM parameters) AND ended_at < (SELECT until FROM parameters)
    GROUP BY (ended_at AT TIME ZONE 'UTC')::date
), calendar AS (
    SELECT d.day,coalesce(t.completed_trips,0) AS completed_trips,
        coalesce(t.revenue_kopecks,0)::bigint AS revenue_kopecks,coalesce(t.used_cars,0) AS used_cars
    FROM days d LEFT JOIN totals t ON t.day=d.day
), comparison AS (
    SELECT day,completed_trips,revenue_kopecks,used_cars,
        lag(revenue_kopecks) OVER (ORDER BY day) AS previous_revenue,
        sum(revenue_kopecks) OVER (ORDER BY day ROWS UNBOUNDED PRECEDING)::bigint AS cumulative_kopecks
    FROM calendar
)
SELECT day::text,completed_trips,used_cars,revenue_kopecks,previous_revenue,
    revenue_kopecks-previous_revenue AS change_kopecks,
    round(100.0*(revenue_kopecks-previous_revenue)/nullif(previous_revenue,0),2)::text AS change_percent,
    cumulative_kopecks FROM comparison ORDER BY day
) SELECT coalesce(jsonb_agg(to_jsonb(result)),'[]'::jsonb) FROM result;
PREPARE check_snapshot(timestamptz,timestamptz,integer) AS WITH parameters AS (SELECT $1 AS since,$2 AS until,$3 AS minimum),result AS (SELECT day::text,car_vin,tariff_category_id::text,completed_trips,revenue_kopecks,
    duration_seconds::text,distance_m::text
FROM public.mv_daily_car_stats
WHERE day >= ((SELECT since FROM parameters) AT TIME ZONE 'UTC')::date
    AND day < ((SELECT until FROM parameters) AT TIME ZONE 'UTC')::date
ORDER BY day,car_vin,tariff_category_id
) SELECT coalesce(jsonb_agg(to_jsonb(result)),'[]'::jsonb) FROM result;
DO $$ DECLARE rows jsonb; total bigint; BEGIN
 EXECUTE 'EXECUTE check_revenue(''2026-11-01Z'',''2026-11-03Z'',0)' INTO rows;
 SELECT sum((r->>'revenue_kopecks')::bigint) INTO total FROM jsonb_array_elements(rows) r;
 IF jsonb_array_length(rows)<>2 OR total<>7500 THEN RAISE EXCEPTION 'Q04 incorrect'; END IF;
 EXECUTE 'EXECUTE check_ranking(''2026-11-01Z'',''2026-11-03Z'',0)' INTO rows;
 IF jsonb_array_length(rows)<>3 OR rows->0->>'vin'<>'XTA00000000000001' OR (rows->0->>'revenue_kopecks')::bigint<>6500 THEN RAISE EXCEPTION 'Q05 incorrect'; END IF;
 EXECUTE 'EXECUTE check_conversion(''2026-11-01Z'',''2026-11-03Z'',0)' INTO rows;
 SELECT sum((r->>'bookings')::bigint) INTO total FROM jsonb_array_elements(rows) r;
 IF total<>6 THEN RAISE EXCEPTION 'Q06 count incorrect'; END IF;
 SELECT sum((r->>'used')::bigint) INTO total FROM jsonb_array_elements(rows) r;
 IF total<>4 THEN RAISE EXCEPTION 'Q06 used incorrect'; END IF;
 EXECUTE 'EXECUTE check_dynamics(''2026-11-01Z'',''2026-11-04Z'',0)' INTO rows;
 IF jsonb_array_length(rows)<>3 OR (rows->2->>'cumulative_kopecks')::bigint<>7500 OR (rows->2->>'revenue_kopecks')::bigint<>0 THEN RAISE EXCEPTION 'Q08 calendar incorrect'; END IF;
END; $$;
DEALLOCATE ALL;ROLLBACK;