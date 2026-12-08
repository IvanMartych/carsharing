-- Уникальные индексы защищают брони между собой. Эти триггеры дополняют их
-- межтабличным правилом: у клиента и машины не бывает двух активных аренд.
CREATE FUNCTION public.lock_booking_rental() RETURNS trigger
LANGUAGE plpgsql VOLATILE SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    IF NEW.status <> 'active' THEN RETURN NEW; END IF;
    PERFORM id FROM public.users WHERE id=NEW.user_id FOR UPDATE;
    PERFORM vin FROM public.cars WHERE vin=NEW.car_vin FOR UPDATE;
    -- Отдельный SQL после ожидания блокировок получает свежий снимок READ COMMITTED.
    IF EXISTS (
        SELECT 1 FROM public.trips t JOIN public.bookings b ON b.id=t.booking_id
        WHERE b.user_id=NEW.user_id AND t.ended_at IS NULL
    ) THEN
        RAISE EXCEPTION USING ERRCODE='23514', CONSTRAINT='rentals_client_busy', MESSAGE='Client already has an active trip';
    END IF;
    IF EXISTS (
        SELECT 1 FROM public.trips t JOIN public.bookings b ON b.id=t.booking_id
        WHERE b.car_vin=NEW.car_vin AND t.ended_at IS NULL
    ) THEN
        RAISE EXCEPTION USING ERRCODE='23514', CONSTRAINT='rentals_car_busy', MESSAGE='Car already has an active trip';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER bookings_00_rental_lock BEFORE INSERT ON public.bookings
    FOR EACH ROW EXECUTE FUNCTION public.lock_booking_rental();

-- Согласованная вторая сторона правила нужна уже сейчас, в том числе для прямого SQL.
-- Сам пользовательский сценарий старта поездки реализуется на следующем этапе.
CREATE FUNCTION public.lock_trip_rental() RETURNS trigger
LANGUAGE plpgsql VOLATILE SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    client_id bigint;
    car_id text;
    category_id bigint;
    checked timestamptz;
BEGIN
    IF NEW.ended_at IS NOT NULL THEN RETURN NEW; END IF;
    SELECT user_id, car_vin INTO client_id, car_id FROM public.bookings WHERE id=NEW.booking_id;
    IF NOT FOUND THEN RETURN NEW; END IF; -- FK выдаст точную ошибку отсутствующей брони.
    PERFORM id FROM public.users WHERE id=client_id FOR UPDATE;
    SELECT tariff_category_id INTO category_id FROM public.cars WHERE vin=car_id FOR UPDATE;
    PERFORM id FROM public.tariff_categories WHERE id=category_id FOR SHARE;
    checked := clock_timestamp();
    IF EXISTS (
        SELECT 1 FROM public.bookings WHERE user_id=client_id AND id<>NEW.booking_id
            AND status='active' AND expires_at>checked
    ) OR EXISTS (
        SELECT 1 FROM public.trips t JOIN public.bookings b ON b.id=t.booking_id
        WHERE b.user_id=client_id AND t.ended_at IS NULL
    ) THEN
        RAISE EXCEPTION USING ERRCODE='23514', CONSTRAINT='rentals_client_busy', MESSAGE='Client already has an active rental';
    END IF;
    IF EXISTS (
        SELECT 1 FROM public.bookings WHERE car_vin=car_id AND id<>NEW.booking_id
            AND status='active' AND expires_at>checked
    ) OR EXISTS (
        SELECT 1 FROM public.trips t JOIN public.bookings b ON b.id=t.booking_id
        WHERE b.car_vin=car_id AND t.ended_at IS NULL
    ) THEN
        RAISE EXCEPTION USING ERRCODE='23514', CONSTRAINT='rentals_car_busy', MESSAGE='Car already has an active rental';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER trips_00_rental_lock BEFORE INSERT ON public.trips
    FOR EACH ROW EXECUTE FUNCTION public.lock_trip_rental();
REVOKE ALL ON FUNCTION public.lock_booking_rental() FROM PUBLIC;
REVOKE ALL ON FUNCTION public.lock_trip_rental() FROM PUBLIC;
