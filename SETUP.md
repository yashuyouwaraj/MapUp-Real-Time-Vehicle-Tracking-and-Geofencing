# MapUp local setup and readiness

## Requirements

- Docker Desktop with Docker Compose.
- Go 1.25 or newer.
- Node.js compatible with the installed Vite 8 toolchain and npm.
- PowerShell on Windows.

The Compose stack includes PostgreSQL/PostGIS, the Go API, and an Nginx-served
React production build. It exposes the frontend only on `127.0.0.1:8081` by
default; the API has no published host port.

## Database and runtime role

The root `.env` is local-only and ignored by Git. Do not overwrite an existing
`.env`. For a new environment, copy `.env.example` and set distinct strong
values for the administrative `POSTGRES_PASSWORD` and runtime password in
`DATABASE_URL`. Compose initializes `POSTGRES_USER` only for a new database
volume; changing those variables does not change credentials in an existing
volume.

Start the database and wait for its health check:

```powershell
docker compose up -d postgres
docker compose ps
```

Apply migrations administratively. For an existing installation, inspect
which numbered migrations have already run before applying any migration.
Do not delete or recreate the database volume to fix a connection problem.

Create the runtime login using the administrative connection. The statements
are repeatable for this role; inspect an existing role and ownership before
reconciling it:

```powershell
docker compose exec postgres psql -X -v ON_ERROR_STOP=1 -U mapup -d geofencing
```

At the `psql` prompt, run:

```sql
BEGIN;
DO $role$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mapup_app') THEN
        CREATE ROLE mapup_app NOLOGIN;
    END IF;
END
$role$;
ALTER ROLE mapup_app LOGIN NOINHERIT NOSUPERUSER NOCREATEDB NOCREATEROLE
    NOREPLICATION NOBYPASSRLS;
GRANT CONNECT ON DATABASE geofencing TO mapup_app;
GRANT USAGE ON SCHEMA public TO mapup_app;
GRANT SELECT, INSERT ON TABLE
    public.geofences,
    public.vehicles,
    public.vehicle_locations,
    public.alert_rules,
    public.violations
TO mapup_app;
GRANT UPDATE (status) ON TABLE public.alert_rules TO mapup_app;
GRANT SELECT, INSERT, UPDATE ON TABLE
    public.vehicle_geofence_states,
    public.alerts
TO mapup_app;
COMMIT;
\password mapup_app
```

Enter the new password twice at the secure `psql` prompt. Do not put it in SQL
files, shell history, terminal output, or source control. Update only the
`DATABASE_URL` setting in the ignored root `.env`, URL-encoding the password.
Leave `POSTGRES_USER=mapup` and the Compose initialization credentials as the
administrative account.

The runtime role must not own the database, schema, tables, or run migrations.
It has no schema `CREATE`, table `DELETE`/`TRUNCATE`, `UPDATE` on `vehicles`,
or sequence grants. There are currently no application sequences. Keep
migration privileges administrative and add explicit runtime grants for any
new table in the migration/provisioning instructions. Avoid broad default
privileges unless their owner and scope are deliberately reviewed.

## Authentication and environment configuration

The backend requires these environment variables at startup:

