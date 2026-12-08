WITH days AS (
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
