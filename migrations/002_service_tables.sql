CREATE TABLE public.sessions (
    id bigint GENERATED ALWAYS AS IDENTITY CONSTRAINT sessions_pk PRIMARY KEY,
    user_id bigint NOT NULL,
    token_hash bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    expires_at timestamptz NOT NULL,
    CONSTRAINT sessions_user_fk FOREIGN KEY (user_id)
        REFERENCES public.users (id) ON DELETE CASCADE ON UPDATE RESTRICT,
    CONSTRAINT sessions_token_hash_unique UNIQUE (token_hash),
    CONSTRAINT sessions_token_hash_length CHECK (octet_length(token_hash) = 32),
    CONSTRAINT sessions_period CHECK (isfinite(created_at) AND isfinite(expires_at) AND expires_at > created_at)
);
CREATE INDEX sessions_user_idx ON public.sessions (user_id);
CREATE INDEX sessions_expiration_idx ON public.sessions (expires_at);

CREATE TABLE public.idempotency_records (
    id bigint GENERATED ALWAYS AS IDENTITY CONSTRAINT idempotency_records_pk PRIMARY KEY,
    user_id bigint NOT NULL,
    operation text NOT NULL,
    key text NOT NULL,
    request_hash bytea NOT NULL,
    response_status smallint NOT NULL,
    response_body jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    expires_at timestamptz NOT NULL,
    CONSTRAINT idempotency_records_user_fk FOREIGN KEY (user_id)
        REFERENCES public.users (id) ON DELETE CASCADE ON UPDATE RESTRICT,
    CONSTRAINT idempotency_records_scope_unique UNIQUE (user_id, operation, key),
    CONSTRAINT idempotency_records_operation_format CHECK (operation ~ '^[a-z][a-z0-9_]{0,63}$'),
    CONSTRAINT idempotency_records_key_format CHECK (key ~ '^[A-Za-z0-9_-]{16,128}$'),
    CONSTRAINT idempotency_records_hash_length CHECK (octet_length(request_hash) = 32),
    CONSTRAINT idempotency_records_success_status CHECK (response_status BETWEEN 200 AND 299),
    CONSTRAINT idempotency_records_json_object CHECK (jsonb_typeof(response_body) = 'object'),
    CONSTRAINT idempotency_records_period CHECK (isfinite(created_at) AND isfinite(expires_at) AND expires_at > created_at)
);
CREATE INDEX idempotency_records_expiration_idx ON public.idempotency_records (expires_at);

CREATE TABLE public.audit_log (
    id bigint GENERATED ALWAYS AS IDENTITY CONSTRAINT audit_log_pk PRIMARY KEY,
    entity_type text NOT NULL,
    entity_key text NOT NULL,
    operation text NOT NULL,
    changed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    actor_user_id bigint,
    request_id text,
    old_data jsonb,
    new_data jsonb,
    CONSTRAINT audit_log_actor_fk FOREIGN KEY (actor_user_id)
        REFERENCES public.users (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    CONSTRAINT audit_log_entity_values CHECK (entity_type IN ('cars', 'bookings', 'trips', 'tariff_prices')),
    CONSTRAINT audit_log_entity_key_format CHECK (char_length(entity_key) BETWEEN 1 AND 128),
    CONSTRAINT audit_log_operation_values CHECK (operation IN ('INSERT', 'UPDATE', 'DELETE')),
    CONSTRAINT audit_log_time_finite CHECK (isfinite(changed_at)),
    CONSTRAINT audit_log_request_id_format CHECK (request_id IS NULL OR char_length(btrim(request_id)) BETWEEN 1 AND 128),
    CONSTRAINT audit_log_old_object CHECK (old_data IS NULL OR jsonb_typeof(old_data) = 'object'),
    CONSTRAINT audit_log_new_object CHECK (new_data IS NULL OR jsonb_typeof(new_data) = 'object'),
    CONSTRAINT audit_log_operation_data CHECK (
        (operation = 'INSERT' AND old_data IS NULL AND new_data IS NOT NULL)
        OR (operation = 'UPDATE' AND old_data IS NOT NULL AND new_data IS NOT NULL)
        OR (operation = 'DELETE' AND old_data IS NOT NULL AND new_data IS NULL)
    )
);
CREATE INDEX audit_log_entity_history_idx ON public.audit_log (entity_type, entity_key, changed_at DESC, id DESC);
CREATE INDEX audit_log_time_idx ON public.audit_log (changed_at DESC, id DESC);
CREATE INDEX audit_log_actor_idx ON public.audit_log (actor_user_id) WHERE actor_user_id IS NOT NULL;