| Variable | Purpose |
| --- | --- |
| `DATABASE_URL` | Restricted `mapup_app` connection for direct local backend runs |
| `DATABASE_URL_DOCKER` | Same restricted account, using Compose host `postgres:5432` |
| `AUTH_USERNAME` | Single assessment operator login name |
| `AUTH_PASSWORD` | Operator password |
| `AUTH_SECRET` | Random session-signing secret, at least 32 bytes |
| `AUTH_COOKIE_SECURE` | `false` for local HTTP; `true` behind HTTPS |
| `GIN_MODE` | `debug` locally; `release` in the Compose application container |
| `SERVER_PORT` | Go API listen port; defaults to `8080` |
| `DATABASE_CONNECT_TIMEOUT` | Database connection timeout; defaults to `5s` |
| `REQUEST_TIMEOUT` | REST handler timeout; defaults to `15s` |
| `LOCATION_RATE_LIMIT_MAX` | Maximum location updates per window; defaults to `120` |
| `LOCATION_RATE_LIMIT_WINDOW` | Per-process location update window; defaults to `1m` |
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` | Existing Compose database initialization/admin settings |
| `FRONTEND_PORT` | Loopback port for the Compose frontend; defaults to `8081` |

Use the ignored root `.env` for Compose configuration. Preserve its existing
database values and add the authentication values; do not overwrite or commit
it. Generate a unique `AUTH_SECRET` locally, for example:

```powershell
python -c "import secrets; print(secrets.token_urlsafe(48))"
```

Keep the generated value private and set it only in the environment or ignored
local configuration. Set a distinct strong `AUTH_PASSWORD`; the example
values in `.env.example` are placeholders. If the database password contains
URL-reserved characters, percent-encode it in each database URL. `DATABASE_URL`
uses `127.0.0.1:5433` for direct runs; `DATABASE_URL_DOCKER` uses
`postgres:5432` for the Compose backend.

Authentication uses one configured username/password and an eight-hour HMAC
signed session cookie. Login credentials are not stored in browser storage.
The cookie is `HttpOnly`, `SameSite=Strict`, and `Secure` is controlled by
`AUTH_COOKIE_SECURE`. Health and readiness remain public; every business REST
route and `/ws/alerts` requires the session. Use HTTPS and set
`AUTH_COOKIE_SECURE=true` in hosted deployments. Do not expose an HTTP
deployment publicly.

The cookie is a custom HMAC-SHA256 expiry token, not a JWT. Logout clears the
browser cookie but does not revoke a copied token; it remains valid until
expiry. Existing WebSocket connections are checked at handshake only and can
remain connected after logout or expiry. Login has no dedicated rate limit,
and the configured operator password is not stored as a bcrypt/Argon2 hash.
Unsafe requests reject mismatched Origin/Referer metadata when browsers send
it; requests without browser-origin metadata are allowed for command-line API
clients. These single-operator assessment limitations must be addressed
before public deployment.

## Run locally with Go and Vite

Prerequisites:

- Windows PowerShell.
- Node.js and npm supported by the Vite 8 toolchain (Node.js 20.19+ or
  22.12+; npm is included with Node.js).
- Go 1.25 or newer.
- A ready local PostgreSQL/PostGIS database. The root `.env` must contain the
  direct-host `DATABASE_URL` and backend authentication settings. The backend
  launcher does not start, restart, or modify PostgreSQL.

From the repository root, open two PowerShell terminals and run one command
in each:

```powershell
.\backend\start-backend.ps1
```

```powershell
.\frontend\start-frontend.ps1
```

Both scripts resolve project files from their own locations, so they can also
be invoked by full path while PowerShell is in another working directory.

The backend launcher reads the required runtime settings from the existing
root `.env` into its process environment without displaying their values. It
downloads Go modules, verifies their integrity, performs a read-only database
readiness check, and runs the existing Go server entry point bound to
`127.0.0.1`. It uses `SERVER_PORT` from `.env` or the application's default
`8080`. The Docker backend keeps its existing all-interface container binding
so Compose networking continues to work.

The frontend launcher prints the Node.js and npm versions. It checks the
installed dependency tree against `package.json` and `package-lock.json`; it
runs `npm ci` in `frontend` only when dependencies are absent or inconsistent.
It then runs the existing Vite development script without silently selecting
a different port, bound to `127.0.0.1`. Vite startup output, warnings, and
runtime/build errors remain visible in the terminal.

- Frontend: `http://127.0.0.1:5173`
- Backend: `http://127.0.0.1:8080` (or the configured `SERVER_PORT`)
- Backend liveness: `http://127.0.0.1:8080/health`
- Backend readiness: `http://127.0.0.1:8080/ready`

