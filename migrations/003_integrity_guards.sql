CREATE FUNCTION public.touch_updated_at() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    NEW.updated_at := clock_timestamp();
    RETURN NEW;
END;
$$;

CREATE FUNCTION public.guard_user_changes() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    IF ROW(NEW.id, NEW.created_at) IS DISTINCT FROM ROW(OLD.id, OLD.created_at)
       OR (NEW.role = 'client') IS DISTINCT FROM (OLD.role = 'client') THEN
        RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'users_identity_immutable',
            MESSAGE = 'Account identity and client/staff classification are immutable';
    END IF;
    IF OLD.is_active AND NOT NEW.is_active AND (
        EXISTS (SELECT 1 FROM public.bookings WHERE user_id = OLD.id AND status = 'active' AND expires_at > clock_timestamp())
        OR EXISTS (
            SELECT 1 FROM public.trips AS trip
            JOIN public.bookings AS booking ON booking.id = trip.booking_id
            WHERE booking.user_id = OLD.id AND trip.ended_at IS NULL
        )
    ) THEN
        RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'users_no_block_during_rental',
            MESSAGE = 'Cannot block a client with an active rental';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER users_guard BEFORE UPDATE ON public.users FOR EACH ROW EXECUTE FUNCTION public.guard_user_changes();
CREATE TRIGGER users_touch_updated_at BEFORE UPDATE ON public.users FOR EACH ROW EXECUTE FUNCTION public.touch_updated_at();

CREATE FUNCTION public.guard_car_model_changes() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    IF ROW(NEW.id, NEW.created_at) IS DISTINCT FROM ROW(OLD.id, OLD.created_at) THEN
        RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'car_models_identity_immutable',
            MESSAGE = 'Car model identity is immutable';
    END IF;
    IF ROW(NEW.brand, NEW.model_name, NEW.model_year, NEW.transmission, NEW.seats, NEW.tank_capacity_l, NEW.consumption_l_per_100km)
       IS DISTINCT FROM ROW(OLD.brand, OLD.model_name, OLD.model_year, OLD.transmission, OLD.seats, OLD.tank_capacity_l, OLD.consumption_l_per_100km)
       AND EXISTS (SELECT 1 FROM public.cars WHERE model_id = OLD.id) THEN
        RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'car_models_used_immutable',
            MESSAGE = 'A car model referenced by a car cannot be redefined';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER car_models_guard BEFORE UPDATE ON public.car_models FOR EACH ROW EXECUTE FUNCTION public.guard_car_model_changes();
CREATE TRIGGER car_models_touch_updated_at BEFORE UPDATE ON public.car_models FOR EACH ROW EXECUTE FUNCTION public.touch_updated_at();
CREATE TRIGGER tariff_categories_touch_updated_at BEFORE UPDATE ON public.tariff_categories FOR EACH ROW EXECUTE FUNCTION public.touch_updated_at();
CREATE TRIGGER finish_zones_touch_updated_at BEFORE UPDATE ON public.finish_zones FOR EACH ROW EXECUTE FUNCTION public.touch_updated_at();

CREATE FUNCTION public.guard_car_changes() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    capacity numeric;
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF ROW(NEW.vin, NEW.model_id, NEW.created_at) IS DISTINCT FROM ROW(OLD.vin, OLD.model_id, OLD.created_at) THEN
            RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'cars_identity_immutable',
                MESSAGE = 'VIN and the assigned car model are immutable';
        END IF;
        IF OLD.status = 'retired' AND NEW.status <> 'retired' THEN
            RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'cars_retired_terminal',
                MESSAGE = 'A retired car cannot return to service';
        END IF;
    END IF;
    -- SHARE синхронизирует создание машины с изменением ещё неиспользуемого типа.
    SELECT tank_capacity_l INTO capacity FROM public.car_models WHERE id = NEW.model_id FOR SHARE;
    IF FOUND AND NEW.fuel_l > capacity THEN
        RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'cars_fuel_within_tank',
            MESSAGE = 'Fuel exceeds the capacity of the assigned car model';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER cars_guard BEFORE INSERT OR UPDATE ON public.cars FOR EACH ROW EXECUTE FUNCTION public.guard_car_changes();
CREATE TRIGGER cars_touch_updated_at BEFORE UPDATE ON public.cars FOR EACH ROW EXECUTE FUNCTION public.touch_updated_at();

