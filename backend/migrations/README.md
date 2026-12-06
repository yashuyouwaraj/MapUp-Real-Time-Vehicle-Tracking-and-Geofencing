# Database migrations

The numbered SQL files are ordered migrations. Apply each file once, in numeric
order. `001_enable_postgis.sql` enables PostGIS; `002_application_schema.sql`
creates the application tables and indexes. The schema migration intentionally
does not use `IF NOT EXISTS`, so accidental reapplication fails instead of
silently hiding a partially applied migration.

The Compose file mounts migrations 001–005 and fresh-database role/password
setup scripts into PostgreSQL's `/docker-entrypoint-initdb.d` directory. On an
empty data directory the scripts run once, in this order: PostGIS, application
schema, restricted runtime role and base grants, the `alert_rules.status`
column-only UPDATE grant, authentication sessions, password setup and enabling
the role's login, then the `vehicles.status` column-only UPDATE grant.
`POSTGRES_ADMIN_USER=mapup` is the recommended initialization/admin setting
and must not be `mapup_app`. Compose passes it to the image as `POSTGRES_USER`;
any legacy host `.env` setting named `POSTGRES_USER` is ignored. The backend
connects only as the restricted `mapup_app` role. Both example database URLs
interpolate `POSTGRES_APP_PASSWORD` as the runtime password. The password is
supplied to psql's `\password` command via stdin; psql sends a SCRAM verifier
rather than the cleartext password in SQL. The password is not a psql
command-line argument.
See the repository [SETUP.md](../../SETUP.md) for a clean-clone procedure and
existing-volume guidance.

The official image runs these scripts only when initializing an empty data
directory. Starting Compose against an existing volume does not rerun
initialization. The backend launcher checks for `public.auth_sessions` and
applies migration 004 through the Compose administrator connection when it is
missing. The Compose `vehicle-status-migration` service checks the `mapup_app`
column-level UPDATE permission on `vehicles.status` and applies migration 005
through the administrator connection if needed. It runs before the backend
starts in both Compose and backend-launcher workflows. Other unapplied
migrations on existing volumes must still be reviewed and applied manually.
The Compose `app-password-sync` service
does synchronize the `mapup_app` password from `POSTGRES_APP_PASSWORD` on
every startup, before the backend starts; it requires `POSTGRES_PASSWORD` to
remain valid for the existing administrative account. Do not remove the volume
to resolve an application credential mismatch. To update an existing database
schema, inspect which numbered migrations have already run and apply only
unapplied files administratively, for example:

```powershell
Get-Content -Raw backend\migrations\002_application_schema.sql |
  docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U mapup -d geofencing
```

Use the administrative role for migrations, not the application runtime role.
There is no migration-version table; determine applied migrations from the
objects and grants they create. The backend launcher’s automatic checks are
specific to the local Compose database and are not a production migration
runner. For the Render-to-Neon backup, restore, PostGIS, and verification
procedure, follow the guarded runbook in the repository [SETUP.md](../../SETUP.md).
The full database dump should carry the existing schema and data; do not
reapply non-idempotent schema migrations over restored objects.

The Neon restore uses `pg_restore --no-acl`, so source ACLs are intentionally
not copied. Recreate the runtime grants with
`docker/init/002z_create_app_role.sql` and migrations 003–005 as applicable.
For the current schema, `mapup_app` needs SELECT/INSERT on geofences, vehicles,
vehicle locations, alert rules, violations, and auth sessions; SELECT/INSERT/
UPDATE on vehicle geofence states and alerts; UPDATE on the `status` columns
of vehicles and alert rules; and EXECUTE on the auth-session functions. The
current migrations define no sequences (IDs are text values using
`gen_random_uuid()`), so no sequence grant is expected. Review any extra
restored tables or sequences rather than granting privileges broadly.

## Coordinate convention

The API accepts coordinate pairs as `[latitude, longitude]`. PostGIS geometry
coordinates use X/Y order, which for SRID 4326 is longitude/latitude. Convert
each API pair to `ST_MakePoint(longitude, latitude)` before building a polygon.
For example, API point `[37.7749, -122.4194]` becomes
`ST_MakePoint(-122.4194, 37.7749)`. The schema stores the resulting polygon as
`geometry(Polygon, 4326)` and does not perform API coordinate conversion itself.

## Schema verification

With an initialized test database, run the schema checks using `psql`:

```powershell
Get-Content -Raw backend\tests\schema_test.sql |
  docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U mapup -d geofencing
```

The script runs in a transaction and rolls back its sample data.
