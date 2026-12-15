-- Девять предметных таблиц. Денежные суммы — целые копейки, время — timestamptz.
CREATE TABLE public.users (
    id bigint GENERATED ALWAYS AS IDENTITY CONSTRAINT users_pk PRIMARY KEY,
    email text NOT NULL,
    password_hash text NOT NULL,
    first_name text NOT NULL,
    last_name text NOT NULL,
    phone text,
    driver_license_number text,
    role text NOT NULL,
    is_active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT users_email_unique UNIQUE (email),
    CONSTRAINT users_driver_license_unique UNIQUE (driver_license_number),
    CONSTRAINT users_email_format CHECK (
        email = lower(btrim(email)) AND char_length(email) BETWEEN 3 AND 254
        AND email ~ '^[^[:space:]@]+@[^[:space:]@]+\.[^[:space:]@]+$'
    ),
    CONSTRAINT users_password_hash_not_empty CHECK (char_length(btrim(password_hash)) > 0),
    CONSTRAINT users_first_name_format CHECK (char_length(btrim(first_name)) BETWEEN 1 AND 100),
    CONSTRAINT users_last_name_format CHECK (char_length(btrim(last_name)) BETWEEN 1 AND 100),
    CONSTRAINT users_phone_format CHECK (phone IS NULL OR phone ~ '^\+[0-9]{10,15}$'),
    CONSTRAINT users_role_values CHECK (role IN ('client', 'operator', 'admin')),
    CONSTRAINT users_driver_license_format CHECK (
        driver_license_number IS NULL OR driver_license_number ~ '^[0-9]{10}$'
    ),
    CONSTRAINT users_client_license_required CHECK (role <> 'client' OR driver_license_number IS NOT NULL),
    CONSTRAINT users_timestamps CHECK (isfinite(created_at) AND isfinite(updated_at) AND updated_at >= created_at)
);

CREATE TABLE public.car_models (
    id bigint GENERATED ALWAYS AS IDENTITY CONSTRAINT car_models_pk PRIMARY KEY,
    brand text NOT NULL,
    model_name text NOT NULL,
    model_year smallint NOT NULL,
    transmission text NOT NULL,
    seats smallint NOT NULL,
    tank_capacity_l numeric(9,3) NOT NULL,
    consumption_l_per_100km numeric(7,3) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT car_models_brand_format CHECK (brand = btrim(brand) AND char_length(brand) BETWEEN 1 AND 80),
    CONSTRAINT car_models_name_format CHECK (model_name = btrim(model_name) AND char_length(model_name) BETWEEN 1 AND 100),
    CONSTRAINT car_models_year_range CHECK (model_year BETWEEN 1980 AND 2100),
    CONSTRAINT car_models_transmission_values CHECK (transmission IN ('automatic', 'manual')),
    CONSTRAINT car_models_seats_range CHECK (seats BETWEEN 1 AND 9),
    CONSTRAINT car_models_tank_range CHECK (tank_capacity_l > 0 AND tank_capacity_l <= 200),
    CONSTRAINT car_models_consumption_range CHECK (consumption_l_per_100km > 0 AND consumption_l_per_100km <= 100),
    CONSTRAINT car_models_timestamps CHECK (isfinite(created_at) AND isfinite(updated_at) AND updated_at >= created_at)
);
CREATE UNIQUE INDEX car_models_identity_uidx ON public.car_models (lower(brand), lower(model_name), model_year);

CREATE TABLE public.tariff_categories (
    id bigint GENERATED ALWAYS AS IDENTITY CONSTRAINT tariff_categories_pk PRIMARY KEY,
    name text NOT NULL,
    description text,
    is_active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT tariff_categories_name_format CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 80),
    CONSTRAINT tariff_categories_description_length CHECK (char_length(description) <= 2000),
    CONSTRAINT tariff_categories_timestamps CHECK (isfinite(created_at) AND isfinite(updated_at) AND updated_at >= created_at)
);
CREATE UNIQUE INDEX tariff_categories_name_uidx ON public.tariff_categories (lower(name));

