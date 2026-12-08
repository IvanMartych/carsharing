-- stage5_search_count подготовлен из настоящего availableCarsSQL приложения.
DO $checks$
DECLARE
    suffix text:=txid_current()::text;
    category bigint;
    model bigint;
    client bigint;
    booking bigint;
    checked timestamptz:=clock_timestamp();
    count_query text;
    found bigint;
BEGIN
    INSERT INTO public.users (email,password_hash,first_name,last_name,role,driver_license_number)
    VALUES ('search-'||suffix||'@example.test','fixture','Test','Search','client',lpad((txid_current()*10+3)::text,10,'0')) RETURNING id INTO client;
    INSERT INTO public.tariff_categories (name) VALUES ('Search-'||suffix) RETURNING id INTO category;
    INSERT INTO public.tariff_prices (tariff_category_id,price_per_minute_kopecks,valid_from)
    VALUES (category,1500,checked-interval '1 day');
    INSERT INTO public.car_models (brand,model_name,model_year,transmission,seats,tank_capacity_l,consumption_l_per_100km)
    VALUES ('Search',suffix,2025,'automatic',5,50,8) RETURNING id INTO model;
    INSERT INTO public.cars (vin,registration_number,model_id,tariff_category_id,fuel_l,latitude,longitude)
    VALUES ('SEARCHCAR00000001','SEARCH-A',model,category,5,55.75,37.61),
           ('SEARCHCAR00000002','SEARCH-B',model,category,20,55.75,37.611);
    count_query:=format('EXECUTE stage5_search_count(55.75,37.61,''5000'',''5.000'',%L,'''',%L,'''',0,0)',checked,category);
    EXECUTE count_query INTO found;
    IF found<>2 THEN RAISE EXCEPTION 'free cars or 5 litre boundary missing: %',found; END IF;
    UPDATE public.cars SET fuel_l=4.999 WHERE vin='SEARCHCAR00000001';
    EXECUTE count_query INTO found;
    IF found<>1 THEN RAISE EXCEPTION 'low fuel car remained visible'; END IF;
    UPDATE public.cars SET fuel_l=5,status='maintenance' WHERE vin='SEARCHCAR00000001';
    EXECUTE count_query INTO found;
    IF found<>1 THEN RAISE EXCEPTION 'maintenance car remained visible'; END IF;
    UPDATE public.cars SET status='in_service',unavailable_until=checked+interval '12 hours' WHERE vin='SEARCHCAR00000001';
    EXECUTE count_query INTO found;
    IF found<>1 THEN RAISE EXCEPTION 'temporarily unavailable car remained visible'; END IF;
    UPDATE public.cars SET unavailable_until=checked WHERE vin='SEARCHCAR00000001';
    EXECUTE count_query INTO found;
    IF found<>2 THEN RAISE EXCEPTION 'unavailability equality boundary is incorrect'; END IF;
    UPDATE public.tariff_categories SET is_active=false WHERE id=category;
    EXECUTE count_query INTO found;
    IF found<>0 THEN RAISE EXCEPTION 'inactive category remained visible'; END IF;
    UPDATE public.tariff_categories SET is_active=true WHERE id=category;
    UPDATE public.tariff_prices SET valid_from=checked+interval '1 hour' WHERE tariff_category_id=category;
    EXECUTE count_query INTO found;
    IF found<>0 THEN RAISE EXCEPTION 'car without current price remained visible'; END IF;
    UPDATE public.tariff_prices SET valid_from=checked WHERE tariff_category_id=category;
    EXECUTE count_query INTO found;
    IF found<>2 THEN RAISE EXCEPTION 'price start equality boundary is incorrect'; END IF;

    INSERT INTO public.bookings (user_id,car_vin,created_at,expires_at)
    VALUES (client,'SEARCHCAR00000001',checked-interval '15 minutes',checked) RETURNING id INTO booking;
    EXECUTE count_query INTO found;
    IF found<>2 THEN RAISE EXCEPTION 'expired status active blocked search'; END IF;
    UPDATE public.bookings SET status='expired',closed_at=expires_at WHERE id=booking;
    INSERT INTO public.bookings (user_id,car_vin,created_at,expires_at)
    VALUES (client,'SEARCHCAR00000001',checked,checked+interval '15 minutes') RETURNING id INTO booking;
    EXECUTE count_query INTO found;
    IF found<>1 THEN RAISE EXCEPTION 'reserved car remained visible'; END IF;
    UPDATE public.bookings SET status='cancelled',closed_at=checked WHERE id=booking;
    EXECUTE count_query INTO found;
    IF found<>2 THEN RAISE EXCEPTION 'cancelled booking still blocks search'; END IF;
END;
$checks$;
SELECT 'stage5_search_checks_passed' AS verification;
