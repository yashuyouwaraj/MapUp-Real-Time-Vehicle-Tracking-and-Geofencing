\getenv database_name POSTGRES_DB

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM pg_roles
        WHERE rolname = 'mapup_app'
          AND rolsuper
    ) THEN
        RAISE EXCEPTION
            'mapup_app cannot be the PostgreSQL bootstrap administrator; set POSTGRES_ADMIN_USER to mapup or another administrator role';
    END IF;
END
$$;

SELECT 'CREATE ROLE mapup_app NOLOGIN NOINHERIT NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS'
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mapup_app')
\gexec

ALTER ROLE mapup_app
    NOLOGIN
    NOINHERIT
    NOSUPERUSER
    NOCREATEDB
    NOCREATEROLE
    NOREPLICATION
    NOBYPASSRLS;

GRANT CONNECT ON DATABASE :"database_name" TO mapup_app;
GRANT USAGE ON SCHEMA public TO mapup_app;
GRANT SELECT, INSERT ON TABLE
    public.geofences,
    public.vehicles,
    public.vehicle_locations,
    public.alert_rules,
    public.violations
TO mapup_app;
GRANT SELECT, INSERT, UPDATE ON TABLE
    public.vehicle_geofence_states,
    public.alerts
TO mapup_app;
