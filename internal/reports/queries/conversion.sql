SELECT (created_at AT TIME ZONE 'UTC')::date::text AS day,count(*) AS bookings,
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
