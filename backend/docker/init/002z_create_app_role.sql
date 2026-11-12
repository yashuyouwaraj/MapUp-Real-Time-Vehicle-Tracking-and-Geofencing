\getenv database_name POSTGRES_DB

CREATE ROLE mapup_app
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
