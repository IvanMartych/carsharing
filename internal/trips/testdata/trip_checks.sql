DO $checks$
DECLARE
    suffix text := txid_current()::text;
    booked timestamptz := clock_timestamp() - interval '3 minutes';
    started timestamptz := booked + interval '1 minute';
    ended timestamptz := started + interval '60.000001 seconds';
    client bigint;
    model bigint;
    category bigint;
    old_price bigint;
    selected_price bigint;
    zone bigint;
    distant_zone bigint;
    booking bigint;
    trip bigint;
    distance numeric;
    used_fuel numeric;
    amount bigint;
    previous_audit bigint;
    refueled_at timestamptz;
    failed_constraint text;
BEGIN
    IF public.calculate_trip_price(started, started, 1000, 'ceil_minute_v1') <> 1000
       OR public.calculate_trip_price(started, started+interval '60 seconds', 1000, 'ceil_minute_v1') <> 1000
       OR public.calculate_trip_price(started, ended, 1000, 'ceil_minute_v1') <> 2000
       OR public.trip_billable_minutes(started, started+interval '61 seconds') <> 2
       OR public.calculate_fuel_used(0,8) <> 0
       OR public.calculate_fuel_used(0.001,0.001) <> 0.001
       OR public.calculate_fuel_used(12.5,8) <> 0.001
       OR public.calculate_fuel_used(12.501,8) <> 0.002
    THEN RAISE EXCEPTION 'calculation boundary is incorrect'; END IF;
    BEGIN
        PERFORM public.calculate_trip_price(started, ended, 9223372036854775807, 'ceil_minute_v1');
        RAISE EXCEPTION 'price overflow was accepted';
    EXCEPTION WHEN numeric_value_out_of_range THEN NULL;
    END;
    BEGIN
        PERFORM public.calculate_trip_price(started, started-interval '1 microsecond', 1000, 'ceil_minute_v1');
        RAISE EXCEPTION 'negative duration was accepted';
    EXCEPTION WHEN invalid_parameter_value THEN NULL;
    END;
    BEGIN
        PERFORM public.calculate_fuel_used('NaN',8);
        RAISE EXCEPTION 'NaN distance was accepted';
    EXCEPTION WHEN invalid_parameter_value THEN NULL;
    END;

    INSERT INTO public.users (email,password_hash,first_name,last_name,role,driver_license_number)
    VALUES ('trip-'||suffix||'@example.test','fixture','Test','Trip','client',lpad((txid_current()*10+5)::text,10,'0')) RETURNING id INTO client;
    PERFORM set_config('carsharing.actor_user_id',client::text,true);
    PERFORM set_config('carsharing.request_id','stage6-check-'||suffix,true);
    INSERT INTO public.car_models (brand,model_name,model_year,transmission,seats,tank_capacity_l,consumption_l_per_100km)
    VALUES ('Trip',suffix,2025,'automatic',5,50,8) RETURNING id INTO model;
    INSERT INTO public.tariff_categories (name) VALUES ('Trip-'||suffix) RETURNING id INTO category;
    INSERT INTO public.tariff_prices (tariff_category_id,price_per_minute_kopecks,valid_from,valid_to)
    VALUES (category,1000,booked-interval '1 day',started) RETURNING id INTO old_price;
    INSERT INTO public.tariff_prices (tariff_category_id,price_per_minute_kopecks,valid_from)
    VALUES (category,1500,started) RETURNING id INTO selected_price;
    INSERT INTO public.finish_zones (name,center_latitude,center_longitude,radius_m)
    VALUES ('Trip-zone-'||suffix,55.75,37.61,1000) RETURNING id INTO zone;
    INSERT INTO public.finish_zones (name,center_latitude,center_longitude,radius_m)
    VALUES ('Trip-zone-overlap-'||suffix,55.75,37.61,1000);
    INSERT INTO public.finish_zones (name,center_latitude,center_longitude,radius_m)
    VALUES ('Trip-far-'||suffix,56.75,37.61,1000) RETURNING id INTO distant_zone;
    INSERT INTO public.cars (vin,registration_number,model_id,tariff_category_id,fuel_l,latitude,longitude)
    VALUES ('TRAPCAR0000000001','TRIP-A',model,category,5,55.75,37.61);
    INSERT INTO public.bookings (user_id,car_vin,created_at,expires_at)
    VALUES (client,'TRAPCAR0000000001',booked,booked+interval '15 minutes') RETURNING id INTO booking;

    BEGIN
        INSERT INTO public.trips (booking_id,tariff_price_id,started_at,start_latitude,start_longitude,start_fuel_l,consumption_l_per_100km)
        VALUES (booking,selected_price,started,55.75,37.61,4.999,8);
        RAISE EXCEPTION 'false fuel snapshot was accepted';
    EXCEPTION WHEN check_violation THEN
        GET STACKED DIAGNOSTICS failed_constraint=CONSTRAINT_NAME;
        IF failed_constraint <> 'trips_start_matches_car' THEN RAISE; END IF;
    END;
    BEGIN
        INSERT INTO public.trips (booking_id,tariff_price_id,started_at,start_latitude,start_longitude,start_fuel_l,consumption_l_per_100km)
        VALUES (booking,old_price,started,55.75,37.61,5,8);
        RAISE EXCEPTION 'old price remained valid at its upper boundary';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    UPDATE public.bookings SET status='used',closed_at=started WHERE id=booking;
    INSERT INTO public.trips (booking_id,tariff_price_id,started_at,start_latitude,start_longitude,start_fuel_l,consumption_l_per_100km)
    VALUES (booking,selected_price,started,55.75,37.61,5,8) RETURNING id INTO trip;
    BEGIN
        UPDATE public.tariff_prices SET price_per_minute_kopecks=9999 WHERE id=selected_price;
        RAISE EXCEPTION 'used rate was changed';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    -- Отключение категории не лишает возможности закончить уже начатую поездку.
    UPDATE public.tariff_categories SET is_active=false WHERE id=category;
    distance := public.geo_distance_m(55.75,37.61,55.751,37.612);
    used_fuel := public.calculate_fuel_used(distance,8);
    amount := public.calculate_trip_price(started,ended,1500,'ceil_minute_v1');
    SELECT count(*) INTO previous_audit FROM public.audit_log;

    BEGIN
        UPDATE public.trips SET ended_at=ended,end_latitude=56.75,end_longitude=37.61,
            finish_zone_id=zone,distance_m=public.geo_distance_m(55.75,37.61,56.75,37.61),
            fuel_used_l=public.calculate_fuel_used(public.geo_distance_m(55.75,37.61,56.75,37.61),8),
            total_price_kopecks=amount WHERE id=trip;
        RAISE EXCEPTION 'finish outside its zone was accepted';
    EXCEPTION WHEN check_violation THEN
        GET STACKED DIAGNOSTICS failed_constraint=CONSTRAINT_NAME;
        IF failed_constraint <> 'trips_finish_zone_valid' THEN RAISE; END IF;
    END;
    BEGIN
        UPDATE public.trips SET ended_at=ended,end_latitude=56.75,end_longitude=37.61,
            finish_zone_id=distant_zone,distance_m=public.geo_distance_m(55.75,37.61,56.75,37.61),
            fuel_used_l=public.calculate_fuel_used(public.geo_distance_m(55.75,37.61,56.75,37.61),8),
            total_price_kopecks=amount WHERE id=trip;
        RAISE EXCEPTION 'finish with insufficient fuel was accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        UPDATE public.trips SET ended_at=ended,end_latitude=55.751,end_longitude=37.612,
            finish_zone_id=zone,distance_m=distance,fuel_used_l=used_fuel,total_price_kopecks=amount+1 WHERE id=trip;
        RAISE EXCEPTION 'false trip result was accepted';
    EXCEPTION WHEN check_violation THEN
        GET STACKED DIAGNOSTICS failed_constraint=CONSTRAINT_NAME;
        IF failed_constraint <> 'trips_result_matches_calculation' THEN RAISE; END IF;
    END;
    BEGIN
        UPDATE public.trips SET ended_at=ended,end_latitude=55.751,end_longitude=37.612,
            finish_zone_id=zone,distance_m=distance,fuel_used_l=used_fuel,total_price_kopecks=amount WHERE id=trip;
        UPDATE public.cars SET latitude=55.751,longitude=37.612,fuel_l=5-used_fuel WHERE vin='TRAPCAR0000000001';
        INSERT INTO public.payments (trip_id,paid_at,amount_kopecks) VALUES (trip,ended,0);
        RAISE EXCEPTION 'invalid payment was accepted';
    EXCEPTION WHEN check_violation THEN
        GET STACKED DIAGNOSTICS failed_constraint=CONSTRAINT_NAME;
        IF failed_constraint <> 'payments_amount_positive' THEN RAISE; END IF;
    END;
    IF EXISTS(SELECT 1 FROM public.trips WHERE id=trip AND ended_at IS NOT NULL)
       OR NOT EXISTS(SELECT 1 FROM public.cars WHERE vin='TRAPCAR0000000001' AND fuel_l=5 AND latitude=55.75 AND longitude=37.61)
       OR (SELECT count(*) FROM public.audit_log) <> previous_audit THEN
        RAISE EXCEPTION 'failed payment did not roll back trip, car and audit';
    END IF;

    UPDATE public.trips SET ended_at=ended,end_latitude=55.751,end_longitude=37.612,
        finish_zone_id=zone,distance_m=distance,fuel_used_l=used_fuel,total_price_kopecks=amount WHERE id=trip;
    UPDATE public.cars SET latitude=55.751,longitude=37.612,fuel_l=5-used_fuel,location_updated_at=ended WHERE vin='TRAPCAR0000000001';
    INSERT INTO public.payments (trip_id,paid_at,amount_kopecks) VALUES (trip,ended,amount);
    SET CONSTRAINTS ALL IMMEDIATE;
    SET CONSTRAINTS ALL DEFERRED;
    IF amount<>3000 OR NOT EXISTS(SELECT 1 FROM public.cars WHERE vin='TRAPCAR0000000001' AND fuel_l=5-used_fuel AND fuel_l<5)
       OR NOT EXISTS(SELECT 1 FROM public.payments WHERE trip_id=trip AND paid_at=ended AND amount_kopecks=amount)
       OR NOT EXISTS(SELECT 1 FROM public.audit_log WHERE entity_type='trips' AND entity_key=trip::text
           AND operation='UPDATE' AND actor_user_id=client AND request_id='stage6-check-'||suffix)
    THEN RAISE EXCEPTION 'completed result or audit is incorrect'; END IF;
    BEGIN
        INSERT INTO public.payments (trip_id,paid_at,amount_kopecks) VALUES (trip,ended,amount);
        RAISE EXCEPTION 'second payment was accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    BEGIN
        UPDATE public.trips SET total_price_kopecks=amount+1 WHERE id=trip;
        RAISE EXCEPTION 'completed trip was changed';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    refueled_at := clock_timestamp();
    UPDATE public.cars SET fuel_l=40,unavailable_until=refueled_at+interval '12 hours'
    WHERE vin='TRAPCAR0000000001';
    IF NOT EXISTS(SELECT 1 FROM public.cars WHERE vin='TRAPCAR0000000001' AND fuel_l=40
        AND unavailable_until=refueled_at+interval '12 hours') THEN
        RAISE EXCEPTION 'refuel target or unavailability window is incorrect';
    END IF;
    BEGIN
        UPDATE public.cars SET fuel_l=50.001 WHERE vin='TRAPCAR0000000001';
        RAISE EXCEPTION 'refuel above tank capacity was accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
END;
$checks$;
SELECT 'stage6_trip_checks_passed' AS verification;
