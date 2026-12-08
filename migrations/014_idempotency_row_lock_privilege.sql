-- PostgreSQL требует UPDATE для SELECT ... FOR UPDATE даже без изменения строк.
GRANT UPDATE ON public.idempotency_records TO carsharing_runtime;
