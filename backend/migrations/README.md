# Database migrations

The numbered SQL files are ordered migrations. Apply each file once, in numeric
order. `001_enable_postgis.sql` enables PostGIS; `002_application_schema.sql`
creates the application tables and indexes. The schema migration intentionally
does not use `IF NOT EXISTS`, so accidental reapplication fails instead of
silently hiding a partially applied migration.

Migration `006_user_accounts.sql` is embedded and applied by the backend startup
runner (it is not a PostgreSQL image initialization script). It adds the
separate account table used by registration/login, stores only bcrypt password
hashes, enforces unique normalized usernames/emails, and grants the runtime
role SELECT/INSERT. It does not rewrite existing application tables or records.

The Compose file mounts migrations 001–005 and fresh-database role/password
setup scripts into PostgreSQL's `/docker-entrypoint-initdb.d` directory. On an
empty data directory the scripts run once, in this order: PostGIS, application
schema, restricted runtime role and base grants, the `alert_rules.status`
column-only UPDATE grant, authentication sessions, password setup and enabling
the role's login, then the `vehicles.status` column-only UPDATE grant. The
runtime role receives `CREATE` on `public` so the backend can create the
migration ledger and apply future schema changes.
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
initialization. On every backend startup, the Go migration runner executes
before schema-dependent checks and before the HTTP listener opens. It creates
`public.schema_migrations`, records filenames and SHA-256 checksums, and
applies pending files under a transaction-scoped advisory lock in one
transaction. Concurrent backend instances serialize on that lock. A failure
rolls back the transaction, logs the migration filename and database error,
and prevents the server from starting. Modified SQL for an already-recorded
migration is rejected; create a new numbered migration instead.

Existing databases created before the ledger existed are adopted only when
their schema proves the migration is complete: migration 001 checks PostGIS;
002 requires all seven application tables and all twelve named indexes; 003
and 005 check their column-level grants; 004 checks the auth-session table,
index, and both functions. Migration 006 is additive and is applied when no
account-table migration record exists. Incomplete schemas are not marked
applied. The runner attempts the migration and fails closed if existing objects
conflict; it never resets application tables or data.

All current migrations are transaction-safe. Migration 004 has explicit
`BEGIN`/`COMMIT` for the PostgreSQL image's initialization path; the Go runner
strips only those outer lines and executes its statements in the shared
transaction. PostGIS must be installed/available and the `DATABASE_URL` role
must have permission to enable it if it is missing. Otherwise startup fails
with the migration name and the database error.

`DATABASE_URL` must identify a migration-capable role. At minimum it needs
`USAGE` and `CREATE` on `public`, the application table/function privileges
listed below, and the ownership or grant option required to apply missing
column-level status grants. The Compose role/password setup grants `CREATE`
on `public`; it also re-applies that grant for existing Compose volumes before
the backend starts. A hosted database administrator must provision equivalent
privileges before deployment. Do not grant superuser to the runtime role.
The Compose `app-password-sync` service synchronizes the `mapup_app` password
from `POSTGRES_APP_PASSWORD` on each startup and requires
`POSTGRES_PASSWORD` to remain valid for the existing administrative account.
Do not remove the volume to resolve an application credential mismatch.

To inspect an existing database, use the read-only schema checks below. For
manual changes or new schema releases, back up the database first and apply
reviewed migrations; see the guarded backup/restore and verification
instructions in the repository [SETUP.md](../../SETUP.md).

The startup runner uses the existing `DATABASE_URL`; ensure that role has the
migration privileges described above in each deployment environment. The full
Render-to-Neon backup/restore procedure is in [SETUP.md](../../SETUP.md).
Restore does not replace automatic migration tracking: on first startup the
runner adopts complete restored migration signatures and applies only missing
schema.

The Neon restore uses `pg_restore --no-acl`, so source ACLs are intentionally
not copied. Recreate the runtime grants with
`docker/init/002z_create_app_role.sql` and migrations 003–006 as applicable.
For the current schema, `mapup_app` needs SELECT/INSERT on geofences, vehicles,
vehicle locations, alert rules, violations, and auth sessions; SELECT/INSERT/
UPDATE on vehicle geofence states and alerts; UPDATE on the `status` columns
of vehicles and alert rules; SELECT/INSERT on user accounts; and EXECUTE on
the auth-session functions. The current migrations define no sequences (IDs
are text values generated with `gen_random_uuid()`), so no sequence grant is
expected. Review any extra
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
