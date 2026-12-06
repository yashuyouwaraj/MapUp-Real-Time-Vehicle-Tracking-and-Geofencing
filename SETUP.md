# MapUp — Local Development Setup

This guide is for running MapUp on a developer machine. The hosted application is already deployed; this document does not contain production credentials or instructions for changing the live environment.

- Live frontend: https://mapup-kappa.vercel.app/
- Live backend: https://mapup-backend-nr59.onrender.com

## 1. Prerequisites

- Git
- Go version compatible with `backend/go.mod`
- Node.js and npm compatible with `frontend/package.json`
- Docker Desktop with Docker Compose, **or** a local PostgreSQL instance with PostGIS
- PowerShell on Windows (the included launcher scripts are PowerShell scripts)

## 2. Clone the repository

```powershell
git clone https://github.com/yashuyouwaraj/Geofencing-Real-time-Alert-System.git
Set-Location .\Geofencing-Real-time-Alert-System
```

## 3. Configure local environment

Create a local environment file only when one does not already exist:

```powershell
if (-not (Test-Path .env)) { Copy-Item .env.example .env }
```

Edit `.env` and replace all placeholder values with unique local-only credentials. In particular, configure:

- A local PostgreSQL administrator password.
- A distinct application database password.
- A local database URL for direct backend runs and the Compose database URL for container runs.
- `AUTH_USERNAME` and a strong local `AUTH_PASSWORD`.
- A randomly generated `AUTH_SECRET` of at least 32 bytes.
- `AUTH_COOKIE_SECURE=false` for local HTTP.

Generate random local secrets in PowerShell, for example:

```powershell
python -c "import secrets; print(secrets.token_urlsafe(32))"
```

Use the output locally; do not paste secrets into source files, chat, screenshots, or Git commits. The values in `.env.example` are placeholders, not working credentials. Never copy production credentials into a local `.env`.

## 4. Start with Docker Compose (recommended)

From the repository root:

```powershell
docker compose up -d --build
docker compose ps
```

The Compose stack starts PostgreSQL/PostGIS, the Go API, and the frontend served by Nginx. The usual local frontend address is http://127.0.0.1:8081. The database is persisted in a named Docker volume.

Inspect logs if a service does not become healthy:

```powershell
docker compose logs --tail=100 postgres backend frontend
```

Stop the services without deleting the database volume:

```powershell
docker compose down
```

> **Data safety:** Do not run `docker compose down -v`, `docker volume rm`, or Docker prune commands on a volume containing data you need. Compose initialization scripts run on a genuinely fresh database volume; they are not a substitute for applying reviewed migrations to an existing database.

## 5. Run backend and frontend directly

The backend launcher starts the Compose PostgreSQL/PostGIS and application-password synchronization services, then starts the Go API. The API applies and verifies its ordered migrations under an advisory lock before running schema-dependent checks or opening the HTTP listener. Docker Desktop must be running, and the root `.env` must be configured.

Terminal 1 — backend:

```powershell
.\backend\start-backend.ps1
```