CREATE TABLE public.tariff_prices (
    id bigint GENERATED ALWAYS AS IDENTITY CONSTRAINT tariff_prices_pk PRIMARY KEY,
    tariff_category_id bigint NOT NULL,
    price_per_minute_kopecks bigint NOT NULL,
    billing_rule text NOT NULL DEFAULT 'ceil_minute_v1',
    valid_from timestamptz NOT NULL,
    valid_to timestamptz,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT tariff_prices_category_fk FOREIGN KEY (tariff_category_id)
        REFERENCES public.tariff_categories (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    CONSTRAINT tariff_prices_category_start_unique UNIQUE (tariff_category_id, valid_from),
    CONSTRAINT tariff_prices_amount_range CHECK (price_per_minute_kopecks BETWEEN 1 AND 1000000),
    CONSTRAINT tariff_prices_billing_rule CHECK (billing_rule = 'ceil_minute_v1'),
    CONSTRAINT tariff_prices_period CHECK (
        isfinite(valid_from) AND (valid_to IS NULL OR (isfinite(valid_to) AND valid_to > valid_from))
    ),
    CONSTRAINT tariff_prices_created_at_finite CHECK (isfinite(created_at)),
    -- NULL у valid_to означает бесконечный верхний предел; соседние интервалы разрешены.
    CONSTRAINT tariff_prices_no_overlap EXCLUDE USING gist (
        tariff_category_id WITH =,
        tstzrange(valid_from, valid_to, '[)') WITH &&
    )
);

CREATE TABLE public.finish_zones (
    id bigint GENERATED ALWAYS AS IDENTITY CONSTRAINT finish_zones_pk PRIMARY KEY,
    name text NOT NULL,
    center_latitude numeric(9,6) NOT NULL,
    center_longitude numeric(9,6) NOT NULL,
    radius_m numeric(12,3) NOT NULL,
    is_active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT finish_zones_name_format CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 100),
    CONSTRAINT finish_zones_latitude_range CHECK (center_latitude BETWEEN -90 AND 90),
    CONSTRAINT finish_zones_longitude_range CHECK (center_longitude BETWEEN -180 AND 180),
    CONSTRAINT finish_zones_radius_range CHECK (radius_m BETWEEN 1 AND 50000),
    CONSTRAINT finish_zones_timestamps CHECK (isfinite(created_at) AND isfinite(updated_at) AND updated_at >= created_at)
);
CREATE UNIQUE INDEX finish_zones_name_uidx ON public.finish_zones (lower(name));

