WITH visits AS (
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
