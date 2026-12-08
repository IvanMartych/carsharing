SELECT (ended_at AT TIME ZONE 'UTC')::date::text AS day,
    tariff_category_id::text AS tariff_category_id,
    count(*) AS completed_trips,sum(total_price_kopecks)::bigint AS revenue_kopecks
FROM public.v_trip_details
WHERE ended_at >= (SELECT since FROM parameters) AND ended_at < (SELECT until FROM parameters)
GROUP BY (ended_at AT TIME ZONE 'UTC')::date,tariff_category_id
ORDER BY day,tariff_category_id
