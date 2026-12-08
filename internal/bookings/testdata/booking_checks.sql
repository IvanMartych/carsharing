DO $checks$
DECLARE
    suffix text:=txid_current()::text;
    client_a bigint;
    client_b bigint;
    model bigint;
    category bigint;
    price bigint;
    first_booking bigint;
    second_booking bigint;
    first_trip bigint;
    checked timestamptz:=clock_timestamp();
    created timestamptz:=clock_timestamp()-interval '20 minutes';
    failed_constraint text;
BEGIN
    IF public.geo_distance_m(0,0,0,0)<>0 OR public.geo_distance_m(0,0,0,1)<>111194.927
        OR public.geo_distance_m(0,0,0,180) NOT BETWEEN 20015086 AND 20015087
        OR public.geo_distance_m(45,179.9,45,-179.9)<>public.geo_distance_m(45,-179.9,45,179.9)
    THEN RAISE EXCEPTION 'geographic distance is incorrect'; END IF;
    BEGIN
        PERFORM public.geo_distance_m('NaN',0,0,0);
        RAISE EXCEPTION 'NaN coordinate accepted';
    EXCEPTION WHEN invalid_parameter_value THEN NULL;
    END;

    INSERT INTO public.users (email,password_hash,first_name,last_name,role,driver_license_number)
    VALUES ('booking-a-'||suffix||'@example.test','fixture','Test','A','client',lpad((txid_current()*10+1)::text,10,'0')) RETURNING id INTO client_a;
    INSERT INTO public.users (email,password_hash,first_name,last_name,role,driver_license_number)
    VALUES ('booking-b-'||suffix||'@example.test','fixture','Test','B','client',lpad((txid_current()*10+2)::text,10,'0')) RETURNING id INTO client_b;
    PERFORM set_config('carsharing.actor_user_id',client_a::text,true);
    PERFORM set_config('carsharing.request_id','stage5-check-'||suffix,true);
    INSERT INTO public.car_models (brand,model_name,model_year,transmission,seats,tank_capacity_l,consumption_l_per_100km)
    VALUES ('Booking',suffix,2025,'automatic',5,50,8) RETURNING id INTO model;
    INSERT INTO public.tariff_categories (name) VALUES ('Booking-'||suffix) RETURNING id INTO category;
    INSERT INTO public.tariff_prices (tariff_category_id,price_per_minute_kopecks,valid_from)
    VALUES (category,1500,checked-interval '1 day') RETURNING id INTO price;
    INSERT INTO public.cars (vin,registration_number,model_id,tariff_category_id,fuel_l,latitude,longitude)
    VALUES ('STAGE5CAR00000001','BOOKING-A',model,category,5,55.75,37.61),
           ('STAGE5CAR00000002','BOOKING-B',model,category,20,55.75,37.61);

    INSERT INTO public.bookings (user_id,car_vin,created_at,expires_at)
    VALUES (client_a,'STAGE5CAR00000001',created,created+interval '15 minutes') RETURNING id INTO first_booking;
    UPDATE public.bookings SET status='expired',closed_at=expires_at
    WHERE status='active' AND expires_at<=checked AND (user_id=client_a OR car_vin='STAGE5CAR00000001');
    IF NOT EXISTS(SELECT 1 FROM public.bookings WHERE id=first_booking AND status='expired' AND closed_at=expires_at)
    THEN RAISE EXCEPTION 'expiration did not preserve its exact boundary'; END IF;
    INSERT INTO public.bookings (user_id,car_vin,created_at,expires_at)
    VALUES (client_a,'STAGE5CAR00000001',checked,checked+interval '15 minutes') RETURNING id INTO second_booking;
    BEGIN
        INSERT INTO public.bookings (user_id,car_vin,created_at,expires_at)
        VALUES (client_a,'STAGE5CAR00000002',checked,checked+interval '15 minutes');
        RAISE EXCEPTION 'client acquired a second active booking';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO public.bookings (user_id,car_vin,created_at,expires_at)
        VALUES (client_b,'STAGE5CAR00000001',checked,checked+interval '15 minutes');
        RAISE EXCEPTION 'car acquired a second active booking';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    UPDATE public.bookings SET status='used',closed_at=checked WHERE id=second_booking;
    INSERT INTO public.trips (booking_id,tariff_price_id,started_at,start_latitude,start_longitude,start_fuel_l,consumption_l_per_100km)
    VALUES (second_booking,price,checked,55.75,37.61,5,8) RETURNING id INTO first_trip;
    BEGIN
        INSERT INTO public.bookings (user_id,car_vin,created_at,expires_at)
        VALUES (client_a,'STAGE5CAR00000002',checked,checked+interval '15 minutes');
        RAISE EXCEPTION 'client acquired a booking during an active trip';
    EXCEPTION WHEN check_violation THEN
        GET STACKED DIAGNOSTICS failed_constraint=CONSTRAINT_NAME;
        IF failed_constraint<>'rentals_client_busy' THEN RAISE; END IF;
    END;
    BEGIN
        INSERT INTO public.bookings (user_id,car_vin,created_at,expires_at)
        VALUES (client_b,'STAGE5CAR00000001',checked,checked+interval '15 minutes');
        RAISE EXCEPTION 'car acquired a booking during an active trip';
    EXCEPTION WHEN check_violation THEN
        GET STACKED DIAGNOSTICS failed_constraint=CONSTRAINT_NAME;
        IF failed_constraint<>'rentals_car_busy' THEN RAISE; END IF;
    END;
    BEGIN
        INSERT INTO public.bookings (user_id,car_vin,created_at,expires_at,status,closed_at)
        VALUES (client_a,'STAGE5CAR00000002',checked,checked+interval '15 minutes','used',checked) RETURNING id INTO first_booking;
        BEGIN
            INSERT INTO public.trips (booking_id,tariff_price_id,started_at,start_latitude,start_longitude,start_fuel_l,consumption_l_per_100km)
            VALUES (first_booking,price,checked,55.75,37.61,20,8);
            RAISE EXCEPTION 'client acquired a second active trip';
        EXCEPTION WHEN check_violation THEN
            GET STACKED DIAGNOSTICS failed_constraint=CONSTRAINT_NAME;
            IF failed_constraint<>'rentals_client_busy' THEN RAISE; END IF;
        END;
        -- Откатить и специально созданную бронь used без поездки.
        RAISE EXCEPTION USING ERRCODE='ZX001',MESSAGE='rollback the rejected-trip fixture';
    EXCEPTION WHEN SQLSTATE 'ZX001' THEN NULL;
    END;
    SET CONSTRAINTS ALL IMMEDIATE;
    SET CONSTRAINTS ALL DEFERRED;
END;
$checks$;
SELECT 'stage5_booking_checks_passed' AS verification;
