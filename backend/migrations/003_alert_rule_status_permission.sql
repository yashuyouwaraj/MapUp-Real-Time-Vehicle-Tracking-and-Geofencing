DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mapup_app') THEN
        EXECUTE 'GRANT UPDATE (status) ON TABLE public.alert_rules TO mapup_app';
    END IF;
END
$$;
