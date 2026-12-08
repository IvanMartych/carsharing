CREATE FUNCTION public.audit_entity_change() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    previous_row jsonb;
    current_row jsonb;
    key_column text;
BEGIN
    IF TG_OP = 'UPDATE' AND NEW IS NOT DISTINCT FROM OLD THEN
        RETURN NULL;
    END IF;
    IF TG_OP <> 'INSERT' THEN
        previous_row := to_jsonb(OLD);
    END IF;
    IF TG_OP <> 'DELETE' THEN
        current_row := to_jsonb(NEW);
    END IF;
    key_column := CASE WHEN TG_TABLE_NAME = 'cars' THEN 'vin' ELSE 'id' END;

    INSERT INTO public.audit_log (
        entity_type, entity_key, operation, actor_user_id, request_id, old_data, new_data
    ) VALUES (
        TG_TABLE_NAME,
        COALESCE(current_row, previous_row) ->> key_column,
        TG_OP,
        NULLIF(current_setting('carsharing.actor_user_id', true), '')::bigint,
        NULLIF(current_setting('carsharing.request_id', true), ''),
        previous_row,
        current_row
    );
    RETURN NULL;
END;
$$;

-- Только владелец функции пишет журнал. Приложение не получает INSERT в audit_log.
REVOKE ALL ON FUNCTION public.audit_entity_change() FROM PUBLIC;

CREATE TRIGGER cars_audit AFTER INSERT OR UPDATE OR DELETE ON public.cars
    FOR EACH ROW EXECUTE FUNCTION public.audit_entity_change();
CREATE TRIGGER bookings_audit AFTER INSERT OR UPDATE OR DELETE ON public.bookings
    FOR EACH ROW EXECUTE FUNCTION public.audit_entity_change();
CREATE TRIGGER trips_audit AFTER INSERT OR UPDATE OR DELETE ON public.trips
    FOR EACH ROW EXECUTE FUNCTION public.audit_entity_change();
CREATE TRIGGER tariff_prices_audit AFTER INSERT OR UPDATE OR DELETE ON public.tariff_prices
    FOR EACH ROW EXECUTE FUNCTION public.audit_entity_change();