CREATE FUNCTION public.guard_booking_changes() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    client_role text;
    client_active boolean;
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'bookings_history_immutable', MESSAGE = 'Booking history cannot be deleted';
    END IF;
    IF TG_OP = 'UPDATE' THEN
        IF ROW(NEW.id, NEW.user_id, NEW.car_vin, NEW.created_at, NEW.expires_at)
           IS DISTINCT FROM ROW(OLD.id, OLD.user_id, OLD.car_vin, OLD.created_at, OLD.expires_at) THEN
            RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'bookings_identity_immutable',
                MESSAGE = 'Booking owner, car and deadline are immutable';
        END IF;
        IF OLD.status <> 'active' AND NEW IS DISTINCT FROM OLD THEN
            RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'bookings_terminal_state', MESSAGE = 'Closed bookings are immutable';
        END IF;
        RETURN NEW;
    END IF;
    -- Это проверка роли и допуска, а не полная защита единственной аренды: она добавляется на этапе 5.
    SELECT role, is_active INTO client_role, client_active FROM public.users WHERE id = NEW.user_id FOR SHARE;
    IF FOUND AND (client_role <> 'client' OR (NEW.status = 'active' AND NOT client_active)) THEN
        RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'bookings_client_required',
            MESSAGE = 'An active booking requires an active client';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER bookings_guard BEFORE INSERT OR UPDATE OR DELETE ON public.bookings FOR EACH ROW EXECUTE FUNCTION public.guard_booking_changes();

CREATE FUNCTION public.guard_trip_changes() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    category_id bigint;
    price_start timestamptz;
    price_end timestamptz;
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'trips_history_immutable', MESSAGE = 'Trip history cannot be deleted';
    END IF;
    IF TG_OP = 'UPDATE' THEN
        IF ROW(NEW.id, NEW.booking_id, NEW.tariff_price_id, NEW.started_at, NEW.start_latitude, NEW.start_longitude, NEW.start_fuel_l, NEW.consumption_l_per_100km)
           IS DISTINCT FROM ROW(OLD.id, OLD.booking_id, OLD.tariff_price_id, OLD.started_at, OLD.start_latitude, OLD.start_longitude, OLD.start_fuel_l, OLD.consumption_l_per_100km) THEN
            RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'trips_start_immutable', MESSAGE = 'Trip start conditions are immutable';
        END IF;
        IF OLD.ended_at IS NOT NULL AND NEW IS DISTINCT FROM OLD THEN
            RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'trips_finished_immutable', MESSAGE = 'Finished trips are immutable';
        END IF;
        RETURN NEW;
    END IF;
    SELECT tariff_category_id INTO category_id FROM public.tariff_prices WHERE id = NEW.tariff_price_id;
    IF FOUND THEN
        -- Редактирование расписания берёт UPDATE на ту же категорию.
        PERFORM 1 FROM public.tariff_categories WHERE id = category_id FOR SHARE;
        SELECT valid_from, valid_to INTO price_start, price_end FROM public.tariff_prices WHERE id = NEW.tariff_price_id;
        IF NEW.started_at < price_start OR (price_end IS NOT NULL AND NEW.started_at >= price_end) THEN
            RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'trips_price_covers_start',
                MESSAGE = 'The price version must cover the start of the trip';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER trips_guard BEFORE INSERT OR UPDATE OR DELETE ON public.trips FOR EACH ROW EXECUTE FUNCTION public.guard_trip_changes();

CREATE FUNCTION public.guard_used_tariff_price() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    PERFORM 1 FROM public.tariff_categories WHERE id = OLD.tariff_category_id FOR UPDATE;
    IF TG_OP = 'DELETE' THEN
        IF EXISTS (SELECT 1 FROM public.trips WHERE tariff_price_id = OLD.id) THEN
            RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'tariff_prices_used_immutable', MESSAGE = 'Used price versions cannot be deleted';
        END IF;
        RETURN OLD;
    END IF;
    IF ROW(NEW.id, NEW.tariff_category_id, NEW.created_at) IS DISTINCT FROM ROW(OLD.id, OLD.tariff_category_id, OLD.created_at) THEN
        RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'tariff_prices_identity_immutable', MESSAGE = 'Price version identity is immutable';
    END IF;
    IF ROW(NEW.price_per_minute_kopecks, NEW.billing_rule) IS DISTINCT FROM ROW(OLD.price_per_minute_kopecks, OLD.billing_rule)
       AND EXISTS (SELECT 1 FROM public.trips WHERE tariff_price_id = OLD.id) THEN
        RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'tariff_prices_used_immutable', MESSAGE = 'Used billing conditions cannot be changed';
    END IF;
    IF EXISTS (
        SELECT 1 FROM public.trips WHERE tariff_price_id = OLD.id
        AND (started_at < NEW.valid_from OR (NEW.valid_to IS NOT NULL AND started_at >= NEW.valid_to))
    ) THEN
        RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'tariff_prices_used_period', MESSAGE = 'Price period must retain all linked trip starts';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER tariff_prices_guard BEFORE UPDATE OR DELETE ON public.tariff_prices FOR EACH ROW EXECUTE FUNCTION public.guard_used_tariff_price();

