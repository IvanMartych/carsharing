-- Проверки выполняются в откатываемой транзакции с правами приложения.
DO $checks$
DECLARE
    suffix text := txid_current()::text;
    administrator bigint;
    category bigint;
    previous bigint;
    planned bigint;
    first_start timestamptz := clock_timestamp();
    boundary timestamptz;
    model bigint;
    car_vin text := 'ZZZ' || lpad(suffix, 14, '0');
    session_digest bytea := decode(repeat('ab',32),'hex');
    found_role text;
BEGIN
    INSERT INTO public.users (email,password_hash,first_name,last_name,role)
    VALUES ('catalog-' || suffix || '@example.test','test-fixture','Test','Admin','admin')
    RETURNING id INTO administrator;
    PERFORM set_config('carsharing.actor_user_id',administrator::text,true);
    PERFORM set_config('carsharing.request_id','catalog-check-' || suffix,true);

    INSERT INTO public.tariff_categories (name,is_active) VALUES ('catalog-' || suffix,true)
    RETURNING id INTO category;
    PERFORM id FROM public.tariff_categories WHERE id=category FOR UPDATE;
    INSERT INTO public.tariff_prices (tariff_category_id,price_per_minute_kopecks,valid_from)
    VALUES (category,1500,first_start) RETURNING id INTO previous;
    boundary := first_start + interval '3 hours';
    UPDATE public.tariff_prices SET valid_to=boundary WHERE id=previous;
    INSERT INTO public.tariff_prices (tariff_category_id,price_per_minute_kopecks,valid_from)
    VALUES (category,1600,boundary) RETURNING id INTO planned;

    -- Перенос вперёд: сначала сужается новый период, затем расширяется предыдущий.
    boundary := first_start + interval '4 hours';
    UPDATE public.tariff_prices SET valid_from=boundary WHERE id=planned;
    UPDATE public.tariff_prices SET valid_to=boundary WHERE id=previous;
    -- Перенос назад: сначала сужается предыдущий период, затем расширяется новый.
    boundary := first_start + interval '2 hours';
    UPDATE public.tariff_prices SET valid_to=boundary WHERE id=previous;
    UPDATE public.tariff_prices SET valid_from=boundary WHERE id=planned;
    IF NOT EXISTS (
        SELECT 1 FROM public.tariff_prices a JOIN public.tariff_prices b ON a.valid_to=b.valid_from
        WHERE a.id=previous AND b.id=planned AND b.valid_from=boundary
    ) THEN RAISE EXCEPTION 'price boundary was not preserved'; END IF;
    BEGIN
        INSERT INTO public.tariff_prices (tariff_category_id,price_per_minute_kopecks,valid_from)
        VALUES (category,1700,boundary + interval '1 hour');
        RAISE EXCEPTION 'overlapping price accepted';
    EXCEPTION WHEN exclusion_violation THEN NULL;
    END;
    DELETE FROM public.tariff_prices WHERE id=planned;
    UPDATE public.tariff_prices SET valid_to=NULL WHERE id=previous;
    IF NOT EXISTS (SELECT 1 FROM public.tariff_prices WHERE id=previous AND valid_to IS NULL)
    THEN RAISE EXCEPTION 'previous period did not reopen'; END IF;

    INSERT INTO public.car_models (brand,model_name,model_year,transmission,seats,tank_capacity_l,consumption_l_per_100km)
    VALUES ('Catalog','Check-' || suffix,2025,'automatic',5,'45.000'::text::numeric,'7.125'::text::numeric)
    RETURNING id INTO model;
    INSERT INTO public.cars (vin,registration_number,model_id,tariff_category_id,fuel_l,latitude,longitude)
    VALUES (car_vin, 'T' || suffix,model,category,'35.125'::text::numeric,'0.000000'::text::numeric,'37.000001'::text::numeric);
    IF NOT EXISTS (SELECT 1 FROM public.cars WHERE vin=car_vin AND fuel_l::text='35.125' AND longitude=37.000001)
    THEN RAISE EXCEPTION 'decimal input changed'; END IF;
    IF NOT EXISTS (SELECT 1 FROM public.audit_log WHERE entity_type='cars' AND entity_key=car_vin
        AND actor_user_id=administrator AND request_id='catalog-check-' || suffix)
    THEN RAISE EXCEPTION 'audit context is missing'; END IF;
    BEGIN
        UPDATE public.cars SET fuel_l='45.001'::text::numeric WHERE vin=car_vin;
        RAISE EXCEPTION 'fuel greater than tank accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    WITH moment AS (SELECT clock_timestamp() AS created)
    INSERT INTO public.sessions (user_id,token_hash,created_at,expires_at)
    SELECT administrator,session_digest,created,created + 3600::bigint * interval '1 second' FROM moment;
    SELECT u.role INTO found_role FROM public.sessions s JOIN public.users u ON u.id=s.user_id
    WHERE s.token_hash=session_digest AND s.expires_at>clock_timestamp();
    IF found_role IS DISTINCT FROM 'admin' THEN RAISE EXCEPTION 'session did not resolve current role'; END IF;
    UPDATE public.users SET role='operator' WHERE id=administrator;
    SELECT u.role INTO found_role FROM public.sessions s JOIN public.users u ON u.id=s.user_id
    WHERE s.token_hash=session_digest AND s.expires_at>clock_timestamp();
    IF found_role IS DISTINCT FROM 'operator' THEN RAISE EXCEPTION 'session retained old role'; END IF;
    DELETE FROM public.sessions WHERE token_hash=session_digest;
    IF EXISTS (SELECT 1 FROM public.sessions WHERE token_hash=session_digest)
    THEN RAISE EXCEPTION 'logout retained session'; END IF;
END;
$checks$;
SELECT 'stage4_catalog_checks_passed' AS verification;
