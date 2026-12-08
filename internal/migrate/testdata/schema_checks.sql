-- Выполняется внутри внешней транзакции. После проверки вызывающий код делает ROLLBACK.
SET LOCAL ROLE carsharing_runtime;

DO $$
DECLARE
    client_id bigint;
    other_client_id bigint;
    operator_id bigint;
    model_id bigint;
    category_id bigint;
    old_price_id bigint;
    price_id bigint;
    zone_id bigint;
    booking_id bigint;
    closed_booking_id bigint;
    trip_id bigint;
    booking_time timestamptz := clock_timestamp();
    trip_started_at timestamptz;
    trip_ended_at timestamptz;
    suffix text := txid_current()::text;
    audit_count bigint;
    failed_constraint text;
BEGIN
    IF has_schema_privilege(current_user, 'public', 'CREATE')
       OR pg_has_role(current_user, 'carsharing_owner', 'MEMBER') THEN
        RAISE EXCEPTION 'Runtime role has owner/DDL privileges';
    END IF;

    INSERT INTO public.users (email, password_hash, first_name, last_name, role, driver_license_number)
    VALUES ('stage3-client-' || suffix || '@example.test', 'fixture-hash', 'Test', 'Client', 'client',
        lpad(((txid_current() % 1000000000) * 10 + 1)::text, 10, '0')) RETURNING id INTO client_id;
    INSERT INTO public.users (email, password_hash, first_name, last_name, role, driver_license_number)
    VALUES ('stage3-other-' || suffix || '@example.test', 'fixture-hash', 'Test', 'Other', 'client',
        lpad(((txid_current() % 1000000000) * 10 + 2)::text, 10, '0')) RETURNING id INTO other_client_id;
    INSERT INTO public.users (email, password_hash, first_name, last_name, role)
    VALUES ('stage3-operator-' || suffix || '@example.test', 'fixture-hash', 'Test', 'Operator', 'operator') RETURNING id INTO operator_id;
    PERFORM set_config('carsharing.actor_user_id', operator_id::text, true);
    PERFORM set_config('carsharing.request_id', 'stage3-check-' || suffix, true);

    BEGIN
        INSERT INTO public.users (email, password_hash, first_name, last_name, role)
        VALUES ('stage3-client-' || suffix || '@example.test', 'fixture-hash', 'Test', 'Duplicate', 'operator');
        RAISE EXCEPTION 'Duplicate email was accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO public.users (email, password_hash, first_name, last_name, role)
        VALUES ('stage3-no-license-' || suffix || '@example.test', 'fixture-hash', 'Test', 'Invalid', 'client');
        RAISE EXCEPTION 'Client without license was accepted';
    EXCEPTION WHEN check_violation THEN
        GET STACKED DIAGNOSTICS failed_constraint = CONSTRAINT_NAME;
        IF failed_constraint <> 'users_client_license_required' THEN RAISE; END IF;
    END;
    BEGIN
        UPDATE public.users SET role = 'admin' WHERE id = client_id;
        RAISE EXCEPTION 'Client was converted into a staff account';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    INSERT INTO public.car_models (brand, model_name, model_year, transmission, seats, tank_capacity_l, consumption_l_per_100km)
    VALUES ('Stage3', 'Model-' || suffix, 2024, 'automatic', 5, 50, 8) RETURNING id INTO model_id;
    INSERT INTO public.tariff_categories (name) VALUES ('Stage3-' || suffix) RETURNING id INTO category_id;
    INSERT INTO public.tariff_prices (tariff_category_id, price_per_minute_kopecks, valid_from, valid_to)
    VALUES (category_id, 1000, '2020-01-01Z', '2025-01-01Z') RETURNING id INTO old_price_id;
    -- Соседние полуоткрытые интервалы не пересекаются.
    INSERT INTO public.tariff_prices (tariff_category_id, price_per_minute_kopecks, valid_from)
    VALUES (category_id, 2000, '2025-01-01Z') RETURNING id INTO price_id;
    BEGIN
        INSERT INTO public.tariff_prices (tariff_category_id, price_per_minute_kopecks, valid_from, valid_to)
        VALUES (category_id, 1500, '2024-01-01Z', '2026-01-01Z');
        RAISE EXCEPTION 'Overlapping price periods were accepted';
    EXCEPTION WHEN exclusion_violation THEN NULL;
    END;

    INSERT INTO public.finish_zones (name, center_latitude, center_longitude, radius_m)
    VALUES ('Stage3-zone-' || suffix, 55.75, 37.61, 5000) RETURNING id INTO zone_id;
    INSERT INTO public.cars (vin, registration_number, model_id, tariff_category_id, fuel_l, latitude, longitude)
    VALUES ('TESTCAR0000000001', 'STAGE3-A', model_id, category_id, 20, 55.75, 37.61);
    INSERT INTO public.cars (vin, registration_number, model_id, tariff_category_id, fuel_l, latitude, longitude)
    VALUES ('TESTCAR0000000002', 'STAGE3-B', model_id, category_id, 20, 55.75, 37.61);
    UPDATE public.cars SET fuel_l = 25 WHERE vin = 'TESTCAR0000000001';
    IF NOT EXISTS (
        SELECT 1 FROM public.audit_log WHERE entity_type = 'cars' AND entity_key = 'TESTCAR0000000001'
        AND operation = 'UPDATE' AND actor_user_id = operator_id AND request_id = 'stage3-check-' || suffix
        AND (old_data ->> 'fuel_l')::numeric = 20 AND (new_data ->> 'fuel_l')::numeric = 25
    ) THEN
        RAISE EXCEPTION 'Audit did not preserve actor, request, old and new fuel';
    END IF;
    BEGIN
        UPDATE public.cars SET fuel_l = 51 WHERE vin = 'TESTCAR0000000001';
        RAISE EXCEPTION 'Fuel above tank capacity was accepted';
    EXCEPTION WHEN check_violation THEN
        GET STACKED DIAGNOSTICS failed_constraint = CONSTRAINT_NAME;
        IF failed_constraint <> 'cars_fuel_within_tank' THEN RAISE; END IF;
    END;
    BEGIN
        UPDATE public.cars SET fuel_l = 'NaN'::numeric WHERE vin = 'TESTCAR0000000001';
        RAISE EXCEPTION 'NaN fuel was accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        UPDATE public.car_models SET tank_capacity_l = 60 WHERE id = model_id;
        RAISE EXCEPTION 'Used car model was changed';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        DELETE FROM public.car_models WHERE id = model_id;
        RAISE EXCEPTION 'Referenced car model was deleted';
    EXCEPTION WHEN foreign_key_violation OR restrict_violation THEN NULL;
    END;

    -- Сбой после изменения машины откатывает и её строку, и добавленный триггером аудит.
    SELECT count(*) INTO audit_count FROM public.audit_log WHERE entity_type = 'cars' AND entity_key = 'TESTCAR0000000001';
    BEGIN
        UPDATE public.cars SET fuel_l = 24 WHERE vin = 'TESTCAR0000000001';
        RAISE EXCEPTION USING ERRCODE = 'ZX001', MESSAGE = 'Deliberate test rollback';
    EXCEPTION WHEN SQLSTATE 'ZX001' THEN NULL;
    END;
    IF (SELECT fuel_l FROM public.cars WHERE vin = 'TESTCAR0000000001') <> 25
       OR (SELECT count(*) FROM public.audit_log WHERE entity_type = 'cars' AND entity_key = 'TESTCAR0000000001') <> audit_count THEN
        RAISE EXCEPTION 'A rolled-back operation left data or audit changes';
    END IF;

    INSERT INTO public.bookings (user_id, car_vin, created_at, expires_at)
    VALUES (client_id, 'TESTCAR0000000001', booking_time, booking_time + interval '15 minutes') RETURNING id INTO booking_id;
    BEGIN
        INSERT INTO public.bookings (user_id, car_vin, created_at, expires_at)
        VALUES (client_id, 'TESTCAR0000000002', booking_time, booking_time + interval '15 minutes');
        RAISE EXCEPTION 'Second active booking for a client was accepted';
    EXCEPTION WHEN unique_violation THEN
        GET STACKED DIAGNOSTICS failed_constraint = CONSTRAINT_NAME;
        IF failed_constraint <> 'bookings_one_active_per_client_uidx' THEN RAISE; END IF;
    END;
    BEGIN
        INSERT INTO public.bookings (user_id, car_vin, created_at, expires_at)
        VALUES (other_client_id, 'TESTCAR0000000001', booking_time, booking_time + interval '15 minutes');
        RAISE EXCEPTION 'Second active booking for a car was accepted';
    EXCEPTION WHEN unique_violation THEN
        GET STACKED DIAGNOSTICS failed_constraint = CONSTRAINT_NAME;
        IF failed_constraint <> 'bookings_one_active_per_car_uidx' THEN RAISE; END IF;
    END;
    BEGIN
        INSERT INTO public.bookings (user_id, car_vin, created_at, expires_at)
        VALUES (operator_id, 'TESTCAR0000000002', booking_time, booking_time + interval '15 minutes');
        RAISE EXCEPTION 'Staff account was accepted as a booking client';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        UPDATE public.bookings SET expires_at = expires_at + interval '1 minute' WHERE id = booking_id;
        RAISE EXCEPTION 'Booking deadline was extended';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    INSERT INTO public.bookings (user_id, car_vin, created_at, expires_at, status, closed_at)
    VALUES (other_client_id, 'TESTCAR0000000002', booking_time, booking_time + interval '15 minutes', 'cancelled', booking_time)
    RETURNING id INTO closed_booking_id;
    BEGIN
        UPDATE public.bookings SET status = 'active', closed_at = NULL WHERE id = closed_booking_id;
        RAISE EXCEPTION 'Closed booking was reopened';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    trip_started_at := booking_time + interval '1 second';
    trip_ended_at := trip_started_at + interval '61 seconds';
    BEGIN
        UPDATE public.bookings SET status = 'used', closed_at = trip_started_at WHERE id = booking_id;
        SET CONSTRAINTS ALL IMMEDIATE;
        RAISE EXCEPTION 'Used booking without a trip was accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO public.trips (booking_id, tariff_price_id, started_at, start_latitude, start_longitude, start_fuel_l, consumption_l_per_100km)
        VALUES (booking_id, old_price_id, trip_started_at, 55.75, 37.61, 25, 8);
        RAISE EXCEPTION 'Historical price not covering the trip was accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO public.trips (booking_id, tariff_price_id, started_at, start_latitude, start_longitude, start_fuel_l, consumption_l_per_100km, ended_at)
        VALUES (booking_id, price_id, trip_started_at, 55.75, 37.61, 25, 8, trip_ended_at);
        RAISE EXCEPTION 'Partially completed trip was accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    UPDATE public.bookings SET status = 'used', closed_at = trip_started_at WHERE id = booking_id;
    INSERT INTO public.trips (booking_id, tariff_price_id, started_at, start_latitude, start_longitude, start_fuel_l, consumption_l_per_100km)
    VALUES (booking_id, price_id, trip_started_at, 55.75, 37.61, 25, 8) RETURNING id INTO trip_id;
    SET CONSTRAINTS ALL IMMEDIATE;
    SET CONSTRAINTS ALL DEFERRED;
    BEGIN
        UPDATE public.users SET is_active = false WHERE id = client_id;
        RAISE EXCEPTION 'Client with an active trip was blocked';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        UPDATE public.tariff_prices SET price_per_minute_kopecks = 3000 WHERE id = price_id;
        RAISE EXCEPTION 'Used billing rate was changed';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        UPDATE public.tariff_prices SET valid_to = trip_started_at WHERE id = price_id;
        RAISE EXCEPTION 'Used price period lost a trip start';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        UPDATE public.trips SET start_fuel_l = 24 WHERE id = trip_id;
        RAISE EXCEPTION 'Trip start snapshot was changed';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO public.payments (trip_id, paid_at, amount_kopecks) VALUES (trip_id, trip_ended_at, 4000);
        SET CONSTRAINTS ALL IMMEDIATE;
        RAISE EXCEPTION 'Active trip received a payment';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        UPDATE public.trips SET ended_at = trip_ended_at, end_latitude = 55.75, end_longitude = 37.61,
            finish_zone_id = zone_id, distance_m = 0, fuel_used_l = 0, total_price_kopecks = 4000 WHERE id = trip_id;
        SET CONSTRAINTS ALL IMMEDIATE;
        RAISE EXCEPTION 'Finished trip without payment was accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        UPDATE public.trips SET ended_at = trip_ended_at, end_latitude = 55.75, end_longitude = 37.61,
            finish_zone_id = zone_id, distance_m = 0, fuel_used_l = 0, total_price_kopecks = 4000 WHERE id = trip_id;
        INSERT INTO public.payments (trip_id, paid_at, amount_kopecks) VALUES (trip_id, trip_ended_at, 1);
        SET CONSTRAINTS ALL IMMEDIATE;
        RAISE EXCEPTION 'Mismatching payment amount was accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    UPDATE public.trips SET ended_at = trip_ended_at, end_latitude = 55.75, end_longitude = 37.61,
        finish_zone_id = zone_id, distance_m = 0, fuel_used_l = 0, total_price_kopecks = 4000 WHERE id = trip_id;
    INSERT INTO public.payments (trip_id, paid_at, amount_kopecks) VALUES (trip_id, trip_ended_at, 4000);
    SET CONSTRAINTS ALL IMMEDIATE;
    BEGIN
        INSERT INTO public.payments (trip_id, paid_at, amount_kopecks) VALUES (trip_id, trip_ended_at, 4000);
        RAISE EXCEPTION 'Duplicate payment was accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    BEGIN
        UPDATE public.trips SET total_price_kopecks = 5000 WHERE id = trip_id;
        RAISE EXCEPTION 'Finished trip was edited';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO public.audit_log (entity_type, entity_key, operation, new_data)
        VALUES ('cars', 'fake', 'INSERT', '{}'::jsonb);
        RAISE EXCEPTION 'Runtime role wrote audit directly';
    EXCEPTION WHEN insufficient_privilege THEN NULL;
    END;
    BEGIN
        UPDATE public.audit_log SET request_id = 'forged' WHERE entity_type = 'cars';
        RAISE EXCEPTION 'Runtime role rewrote audit';
    EXCEPTION WHEN insufficient_privilege THEN NULL;
    END;
    BEGIN
        EXECUTE 'CREATE TABLE public.stage3_forbidden_table (id bigint)';
        RAISE EXCEPTION 'Runtime role created a table';
    EXCEPTION WHEN insufficient_privilege THEN NULL;
    END;
    RAISE NOTICE 'Stage 3: constraints, deferred links, audit, rollback and runtime privileges passed';
END;
$$;

SET CONSTRAINTS ALL IMMEDIATE;

SELECT 'stage3_schema_checks_passed' AS verification;