CREATE FUNCTION public.guard_payment_changes() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND NEW IS NOT DISTINCT FROM OLD THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'payments_history_immutable', MESSAGE = 'Payment history is immutable';
END;
$$;
CREATE TRIGGER payments_guard BEFORE UPDATE OR DELETE ON public.payments FOR EACH ROW EXECUTE FUNCTION public.guard_payment_changes();

-- Отложенные проверки читают итоговое состояние, а не промежуточный NEW события.
CREATE FUNCTION public.check_booking_trip_link() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    target_booking bigint;
    booking_status text;
    booking_created timestamptz;
    booking_expires timestamptz;
    booking_closed timestamptz;
    linked_trip bigint;
    trip_started timestamptz;
BEGIN
    IF TG_TABLE_NAME = 'bookings' THEN
        target_booking := CASE WHEN TG_OP = 'DELETE' THEN OLD.id ELSE NEW.id END;
    ELSE
        target_booking := CASE WHEN TG_OP = 'DELETE' THEN OLD.booking_id ELSE NEW.booking_id END;
    END IF;
    SELECT booking.status, booking.created_at, booking.expires_at, booking.closed_at, trip.id, trip.started_at
    INTO booking_status, booking_created, booking_expires, booking_closed, linked_trip, trip_started
    FROM public.bookings AS booking LEFT JOIN public.trips AS trip ON trip.booking_id = booking.id
    WHERE booking.id = target_booking;
    IF NOT FOUND THEN
        RETURN NULL;
    END IF;
    IF (booking_status = 'used') IS DISTINCT FROM (linked_trip IS NOT NULL)
       OR (linked_trip IS NOT NULL AND (trip_started < booking_created OR trip_started >= booking_expires OR trip_started <> booking_closed)) THEN
        RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'bookings_trip_consistent',
            MESSAGE = 'A used booking must have exactly one trip with a matching start';
    END IF;
    RETURN NULL;
END;
$$;
CREATE CONSTRAINT TRIGGER bookings_trip_consistent AFTER INSERT OR UPDATE OR DELETE ON public.bookings
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.check_booking_trip_link();
CREATE CONSTRAINT TRIGGER trips_booking_consistent AFTER INSERT OR UPDATE OR DELETE ON public.trips
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.check_booking_trip_link();

CREATE FUNCTION public.check_trip_payment_link() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    target_trip bigint;
    trip_ended timestamptz;
    trip_amount bigint;
    payment_id bigint;
    payment_amount bigint;
    payment_time timestamptz;
BEGIN
    IF TG_TABLE_NAME = 'trips' THEN
        target_trip := CASE WHEN TG_OP = 'DELETE' THEN OLD.id ELSE NEW.id END;
    ELSE
        target_trip := CASE WHEN TG_OP = 'DELETE' THEN OLD.trip_id ELSE NEW.trip_id END;
    END IF;
    SELECT trip.ended_at, trip.total_price_kopecks, payment.id, payment.amount_kopecks, payment.paid_at
    INTO trip_ended, trip_amount, payment_id, payment_amount, payment_time
    FROM public.trips AS trip LEFT JOIN public.payments AS payment ON payment.trip_id = trip.id
    WHERE trip.id = target_trip;
    IF NOT FOUND THEN
        RETURN NULL;
    END IF;
    IF (trip_ended IS NOT NULL) IS DISTINCT FROM (payment_id IS NOT NULL)
       OR (payment_id IS NOT NULL AND (payment_amount <> trip_amount OR payment_time <> trip_ended)) THEN
        RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'trips_payment_consistent',
            MESSAGE = 'A finished trip must have exactly one matching payment';
    END IF;
    RETURN NULL;
END;
$$;
CREATE CONSTRAINT TRIGGER trips_payment_consistent AFTER INSERT OR UPDATE OR DELETE ON public.trips
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.check_trip_payment_link();
CREATE CONSTRAINT TRIGGER payments_trip_consistent AFTER INSERT OR UPDATE OR DELETE ON public.payments
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.check_trip_payment_link();
