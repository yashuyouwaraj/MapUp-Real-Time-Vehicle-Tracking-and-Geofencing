# Database migrations

The numbered SQL files are ordered migrations. Apply each file once, in numeric
order. `001_enable_postgis.sql` enables PostGIS; `002_application_schema.sql`
creates the application tables and indexes. The schema migration intentionally
does not use `IF NOT EXISTS`, so accidental reapplication fails instead of
silently hiding a partially applied migration.

For local development, create or update the ignored root `.env` with separate
administrative and runtime credentials, then run `docker compose up -d postgres`
from the repository root. The database is published on `127.0.0.1:5433`.
`POSTGRES_USER=mapup` is the Compose/migration administrator; the backend
`DATABASE_URL` should use the restricted `mapup_app` role after it is provisioned.
See the repository [SETUP.md](../../SETUP.md) for role creation, grants, password
configuration, and backend startup.
The Compose health check verifies that the configured database role can run a
query; a healthy server socket alone does not confirm that the configured
credentials match an existing database volume. Changing `POSTGRES_USER` or
`POSTGRES_PASSWORD` does not update the administrator credentials in an already
initialized volume. Keep those settings consistent for administrative Compose
operations; configure the backend `DATABASE_URL` separately for `mapup_app`.
Do not remove the volume to resolve a credential mismatch.

The Compose file mounts both migrations into PostgreSQL's
`/docker-entrypoint-initdb.d` directory. The official image runs these scripts
only when initializing an empty data directory. Starting Compose against an
existing volume will not apply a newly added migration and does not reset or
modify that volume. To update an existing database, apply unapplied numbered
files manually, for example:

```powershell
Get-Content -Raw backend\migrations\002_application_schema.sql |
  docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U mapup -d geofencing
```

Use the administrative role for migrations, not the application runtime role.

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
