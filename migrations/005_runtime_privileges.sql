-- Права выдаются группе без LOGIN, поэтому имя учётной записи задаётся окружением.
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM PUBLIC;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM PUBLIC;

GRANT SELECT, INSERT, UPDATE ON public.users TO carsharing_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON
    public.car_models, public.tariff_categories, public.tariff_prices, public.finish_zones, public.cars
TO carsharing_runtime;
GRANT SELECT, INSERT, UPDATE ON public.bookings, public.trips TO carsharing_runtime;
GRANT SELECT, INSERT ON public.payments TO carsharing_runtime;
GRANT SELECT, INSERT, DELETE ON public.sessions, public.idempotency_records TO carsharing_runtime;
GRANT SELECT ON public.audit_log TO carsharing_runtime;

-- Последовательность журнала доступна только владельцу SECURITY DEFINER-функции.
GRANT USAGE ON SEQUENCE
    public.users_id_seq,
    public.car_models_id_seq,
    public.tariff_categories_id_seq,
    public.tariff_prices_id_seq,
    public.finish_zones_id_seq,
    public.bookings_id_seq,
    public.trips_id_seq,
    public.payments_id_seq,
    public.sessions_id_seq,
    public.idempotency_records_id_seq
TO carsharing_runtime;

REVOKE ALL ON FUNCTION public.touch_updated_at() FROM PUBLIC;
REVOKE ALL ON FUNCTION public.guard_user_changes() FROM PUBLIC;
REVOKE ALL ON FUNCTION public.guard_car_model_changes() FROM PUBLIC;
REVOKE ALL ON FUNCTION public.guard_car_changes() FROM PUBLIC;
REVOKE ALL ON FUNCTION public.guard_booking_changes() FROM PUBLIC;
REVOKE ALL ON FUNCTION public.guard_trip_changes() FROM PUBLIC;
REVOKE ALL ON FUNCTION public.guard_used_tariff_price() FROM PUBLIC;
REVOKE ALL ON FUNCTION public.guard_payment_changes() FROM PUBLIC;
REVOKE ALL ON FUNCTION public.check_booking_trip_link() FROM PUBLIC;
REVOKE ALL ON FUNCTION public.check_trip_payment_link() FROM PUBLIC;

ALTER DEFAULT PRIVILEGES FOR ROLE carsharing_owner IN SCHEMA public
    REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;
