SELECT day::text,car_vin,tariff_category_id::text,completed_trips,revenue_kopecks,
    duration_seconds::text,distance_m::text
FROM public.mv_daily_car_stats
WHERE day >= ((SELECT since FROM parameters) AT TIME ZONE 'UTC')::date
    AND day < ((SELECT until FROM parameters) AT TIME ZONE 'UTC')::date
ORDER BY day,car_vin,tariff_category_id