Replace `8080` in the health and readiness URLs if `SERVER_PORT` is configured
to a different value.

Vite proxies `/api` and `/ws` to the backend on port 8080 by default. If
`SERVER_PORT` is changed, set `VITE_DEV_PROXY_TARGET` in the frontend's Vite
environment to the matching backend origin. Sign in with `AUTH_USERNAME` and
`AUTH_PASSWORD` from the local environment.

Press **Ctrl+C** in each terminal to stop that server.

### Local startup troubleshooting

- **Node.js or npm not found:** install a supported Node.js release with npm,
  reopen PowerShell, and retry. The script does not install software globally.
- **Go not found:** install Go 1.25 or newer, ensure `go.exe` is on `PATH`,
  reopen PowerShell, and retry.
- **Frontend dependency check or `npm ci` fails:** check network access and
  that `frontend/package.json` and `frontend/package-lock.json` are present
  and consistent. The script does not modify dependencies when the installed
  tree already matches the lockfile.
- **Database check fails:** confirm the existing PostgreSQL service is
  running and healthy (`docker compose ps postgres` if it is managed by this
  Compose project). Confirm `DATABASE_URL` in the root `.env` is the
  direct-host URL (normally `127.0.0.1:5433`), not
  `DATABASE_URL_DOCKER` (the Compose-only hostname). The startup script never
  starts, restarts, or changes the database container or volume.
- **A configured port is occupied:** stop the process using that port or
  deliberately update the corresponding local configuration. The frontend
  refuses to silently switch away from Vite's configured/default port.

For the production-style local Docker workflow, including the existing
PostgreSQL Compose service and named volume, see [Run the local Compose
deployment](#run-the-local-compose-deployment). Do not use `docker compose
down -v` on the persistent database.

## Run the local Compose deployment

After preserving the existing root `.env` and adding the auth values and
`DATABASE_URL_DOCKER`, build and start the application:

```powershell
Set-Location 'E:\Assignments\Geofencing & Real-time Alert System'
docker compose config --quiet
docker compose up --build -d
docker compose ps
```

Open `http://127.0.0.1:8081`. The frontend proxy sends `/api/*` to the Go API
and forwards `/ws/*` with WebSocket upgrades. PostgreSQL remains the original
Compose service and uses the existing `postgres_data` named volume. Do not run
`docker compose down -v`, delete the volume, or use the Compose stack against
production data. Stop containers without removing data with
`docker compose down`.

The local Compose stack is loopback-only and uses HTTP. For deployment, put a
TLS-enabled load balancer or ingress in front of the frontend proxy, preserve
the `/api` and `/ws` routes and upgrade headers, and set
`AUTH_COOKIE_SECURE=true`. Do not publish the Go service directly. For a remote
database, use a private network and TLS certificate verification, such as
`sslmode=verify-full` with the provider's CA; never disable TLS for a public or
shared database.

## Authentication/API smoke checks

`POST /auth/login` takes JSON `username` and `password`, then returns an
HttpOnly session cookie. These commands assume the Compose frontend on port
8081, which proxies `/api` to the backend. For a direct Go backend run, use
port 8080 and remove the `/api` prefix. PowerShell's web session keeps the
HttpOnly cookie in memory and does not put credentials in a URL:

```powershell
$loginBody = @{ username = $env:AUTH_USERNAME; password = $env:AUTH_PASSWORD } |
    ConvertTo-Json -Compress
$login = Invoke-RestMethod -Uri 'http://127.0.0.1:8081/api/auth/login' `
    -Method Post -ContentType 'application/json' -Body $loginBody `
    -SessionVariable mapupSession
if ($login.status -ne 'authenticated') { throw 'Login failed' }
'Login HTTP 200'

$anonymousSession = New-Object Microsoft.PowerShell.Commands.WebRequestSession
try {
    Invoke-RestMethod -Uri 'http://127.0.0.1:8081/api/geofences' `
        -WebSession $anonymousSession -ErrorAction Stop | Out-Null
    throw 'Unauthenticated request unexpectedly succeeded'
}
catch {
    if (-not $_.Exception.Response -or
        [int]$_.Exception.Response.StatusCode -ne 401) { throw }
    'Unauthenticated request HTTP 401'
}
Invoke-RestMethod -Uri 'http://127.0.0.1:8081/api/geofences' `
    -WebSession $mapupSession | Out-Null
'Authenticated request HTTP 200'
$logout = Invoke-RestMethod -Uri 'http://127.0.0.1:8081/api/auth/logout' `
    -Method Post -WebSession $mapupSession
