WITH period AS (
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
