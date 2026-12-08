-- EXPLAIN на 104 000 строках показал, что JOIN представления требует также
-- идентификатор поездки. Он нужен планировщику даже при удалении LEFT JOIN платежа.
CREATE INDEX trips_report_projection_idx ON public.trips (ended_at, tariff_price_id)
    INCLUDE (id, booking_id, started_at, total_price_kopecks) WHERE ended_at IS NOT NULL;
DROP INDEX public.trips_analytics_cover_idx;