if ($logout.status -ne 'logged_out') { throw 'Logout failed' }
'Logout HTTP 200'
```

The unauthenticated geofence request should return `401` with `time_ns`;
the authenticated request should return `200`. The session cookie stays in
PowerShell memory and is discarded when the session ends. The browser client
logs in through the same-origin proxy and the browser automatically
authenticates the WebSocket handshake and reconnections with the cookie.

For authenticated `curl.exe` checks in PowerShell, pass login JSON over stdin
and keep the session cookie in a temporary file rather than printing it:

```powershell
$cookieFile = Join-Path $env:TEMP 'mapup-smoke-cookies.txt'
$loginJson = @{ username = $env:AUTH_USERNAME; password = $env:AUTH_PASSWORD } |
    ConvertTo-Json -Compress
$loginJson | curl.exe --silent --show-error --cookie-jar $cookieFile `
    --header 'Content-Type: application/json' --data-binary '@-' `
    'http://127.0.0.1:8081/api/auth/login'

curl.exe --silent --show-error --cookie $cookieFile 'http://127.0.0.1:8081/api/geofences'
curl.exe --silent --show-error --cookie $cookieFile 'http://127.0.0.1:8081/api/vehicles'
curl.exe --silent --show-error --cookie $cookieFile 'http://127.0.0.1:8081/api/alerts'
curl.exe --silent --show-error --cookie $cookieFile `
    'http://127.0.0.1:8081/api/alerts/history?page=1&limit=50'
curl.exe --silent --show-error --cookie $cookieFile `
    'http://127.0.0.1:8081/api/violations/history?page=1&limit=50'
Remove-Item -LiteralPath $cookieFile
```

Do not commit the cookie file or place credentials in URLs. Mutating API
examples and request/response shapes are in the
[README API documentation](./README.md#api-documentation).

The repeatable demo is additive and intentionally creates two transition
records on each full run:

```powershell
Set-Location 'E:\Assignments\Geofencing & Real-time Alert System\backend'
go run ./cmd/demo -seed-only
go run ./cmd/demo
```

Do not run the demo against production data.

## Verification commands

```powershell
Set-Location 'E:\Assignments\Geofencing & Real-time Alert System\backend'
go test ./...
go vet ./...
go build ./...

