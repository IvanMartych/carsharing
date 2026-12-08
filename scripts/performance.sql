-- Только отдельная carsharing_bench, заполненная профилем large.
-- psql -v ON_ERROR_STOP=1 -f scripts/performance.sql
-- Подключение: логин миграций. Результат stdout сохраните в файл.
\set ON_ERROR_STOP on
SET ROLE carsharing_owner;
DO $$ BEGIN
    IF current_database() NOT LIKE '%\_bench' ESCAPE '\' THEN
        RAISE EXCEPTION 'Use a separate database ending in _bench';
    END IF;
    IF (SELECT count(*) FROM public.bookings)+(SELECT count(*) FROM public.trips)+
       (SELECT count(*) FROM public.payments) < 100000 THEN
        RAISE EXCEPTION 'Load at least 100000 operational records';
    END IF;
END $$;

-- Базовая схема до миграций 012–013. Ограничения целостности сохраняются.
BEGIN;
DROP INDEX IF EXISTS public.trips_report_projection_idx;
DROP INDEX IF EXISTS public.trips_analytics_cover_idx;
DROP INDEX IF EXISTS public.bookings_cohort_cover_idx;
DROP INDEX IF EXISTS public.bookings_car_history_cover_idx;
CREATE INDEX IF NOT EXISTS trips_ended_at_idx ON public.trips(ended_at,id) WHERE ended_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS bookings_car_history_idx ON public.bookings(car_vin,created_at DESC,id DESC);
COMMIT;
VACUUM (ANALYZE);
\echo BEFORE: run 4 times, discard first, compare median of remaining 3
\ir performance_queries.sql
\ir performance_queries.sql
\ir performance_queries.sql
\ir performance_queries.sql

BEGIN;
\ir ../migrations/012_analytics_indexes.sql
\ir ../migrations/013_cover_report_projection.sql
COMMIT;
VACUUM (ANALYZE);
\echo AFTER: run 4 times, discard first, compare median of remaining 3
\ir performance_queries.sql
\ir performance_queries.sql
\ir performance_queries.sql
\ir performance_queries.sql
RESET ROLE;
