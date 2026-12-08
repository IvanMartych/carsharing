\echo Q04 revenue
EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON)
SELECT (ended_at AT TIME ZONE 'UTC')::date::text AS day,tariff_category_id::text,
       count(*) AS completed_trips,sum(total_price_kopecks)::bigint AS revenue_kopecks
FROM public.v_trip_details
WHERE ended_at>='2026-11-14T00:00:00Z' AND ended_at<'2026-11-15T00:00:00Z'
GROUP BY (ended_at AT TIME ZONE 'UTC')::date,tariff_category_id ORDER BY day,tariff_category_id;

\echo Q06 conversion
EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON)
SELECT (created_at AT TIME ZONE 'UTC')::date::text AS day,count(*) AS bookings,
    count(*) FILTER(WHERE booking_status='used') AS used,
    count(*) FILTER(WHERE booking_status='cancelled') AS cancelled,
    count(*) FILTER(WHERE booking_status='expired') AS expired,
    count(*) FILTER(WHERE booking_status='active') AS active,
    round(100.0*count(*) FILTER(WHERE booking_status='used')/count(*),2)::text AS conversion_percent
FROM public.v_car_orders
WHERE created_at>='2026-11-14T00:00:00Z' AND created_at<'2026-11-15T00:00:00Z'
GROUP BY (created_at AT TIME ZONE 'UTC')::date HAVING count(*)>=0 ORDER BY day;

\echo Q03 car history
EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON)
SELECT booking_id,user_id,car_vin,created_at,expires_at,booking_status,closed_at,
    trip_id,started_at,ended_at,total_price_kopecks,payment_id,amount_kopecks
FROM public.v_car_orders WHERE car_vin='XTA00000000000001'
AND created_at>='2026-11-01T00:00:00Z' AND created_at<'2026-12-01T00:00:00Z'
ORDER BY created_at DESC,booking_id DESC LIMIT 20;

\echo INSERT execution only; rollback excludes commit/deferred-trigger time
BEGIN;
EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON)
INSERT INTO public.bookings(user_id,car_vin,created_at,expires_at,status,closed_at)
SELECT u.id,'XTA00000000000001','2026-01-01T00:00:00Z'::timestamptz+g.i*interval '1 minute',
    '2026-01-01T00:00:00Z'::timestamptz+g.i*interval '1 minute'+interval '15 minutes','cancelled',
    '2026-01-01T00:00:00Z'::timestamptz+g.i*interval '1 minute'+interval '30 seconds'
FROM generate_series(1,1000) g(i) CROSS JOIN public.users u WHERE u.email='client@carsharing.local';
ROLLBACK;
