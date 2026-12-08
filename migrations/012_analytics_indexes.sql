-- Покрывающие индексы для диапазонных отчётов. Измерения: docs/performance.md.
-- Старый индекс trips_ended_at_idx заменяется более полезным для отчёта.
CREATE INDEX trips_analytics_cover_idx ON public.trips (ended_at, tariff_price_id)
    INCLUDE (booking_id, total_price_kopecks) WHERE ended_at IS NOT NULL;
DROP INDEX public.trips_ended_at_idx;

CREATE INDEX bookings_cohort_cover_idx ON public.bookings (created_at)
    INCLUDE (status, expires_at);

CREATE INDEX bookings_car_history_cover_idx
    ON public.bookings (car_vin, created_at DESC, id DESC)
    INCLUDE (user_id, expires_at, status, closed_at);
DROP INDEX public.bookings_car_history_idx;