Set-Location 'E:\Assignments\Geofencing & Real-time Alert System\frontend'
npm run test
npm run lint
npm run build
```

The demo reads `AUTH_USERNAME` and `AUTH_PASSWORD` from the process environment
and authenticates its REST and WebSocket clients. Each full run adds two
transition records; never run it against production data.

PostGIS integration tests create and clean up fixture rows. `TEST_DATABASE_URL`
must connect as the restricted `mapup_app` role to a dedicated disposable
PostGIS database/container; `TEST_DATABASE_ADMIN_URL` must be an administrative
connection to that same disposable database for fixture cleanup and intentional
DDL-failure tests. Apply migration `003_alert_rule_status_permission.sql` after
the role exists. Never point either variable at the normal development database.
Do not delete or recreate the persistent development volume.

## API routes

- `POST /auth/login`, `GET /auth/session`, `POST /auth/logout`
- `POST`, `GET /geofences`
- `POST`, `GET /vehicles`
- `POST /vehicles/location`
- `GET /vehicles/location/{vehicle_id}`
- `POST /alerts/configure`, `GET /alerts` (configured rules)
- `GET /alerts/history` (persisted generated alerts, filters and pagination)
- `PATCH /alerts/{alert_id}/status` (activate or deactivate a configured rule)
- `GET /violations/history`
- WebSocket `/ws/alerts`

REST responses include `time_ns`. The API accepts geofence coordinate pairs
as `[latitude, longitude]`; PostGIS stores geometry in longitude/latitude X/Y
order. Location updates serialize per vehicle using a transaction advisory
lock. Older timestamped reports are accepted and state is processed in
arrival order.

The endpoint contract and request/response examples are documented in the
[README API documentation](./README.md#api-documentation). Every REST
response, including authentication and framework errors, includes `time_ns`.

## Demo/video outline (30–45 minutes)

1. **Working product demo (10–12 min):** sign in, show all six pages, create a
   geofence and vehicle, configure an alert rule, update a location outside,
   enter, repeat inside, and exit. Show both live alerts, configured rules,
   violation filters/order, and local Compose status.
2. **Architecture walkthrough (12–18 min):** trace a React request through
   Nginx and Gin to the restricted PostGIS role; show input validation,
   coordinate order, boundary-inclusive containment, transition persistence,
   alert dispatch after commit, signed cookie auth, and WebSocket hub/reconnect.
3. **Trade-offs and roadmap (10–15 min):** explain the single operator account,
   cookie and same-origin/TLS assumptions, current database/query limits,
   scaling options (partitioning, spatial indexes, queues, pagination), and
   practical next steps. Be explicit about what is not deployed/submitted.

Use OBS, Loom, YouTube/Vimeo unlisted, or shared Google Drive. Add the actual
video link to the README only after recording and uploading it.

## Interview preparation

- Be able to trace a location update from React forms through Axios, Nginx,
  Gin validation, the service/repository transaction, PostGIS containment,
  state comparison, committed violation/alert rows, and WebSocket delivery.
- Explain `[latitude, longitude]` API input versus PostGIS longitude/latitude
  geometry, and why boundary points are treated as inside.
- Explain per-vehicle advisory locking, idempotent transition detection,
  async alert dispatch, and how the WebSocket hub isolates slow clients.
- Discuss the one-user assessment auth model, HMAC-signed HttpOnly cookie,
  SameSite behavior, TLS termination, and why cookies are kept out of URLs.
- Be candid about limits: no individual accounts/roles or public deployment;
  geofence, vehicle, and configured-rule lists are not paginated. The
  per-process rate limiter and WebSocket hub support a single backend instance;
  horizontal scaling needs shared rate limiting, coordinated pending-alert
  claims, and cross-instance event distribution. A slow-client retry may
  redeliver an event to clients that already received it. The browser
  deduplicates event IDs in memory for up to 500 IDs, but there is no durable
  per-client acknowledgement/replay or exactly-once guarantee.

## Submission checklist

- [ ] Keep the GitHub repository **private**.
- [ ] Add these required collaborators: `vedantp@mapup.ai`,
  `ajayap@mapup.ai`, `jyotis@mapup.ai`, `tanishqs@mapup.ai`,
  `naveenn@mapup.ai`, `asijitp@mapup.ai`, `dewanshp@mapup.ai`,
  `karkuvelpandip@mapup.ai`, and `parask@mapup.ai`.
- [ ] Build and push the backend image to Docker Hub; add the image reference
  to the README after it exists.
- [ ] Deploy the backend and configure its database/auth secrets and TLS.
- [ ] Deploy the frontend with same-origin `/api` and `/ws` routing or an
  explicitly configured, credential-safe HTTPS origin.
- [ ] Record and upload the 30–45 minute demo; add its actual link to README.
- [ ] Complete the Google Form from the assignment email.
- [ ] Verify collaborator access, deployed URLs, image pullability, and login.

These are external actions and have not been completed from this workspace.
