-- Развитие уже заполненной схемы: старые столбцы и записи сохраняются.
ALTER TABLE public.cars ADD COLUMN maintenance_note text;
ALTER TABLE public.cars ADD CONSTRAINT cars_maintenance_note_length
    CHECK (maintenance_note IS NULL OR char_length(maintenance_note)<=2000);
CREATE TABLE public.data_load_runs (
    profile text PRIMARY KEY,
    seed bigint NOT NULL,
    completed_trips integer NOT NULL,
    loaded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
GRANT SELECT ON public.data_load_runs TO carsharing_runtime;