CREATE TABLE public.cars (
    vin varchar(17) CONSTRAINT cars_pk PRIMARY KEY,
    registration_number text NOT NULL,
    model_id bigint NOT NULL,
    tariff_category_id bigint NOT NULL,
    status text NOT NULL DEFAULT 'in_service',
    fuel_l numeric(9,3) NOT NULL,
    latitude numeric(9,6) NOT NULL,
    longitude numeric(9,6) NOT NULL,
    location_updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    unavailable_until timestamptz,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT cars_registration_number_unique UNIQUE (registration_number),
    CONSTRAINT cars_model_fk FOREIGN KEY (model_id)
        REFERENCES public.car_models (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    CONSTRAINT cars_tariff_category_fk FOREIGN KEY (tariff_category_id)
        REFERENCES public.tariff_categories (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    CONSTRAINT cars_vin_format CHECK (vin ~ '^[A-HJ-NPR-Z0-9]{17}$'),
    CONSTRAINT cars_registration_number_format CHECK (
        registration_number = upper(btrim(registration_number)) AND char_length(registration_number) BETWEEN 1 AND 16
    ),
    CONSTRAINT cars_status_values CHECK (status IN ('in_service', 'maintenance', 'retired')),
    CONSTRAINT cars_fuel_range CHECK (fuel_l BETWEEN 0 AND 200),
    CONSTRAINT cars_latitude_range CHECK (latitude BETWEEN -90 AND 90),
    CONSTRAINT cars_longitude_range CHECK (longitude BETWEEN -180 AND 180),
    CONSTRAINT cars_timestamps CHECK (
        isfinite(created_at) AND isfinite(updated_at) AND isfinite(location_updated_at)
        AND updated_at >= created_at AND (unavailable_until IS NULL OR isfinite(unavailable_until))
    )
);
CREATE INDEX cars_model_idx ON public.cars (model_id);
CREATE INDEX cars_tariff_category_idx ON public.cars (tariff_category_id);

CREATE TABLE public.bookings (
    id bigint GENERATED ALWAYS AS IDENTITY CONSTRAINT bookings_pk PRIMARY KEY,
    user_id bigint NOT NULL,
    car_vin varchar(17) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    expires_at timestamptz NOT NULL,
    status text NOT NULL DEFAULT 'active',
    closed_at timestamptz,
    CONSTRAINT bookings_user_fk FOREIGN KEY (user_id)
        REFERENCES public.users (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    CONSTRAINT bookings_car_fk FOREIGN KEY (car_vin)
        REFERENCES public.cars (vin) ON DELETE RESTRICT ON UPDATE RESTRICT,
    CONSTRAINT bookings_status_values CHECK (status IN ('active', 'cancelled', 'expired', 'used')),
    CONSTRAINT bookings_period CHECK (isfinite(created_at) AND isfinite(expires_at) AND expires_at > created_at),
    CONSTRAINT bookings_closed_at_finite CHECK (closed_at IS NULL OR isfinite(closed_at)),
    CONSTRAINT bookings_closed_state CHECK (
        CASE status
            WHEN 'active' THEN closed_at IS NULL
            WHEN 'expired' THEN closed_at IS NOT NULL AND closed_at = expires_at
            ELSE closed_at IS NOT NULL AND closed_at >= created_at AND closed_at < expires_at
        END
    )
);

-- В предикате нет текущего времени: просроченные строки закрываются операцией бронирования.
CREATE UNIQUE INDEX bookings_one_active_per_client_uidx ON public.bookings (user_id) WHERE status = 'active';
CREATE UNIQUE INDEX bookings_one_active_per_car_uidx ON public.bookings (car_vin) WHERE status = 'active';
CREATE INDEX bookings_client_history_idx ON public.bookings (user_id, created_at DESC, id DESC);
CREATE INDEX bookings_car_history_idx ON public.bookings (car_vin, created_at DESC, id DESC);
CREATE INDEX bookings_expiration_idx ON public.bookings (expires_at, id) WHERE status = 'active';

CREATE TABLE public.trips (
    id bigint GENERATED ALWAYS AS IDENTITY CONSTRAINT trips_pk PRIMARY KEY,
    booking_id bigint NOT NULL,
    tariff_price_id bigint NOT NULL,
    started_at timestamptz NOT NULL,
    start_latitude numeric(9,6) NOT NULL,
    start_longitude numeric(9,6) NOT NULL,
    start_fuel_l numeric(9,3) NOT NULL,
    consumption_l_per_100km numeric(7,3) NOT NULL,
    ended_at timestamptz,
    end_latitude numeric(9,6),
    end_longitude numeric(9,6),
    finish_zone_id bigint,
    distance_m numeric(12,3),
    fuel_used_l numeric(9,3),
    total_price_kopecks bigint,
    CONSTRAINT trips_booking_unique UNIQUE (booking_id),
    CONSTRAINT trips_booking_fk FOREIGN KEY (booking_id)
        REFERENCES public.bookings (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    CONSTRAINT trips_tariff_price_fk FOREIGN KEY (tariff_price_id)
        REFERENCES public.tariff_prices (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    CONSTRAINT trips_finish_zone_fk FOREIGN KEY (finish_zone_id)
        REFERENCES public.finish_zones (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    CONSTRAINT trips_start_latitude_range CHECK (start_latitude BETWEEN -90 AND 90),
    CONSTRAINT trips_start_longitude_range CHECK (start_longitude BETWEEN -180 AND 180),
    CONSTRAINT trips_end_latitude_range CHECK (end_latitude BETWEEN -90 AND 90),
    CONSTRAINT trips_end_longitude_range CHECK (end_longitude BETWEEN -180 AND 180),
    CONSTRAINT trips_start_fuel_range CHECK (start_fuel_l BETWEEN 0 AND 200),
    CONSTRAINT trips_consumption_range CHECK (consumption_l_per_100km > 0 AND consumption_l_per_100km <= 100),
    CONSTRAINT trips_period CHECK (isfinite(started_at) AND (ended_at IS NULL OR (isfinite(ended_at) AND ended_at >= started_at))),
    CONSTRAINT trips_complete_result CHECK (
        num_nonnulls(ended_at, end_latitude, end_longitude, finish_zone_id, distance_m, fuel_used_l, total_price_kopecks) IN (0, 7)
    ),
    -- Верхние границы также исключают numeric NaN, который сравнивается выше обычных чисел.
    CONSTRAINT trips_distance_range CHECK (distance_m BETWEEN 0 AND 21000000),
    CONSTRAINT trips_fuel_used_range CHECK (fuel_used_l >= 0 AND fuel_used_l <= start_fuel_l),
    CONSTRAINT trips_total_price_positive CHECK (total_price_kopecks > 0)
);
CREATE INDEX trips_tariff_price_idx ON public.trips (tariff_price_id);
CREATE INDEX trips_finish_zone_idx ON public.trips (finish_zone_id) WHERE finish_zone_id IS NOT NULL;
CREATE INDEX trips_started_at_idx ON public.trips (started_at, id);
CREATE INDEX trips_ended_at_idx ON public.trips (ended_at, id) WHERE ended_at IS NOT NULL;

CREATE TABLE public.payments (
    id bigint GENERATED ALWAYS AS IDENTITY CONSTRAINT payments_pk PRIMARY KEY,
    trip_id bigint NOT NULL,
    paid_at timestamptz NOT NULL,
    amount_kopecks bigint NOT NULL,
    CONSTRAINT payments_trip_unique UNIQUE (trip_id),
    CONSTRAINT payments_trip_fk FOREIGN KEY (trip_id)
        REFERENCES public.trips (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    CONSTRAINT payments_paid_at_finite CHECK (isfinite(paid_at)),
    CONSTRAINT payments_amount_positive CHECK (amount_kopecks > 0)
);