The database uses a named Docker volume and is preserved when the backend stops. On a fresh volume, the Compose initialization scripts create the schema and permissions; the backend records the completed migrations on first start. On an existing volume, the backend safely adopts complete legacy migrations and applies missing ones transactionally without resetting application tables or data. See [Backend startup migrations](#9-backend-startup-migrations) for required database-role permissions and backup guidance.

Terminal 2 — frontend:

```powershell
.\frontend\start-frontend.ps1
```

Typical local addresses:

- Frontend: http://127.0.0.1:5173
- Backend: http://127.0.0.1:8080
- Liveness: http://127.0.0.1:8080/health
- Readiness: http://127.0.0.1:8080/ready

Sign in with the local operator credentials configured in `.env`, or create a user account from the sign-in page. User accounts and the environment-configured operator use the same session and application access. There is no default local password.

## 6. Run tests and quality checks

Backend:

```powershell
Set-Location .\backend
go test ./...
go vet ./...
go build ./...
```

Frontend:

```powershell
Set-Location ..\frontend
npm ci
npm test -- --run
npm run lint
npm run build
```

The frontend lint script uses Oxlint. Run the commands from the relevant project directory.

## 7. API and geofencing reminders

- Geofence API coordinates are `[latitude, longitude]`; PostGIS uses longitude as X and latitude as Y.
- A geofence polygon is closed: its final coordinate pair matches its first pair.
- A point on a geofence boundary is considered inside.
- The first location report establishes the vehicle's baseline membership and does not trigger entry/exit.
- A subsequent outside-to-inside transition is an entry; inside-to-outside is an exit.
- `GET /alerts` lists configured alert rules.
- `GET /alerts/history` lists generated alert events.
- `GET /violations/history` lists historical geofence transitions.
- `/ws/alerts` delivers matching live alert events to authenticated clients.

### User registration

The public `POST /auth/register` endpoint accepts `username`, `email`,
`password`, and `confirm_password`. Usernames are trimmed and lowercased
(3–32 letters, numbers, dots, underscores, or hyphens); emails are trimmed and
lowercased; and passwords must match and be 12–72 bytes. Email and username
uniqueness is enforced by PostgreSQL. Passwords are stored only as bcrypt
hashes. Duplicate username/email responses use the same generic message.
Registration is limited to five attempts per observed client address per hour,
per backend instance. When the trusted Vercel proxy secret is configured, the
limiter uses the rightmost forwarded address only on requests carrying that
secret, so an untrusted leading address cannot change the limit key.

After registration, users can sign in through the existing `POST /auth/login`
endpoint. Registration does not automatically sign users in. User accounts
currently have the same application permissions as the configured operator;
there is no separate role or email-verification workflow. The existing
`AUTH_USERNAME` / `AUTH_PASSWORD` login remains available and its credentials
stay in backend environment settings, never in the frontend.

## 8. Safe local testing

Use a dedicated local or disposable test database. Never run seed/demo utilities or integration tests against the hosted production database. PostGIS integration tests may create and clean up fixture rows; configure their test database variables only for a disposable database.

For a repeatable local movement demonstration, create a test geofence and vehicle in the local app, configure an alert rule, report an initial location outside the polygon, then report a location inside and finally outside. This demonstrates baseline initialization, entry, and exit.

## 9. Backend startup migrations

Before any schema-dependent checks or opening the HTTP listener, the backend applies the embedded numbered SQL migrations in order. Applied filenames and SHA-256 checksums are recorded in `public.schema_migrations`. The runner holds a transaction-scoped PostgreSQL advisory lock while applying and recording migrations in one transaction. Concurrent instances wait for the lock; failed migrations roll back and stop startup. The failure log includes the migration filename and database error, never the connection URL.

Existing databases without a migration ledger are adopted only when the schema proves a migration is already complete: PostGIS for 001; all seven application tables plus all twelve expected indexes for 002; the status grant for 003/005; and the auth-session table, index, and functions for 004. Migration 006 adds a separate user-account table with unique normalized username/email constraints; the runner applies it to existing databases without modifying existing fleet, geofence, membership, violation, alert, or session data. Missing migrations run normally. Partial or inconsistent schema is not treated as applied: the migration attempt fails and the transaction rolls back for inspection. No application tables or data are reset or recreated.

All current migrations can run in a PostgreSQL transaction. Migration 004 has explicit `BEGIN`/`COMMIT` for the PostgreSQL image's initialization-script path; the startup runner removes only those outer wrapper lines and executes its statements in the shared migration transaction. The PostGIS extension itself must be available and enabled by a role permitted to install it; if the configured role cannot install it, startup fails explicitly and a database administrator must provision PostGIS.

The role in `DATABASE_URL` must be able to create objects in the `public` schema (including `schema_migrations`, `auth_sessions`, and `user_accounts`) and must have the application table/function privileges. Migration 006 grants `mapup_app` SELECT/INSERT on `user_accounts`; the migration runner verifies those privileges for its connected role. The status migrations also need to apply their narrow column grants when those grants are missing, so the migration connection must have the appropriate ownership or grant option. The Compose role setup grants `CREATE` on `public` to `mapup_app`; for an existing hosted database, a database administrator must ensure equivalent privileges before deploying. The app-password synchronization service applies the schema `CREATE` grant on existing Compose volumes as well. Do not solve a permission error by using a superuser as the application role.

For a hosted database that uses `mapup_app`, a database administrator can grant the required schema access with:

```sql
GRANT USAGE, CREATE ON SCHEMA public TO mapup_app;
```

Apply this only after confirming `mapup_app` is the configured runtime role. The role must already hold the listed table/function grants and sufficient privilege to apply the two conditional status grants.

Take and verify a database backup before deploying a schema change. The repository-specific `pg_dump` and verification commands are in the Render-to-Neon runbook below; for a non-Neon deployment, use the same custom-format backup approach with its protected database URL environment variable. Review migration SQL and ensure the production database has a recoverable backup before rollout.

## 10. Render PostgreSQL to Neon PostgreSQL

This runbook does not connect to either database or change production configuration. Run it only after confirming the Neon target database is new and empty (or use a new Neon branch/database). Do not restore over a database containing data you need: the commands intentionally omit `--clean` and `--create`. If a restore fails partway, stop and inspect the target; do not rerun or drop/replace it without confirming what it contains. The backend startup migration runner will track/adopt the restored schema and apply genuinely missing migrations before serving.

### Required write freeze

Schedule a maintenance window and stop **all** writers to the Render database before starting `pg_dump`—including the backend, scheduled jobs, admin tools, and any other clients. Keep the source write-frozen through restore, verification, and the separately approved cutover. `pg_dump` gives a consistent snapshot, but it does not include commits made after its snapshot; allowing writes after the dump and then switching traffic would silently omit those writes from Neon. If writes cannot be paused for this interval, stop here and design a separately reviewed replication/CDC migration with a final catch-up and consistency check. A one-time dump alone is not a zero-downtime migration.

The backend already reads its runtime connection from `DATABASE_URL`; no provider-specific code change is needed. It maintains a bounded `pgxpool` and uses transaction-scoped advisory locks. Use Neon’s **pooled** connection URL for the application’s `DATABASE_URL`. Use the **direct** Neon URL for `pg_dump`, `pg_restore`, and migration SQL. Keep both database URLs in local environment variables or a secret manager, never in source, documentation, command output, or commits. The commands below assume these variables are already set in the current PowerShell process:

- `RENDER_DATABASE_URL`: Render source URL.
- `NEON_DIRECT_DATABASE_URL`: Neon direct endpoint URL.

The PostgreSQL client tools (`pg_dump`, `pg_restore`, and `psql`) must be installed. Prefer client tools matching the source PostgreSQL major version. Neon currently documents support for PostgreSQL 14–17; check the actual source and target versions before continuing, and stop if the source version is not supported by the Neon target. The local Compose image’s PostgreSQL version does not prove which version Render is running.

### Preflight and backup

Check the source and target connection/version without printing the URLs:

```powershell
if ([string]::IsNullOrWhiteSpace($env:RENDER_DATABASE_URL)) { throw 'Set RENDER_DATABASE_URL in this PowerShell process.' }
if ([string]::IsNullOrWhiteSpace($env:NEON_DIRECT_DATABASE_URL)) { throw 'Set NEON_DIRECT_DATABASE_URL in this PowerShell process.' }

psql -X -v ON_ERROR_STOP=1 --dbname="$env:RENDER_DATABASE_URL" -c "SELECT current_database(), version();"
if ($LASTEXITCODE -ne 0) { throw 'Could not inspect the Render source database.' }
psql -X -v ON_ERROR_STOP=1 --dbname="$env:NEON_DIRECT_DATABASE_URL" -c "SELECT current_database(), version();"
if ($LASTEXITCODE -ne 0) { throw 'Could not inspect the Neon target database.' }
```

Confirm the Neon database is the intended empty target and PostGIS is available before restoring:

```powershell
psql -X -v ON_ERROR_STOP=1 --dbname="$env:NEON_DIRECT_DATABASE_URL" -c "SELECT name, default_version, installed_version FROM pg_available_extensions WHERE name = 'postgis';"
if ($LASTEXITCODE -ne 0) { throw 'Could not check PostGIS availability on Neon.' }
```

Neon documents PostGIS as an available extension enabled with `CREATE EXTENSION`; the source schema requires it. If the query returns no PostGIS row, stop rather than restoring. Save the custom-format backup outside the repository in a protected local location:

```powershell
$backupPath = Join-Path $env:USERPROFILE ("mapup-render-" + (Get-Date -Format 'yyyyMMdd-HHmmss') + ".dump")
pg_dump --format=custom --dbname="$env:RENDER_DATABASE_URL" --file="$backupPath"
if ($LASTEXITCODE -ne 0) { throw 'Render database backup failed.' }
pg_restore --list "$backupPath" | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'The backup archive could not be read.' }
```

Protect and retain the backup until migration verification is complete. It contains the database contents; do not put it in Git or a shared folder.

### Restore to an empty Neon database

Enable PostGIS on the target, then restore the complete archive using the direct endpoint. `--no-acl` means source grants are not restored; after the restore, the repository's role setup and permission migrations must grant `mapup_app` its runtime privileges. `--no-owner` makes the restore role own the restored objects; the command does not drop existing target objects.

```powershell
psql -X -v ON_ERROR_STOP=1 --dbname="$env:NEON_DIRECT_DATABASE_URL" -c "CREATE EXTENSION IF NOT EXISTS postgis;"
if ($LASTEXITCODE -ne 0) { throw 'Could not enable PostGIS on Neon.' }

pg_restore --exit-on-error --no-owner --no-acl --dbname="$env:NEON_DIRECT_DATABASE_URL" "$backupPath"
if ($LASTEXITCODE -ne 0) { throw 'Restore failed. Stop and inspect the target; do not rerun or clean it blindly.' }
```

This is a full database dump: it should contain the existing tables, indexes, data, and PostGIS extension metadata. Do not replay migrations `001_enable_postgis.sql` or `002_application_schema.sql` over a successful restore. On the first backend startup after restore, the runner creates the migration ledger and adopts migrations whose complete schema signatures exist; it applies an absent auth-session migration or permission grant only when needed. If schema inspection finds a partial signature, stop and resolve it before starting the backend.

- If an existing `mapup_app` role is present in the Neon project, stop and review it before running the local role setup script. Neon role-creation permissions vary by project; confirm the target owner can create the intended restricted application role before proceeding.

After confirming no conflicting `mapup_app` role exists, create the restricted role and base grants using the repository’s existing setup script. Set `POSTGRES_DB` to the actual Neon database name locally; this is used by the script and is not a credential. The role script also grants `CREATE` on `public`, which is required for startup migrations. Set a login password interactively with `psql`—do not put it in the command, URL, or documentation:

```powershell
$env:POSTGRES_DB = '<your Neon database name>'
Get-Content -Raw backend\docker\init\002z_create_app_role.sql |
  psql -X -v ON_ERROR_STOP=1 --dbname="$env:NEON_DIRECT_DATABASE_URL"
if ($LASTEXITCODE -ne 0) { throw 'Application role setup failed; inspect the Neon role and grants.' }

psql -X --dbname="$env:NEON_DIRECT_DATABASE_URL"
```

At the interactive `psql` prompt, enable login and set the password (psql prompts without placing the password in the command history):

```sql
ALTER ROLE mapup_app LOGIN;
\password mapup_app
\q
```

Then apply the column-level status grants:

```powershell
Get-Content -Raw backend\migrations\003_alert_rule_status_permission.sql |
  psql -X -v ON_ERROR_STOP=1 --dbname="$env:NEON_DIRECT_DATABASE_URL"
if ($LASTEXITCODE -ne 0) { throw 'Migration 003 grants failed.' }
Get-Content -Raw backend\migrations\005_vehicle_status_permission.sql |
  psql -X -v ON_ERROR_STOP=1 --dbname="$env:NEON_DIRECT_DATABASE_URL"
if ($LASTEXITCODE -ne 0) { throw 'Migration 005 grants failed.' }
```

If Neon does not permit the role setup as written, stop and adapt the role/grant plan to the project’s supported role model; do not run the application as a broadly privileged owner as a shortcut.

### Verify the migration

Run these read-only checks against both databases, changing only the connection variable in `--dbname`. Compare source and target counts for all application tables; `auth_sessions` contains expiring login sessions, so session rows may naturally expire over time.

The current application schema consists of `geofences`, `vehicles`, `vehicle_locations`, `vehicle_geofence_states`, `alert_rules`, `violations`, `alerts`, and `auth_sessions`. The role setup script grants SELECT/INSERT on the first five business tables and `auth_sessions`, SELECT/INSERT/UPDATE on `vehicle_geofence_states` and `alerts`, and EXECUTE on the two auth-session functions. Migrations 003 and 005 grant UPDATE on `alert_rules.status` and `vehicles.status`. These are the runtime grants required by the repository. The current schema defines no sequences: its IDs are text values generated with `gen_random_uuid()`, and no column is SERIAL or IDENTITY. The sequence check below should therefore return no rows. If the restored database contains additional application tables or sequences, stop and review their required privileges rather than assuming the current grants cover them.

Check extensions and PostGIS version:

```powershell
psql -X -v ON_ERROR_STOP=1 --dbname="$env:NEON_DIRECT_DATABASE_URL" -c "SELECT extname, extversion FROM pg_extension ORDER BY extname; SELECT PostGIS_Full_Version();"
```

Check expected application tables:

```powershell
psql -X -v ON_ERROR_STOP=1 --dbname="$env:NEON_DIRECT_DATABASE_URL" -c "SELECT table_name, to_regclass('public.' || quote_ident(table_name)) IS NOT NULL AS present FROM (VALUES ('geofences'), ('vehicles'), ('vehicle_locations'), ('vehicle_geofence_states'), ('alert_rules'), ('violations'), ('alerts'), ('auth_sessions')) AS expected(table_name) ORDER BY table_name;"
```

Compare row counts on source and target:

```powershell
psql -X -v ON_ERROR_STOP=1 --dbname="$env:NEON_DIRECT_DATABASE_URL" -c "SELECT 'geofences' AS table_name, count(*) AS rows FROM public.geofences UNION ALL SELECT 'vehicles', count(*) FROM public.vehicles UNION ALL SELECT 'vehicle_locations', count(*) FROM public.vehicle_locations UNION ALL SELECT 'vehicle_geofence_states', count(*) FROM public.vehicle_geofence_states UNION ALL SELECT 'alert_rules', count(*) FROM public.alert_rules UNION ALL SELECT 'violations', count(*) FROM public.violations UNION ALL SELECT 'alerts', count(*) FROM public.alerts UNION ALL SELECT 'auth_sessions', count(*) FROM public.auth_sessions ORDER BY table_name;"
```

Check index definitions (including the GiST geofence index), geofence geometry type/SRID and validity, and persisted membership state:

```powershell
psql -X -v ON_ERROR_STOP=1 --dbname="$env:NEON_DIRECT_DATABASE_URL" -c "SELECT tablename, indexname, indexdef FROM pg_indexes WHERE schemaname = 'public' ORDER BY tablename, indexname; SELECT column_name, format_type(atttypid, atttypmod) AS data_type FROM pg_attribute WHERE attrelid = 'public.geofences'::regclass AND attname = 'polygon' AND NOT attisdropped; SELECT count(*) AS invalid_or_wrong_srid_geofences FROM public.geofences WHERE ST_SRID(polygon) <> 4326 OR GeometryType(polygon) <> 'POLYGON' OR NOT ST_IsValid(polygon) OR ST_IsEmpty(polygon); SELECT is_inside, count(*) AS membership_rows FROM public.vehicle_geofence_states GROUP BY is_inside ORDER BY is_inside;"
```

Inventory all restored public tables. PostGIS may own extension tables such as `spatial_ref_sys`; those are not application tables and do not need `mapup_app` grants. Any additional non-extension application table beyond the expected list above needs an explicit privilege review:

```powershell
psql -X -v ON_ERROR_STOP=1 --dbname="$env:NEON_DIRECT_DATABASE_URL" -c "SELECT schemaname, tablename FROM pg_tables WHERE schemaname = 'public' ORDER BY tablename;"
```

As the administrator, verify the `mapup_app` table and column/function privileges. The first query should return no rows; the second should report `t` for each check:

```powershell
psql -X -v ON_ERROR_STOP=1 --dbname="$env:NEON_DIRECT_DATABASE_URL" -c "WITH required(table_name, privilege) AS (VALUES ('geofences', 'SELECT'), ('geofences', 'INSERT'), ('vehicles', 'SELECT'), ('vehicles', 'INSERT'), ('vehicle_locations', 'SELECT'), ('vehicle_locations', 'INSERT'), ('vehicle_geofence_states', 'SELECT'), ('vehicle_geofence_states', 'INSERT'), ('vehicle_geofence_states', 'UPDATE'), ('alert_rules', 'SELECT'), ('alert_rules', 'INSERT'), ('violations', 'SELECT'), ('violations', 'INSERT'), ('alerts', 'SELECT'), ('alerts', 'INSERT'), ('alerts', 'UPDATE'), ('auth_sessions', 'SELECT'), ('auth_sessions', 'INSERT')) SELECT table_name, privilege FROM required WHERE NOT has_table_privilege('mapup_app', 'public.' || quote_ident(table_name), privilege) ORDER BY table_name, privilege; SELECT has_database_privilege('mapup_app', current_database(), 'CONNECT') AS database_connect, has_schema_privilege('mapup_app', 'public', 'USAGE') AS public_schema_usage, has_column_privilege('mapup_app', 'public.alert_rules', 'status', 'UPDATE') AS alert_rule_status_update, has_column_privilege('mapup_app', 'public.vehicles', 'status', 'UPDATE') AS vehicle_status_update, has_function_privilege('mapup_app', 'public.revoke_auth_session(bytea)', 'EXECUTE') AS revoke_session_execute, has_function_privilege('mapup_app', 'public.cleanup_expired_auth_sessions()', 'EXECUTE') AS cleanup_sessions_execute;"
```

Inspect restored public-schema sequences and the runtime role's privileges. With the current repository schema, this query should return no rows. If it returns sequences, determine which application columns depend on them, then grant only the needed sequence privileges to `mapup_app` and rerun the check:

```powershell
psql -X -v ON_ERROR_STOP=1 --dbname="$env:NEON_DIRECT_DATABASE_URL" -c "SELECT n.nspname AS schema_name, c.relname AS sequence_name, has_sequence_privilege('mapup_app', c.oid, 'USAGE') AS has_usage, has_sequence_privilege('mapup_app', c.oid, 'SELECT') AS has_select FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE c.relkind = 'S' AND n.nspname = 'public' ORDER BY c.relname;"
```

Also compare `violations` and `alerts` row counts between source and target. Do not switch production traffic as part of this restore. After a separately approved application configuration change, set the application’s `DATABASE_URL` to Neon’s pooled URL in the deployment secret settings; keep the direct URL for maintenance and migrations. Retain the Render source unchanged until the target is validated and a cutover is explicitly approved.
If existing login sessions should remain valid, keep the current `AUTH_SECRET` unchanged during the database migration; changing it invalidates signed sessions even if `auth_sessions` rows were restored.

See [backend/migrations/README.md](./backend/migrations/README.md) for the migration ordering and schema notes. Neon references: [PostGIS extension](https://neon.com/docs/extensions/postgis), [connection pooling](https://neon.com/docs/connect/connection-pooling), and [pg_dump/pg_restore](https://neon.com/docs/import/migrate-from-postgres).

## Troubleshooting

### Database readiness fails

- Confirm PostgreSQL is running and PostGIS is installed.
- Check that the local database URL, database name, port, username, and password match the local database.
- For Compose, inspect `docker compose ps` and `docker compose logs postgres backend`.
- Do not delete a database volume as a first troubleshooting step.

### Frontend cannot reach the API

- Confirm the backend is healthy at `/health` and ready at `/ready`.
- Check the frontend's Vite proxy or Nginx proxy configuration.
- For local direct development, verify the backend is listening on port 8080.

### Authentication does not work

- Check the local `AUTH_USERNAME`, `AUTH_PASSWORD`, and `AUTH_SECRET` values.
- Ensure `AUTH_COOKIE_SECURE=false` for local HTTP.
- Do not share or commit session cookies or credential values.

---

For deployed application links and project architecture, see the [README](./README.md).
