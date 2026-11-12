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

For a clean clone, initialize the entire stack without entering SQL manually:

1. Clone the repository and change into its root directory.
2. Copy the example file only if no local `.env` already exists:

   ```powershell
   if (-not (Test-Path .env)) { Copy-Item .env.example .env }
   ```

3. Edit `.env` and replace all example passwords and secrets. Keep
   `POSTGRES_ADMIN_USER=mapup` as the initialization/admin account; it must
   not be `mapup_app`. Compose uses this setting as the PostgreSQL image's
   bootstrap `POSTGRES_USER`. A legacy host `.env` setting named
   `POSTGRES_USER` is ignored. PostgreSQL makes its initdb bootstrap role an
   immutable superuser and database owner, so it cannot also be the restricted
   runtime role. Set a strong `POSTGRES_APP_PASSWORD` for the runtime role;
   the example URLs interpolate that value so both connections stay aligned.
   `DATABASE_URL` uses `127.0.0.1` for direct local backend runs;
   `DATABASE_URL_DOCKER` must use `postgres:5432` for the Compose backend.
4. Start and build the stack:

   ```powershell
   docker-compose up -d --build
   ```

   With the Compose v2 plugin, the equivalent is
   `docker compose up -d --build`.
5. Wait until `postgres`, `backend`, and `frontend` report `healthy`:

   ```powershell
   docker-compose ps
   ```

6. Open <http://127.0.0.1:8081> (or the configured frontend port) and sign in
   with `AUTH_USERNAME` and `AUTH_PASSWORD`.
7. If a service is unhealthy, inspect its logs:

   ```powershell
   docker-compose logs --tail=100 postgres backend frontend
   ```

On the **first startup with a genuinely fresh volume**, PostgreSQL runs the
init scripts once in order: `001_enable_postgis.sql`,
`002_application_schema.sql`, the `mapup_app` role and base grants,
`003_alert_rule_status_permission.sql`, `004_auth_sessions.sql`, then
`004_set_app_password.sh`. The role is created as `NOLOGIN`; the final script
passes the cleartext password to psql's `\password` prompt through stdin.
psql sends a SCRAM verifier rather than cleartext in SQL; the password is not
a psql command-line argument. The script then enables `LOGIN`. The resulting
runtime attributes are `LOGIN`, `NOINHERIT`, `NOSUPERUSER`, `NOCREATEDB`,
`NOCREATEROLE`, `NOREPLICATION`, and `NOBYPASSRLS`. The backend connects as
this restricted role, never as `mapup`. The grants provide only the
database/schema access and table/column operations the application uses; there
is no ownership, DDL, table-wide UPDATE on `alert_rules`, DELETE, or sequence
grant.

The `.gitattributes` rule keeps mounted shell scripts in LF format for Linux
containers, including on Windows clones. If this checkout predates that rule
and the password script has CRLF endings, normalize it once in PowerShell
before starting Compose:

```powershell
$script = 'backend\docker\init\004_set_app_password.sh'
$content = [System.IO.File]::ReadAllText($script)
[System.IO.File]::WriteAllText(
  $script,
  $content.Replace("`r`n", "`n"),
  [System.Text.UTF8Encoding]::new($false)
)
```

On **normal subsequent startup with the same volume**, PostgreSQL skips every
`/docker-entrypoint-initdb.d` script. Compose's `app-password-sync` service
authenticates with the configured administrative account, synchronizes the
`mapup_app` password from `POSTGRES_APP_PASSWORD`, and completes before the
backend starts. This lets `docker-compose up` work with an existing volume
without deleting data. The `POSTGRES_PASSWORD` in `.env` must still match the
existing administrative account; changing it does not rotate that account's
password. Compose does not apply schema migrations to an existing volume.
If the administrative credentials need repair or an existing volume needs
migration, inspect its schema and roles first, back it up, and apply only
outstanding numbered migrations and carefully reviewed administrator-side
changes. Keep the runtime URL and `POSTGRES_APP_PASSWORD` aligned.

The root `.env` is local-only and ignored by Git. Never overwrite an existing
`.env` as part of setup.

The runtime role must not own the database, schema, tables, or run migrations.
It has no schema `CREATE`, table `DELETE`/`TRUNCATE`, `UPDATE` on `vehicles`,
or sequence grants. There are currently no application sequences. Keep
migration privileges administrative and add explicit runtime grants for any
new table in the migration/provisioning instructions. Avoid broad default
privileges unless their owner and scope are deliberately reviewed.

## Authentication and environment configuration

Compose and the backend use these environment variables:

| Variable | Purpose |
| --- | --- |
| `DATABASE_URL` | Restricted `mapup_app` connection for direct local backend runs; `.env.example` derives its password from `POSTGRES_APP_PASSWORD` |
| `DATABASE_URL_DOCKER` | Same restricted account and password, using Compose host `postgres:5432` |
| `POSTGRES_APP_PASSWORD` | Raw `mapup_app` password used during fresh-volume initialization and interpolated into both database URLs |
| `AUTH_USERNAME` | Single assessment operator login name |
| `AUTH_PASSWORD` | Operator password |
| `AUTH_SECRET` | Random session-signing secret, at least 32 bytes |
| `AUTH_COOKIE_SECURE` | `false` for local HTTP; `true` behind HTTPS |
| `ALLOWED_FRONTEND_ORIGINS` | Comma-separated exact HTTPS frontend origins; no wildcard origins |
| `EXPECTED_RENDER_HOST` | Backend hostname accepted for trusted Vercel proxy and WebSocket requests |
| `VERCEL_PROXY_SECRET` | Shared random secret used only by the Vercel routing transform and backend |
| `WS_TICKET_TTL` | WebSocket ticket lifetime from `30s` to `60s`; defaults to `45s` |
| `GIN_MODE` | `debug` locally; `release` in the Compose application container |
| `PORT` | Platform-assigned Go API listen port; takes precedence when set |
| `SERVER_PORT` | Local/Docker Compose fallback listen port; defaults to `8080` |
| `DATABASE_CONNECT_TIMEOUT` | Database connection timeout; defaults to `5s` |
| `REQUEST_TIMEOUT` | REST handler timeout; defaults to `15s` |
| `LOCATION_RATE_LIMIT_MAX` | Maximum location updates per window; defaults to `120` |
| `LOCATION_RATE_LIMIT_WINDOW` | Per-process location update window; defaults to `1m` |
| `POSTGRES_ADMIN_USER` | PostgreSQL bootstrap/admin role; defaults to `mapup` and must not be `mapup_app` |
| `POSTGRES_PASSWORD`, `POSTGRES_DB` | Administrator password and database name |
| `POSTGRES_HOST_PORT` | Loopback host port for PostgreSQL; defaults to `5433`, container port stays `5432` |
| `FRONTEND_PORT` | Loopback port for the Compose frontend; defaults to `8081` |

The `.env.example` file contains all Compose settings and safe placeholders,
not usable credentials. Replace them before starting and never commit `.env`.
Generate a unique `AUTH_SECRET` locally, for example:

```powershell
python -c "import secrets; print(secrets.token_urlsafe(48))"
```

Keep the generated value private in the ignored local `.env`. Generate a
URL-safe runtime password, for example:

```powershell
python -c "import secrets; print(secrets.token_urlsafe(32))"
```

Set that value only in `POSTGRES_APP_PASSWORD`; the example `.env` interpolates
it into both database URLs so the stored password and connection credentials
stay aligned. Set a distinct strong `AUTH_PASSWORD`; the example values in
`.env.example` are placeholders. Do not copy the password into SQL, shell
arguments, or logs. `DATABASE_URL` uses the local host port, normally
`127.0.0.1:5433`; set it to your chosen `POSTGRES_HOST_PORT` for direct runs.
`DATABASE_URL_DOCKER` always uses `postgres:5432`, regardless of the host port.

Authentication uses one configured username/password and an eight-hour HMAC
signed session cookie. Login credentials are not stored in browser storage.
The cookie is `HttpOnly`, `SameSite=Strict`, and `Secure` is controlled by
`AUTH_COOKIE_SECURE`. Health and readiness remain public. In production, REST
requests must pass through the trusted Vercel `/api` proxy; the backend checks
its secret header, expected Render hostname, and any supplied frontend Origin.
Each signed cookie is indexed by its SHA-256 fingerprint in `auth_sessions`;
the raw cookie is never persisted. Authenticated requests require both a valid
HMAC signature and an active, unexpired database record. Database failures
fail closed. Use HTTPS and set `AUTH_COOKIE_SECURE=true` in hosted deployments.
Do not expose an HTTP deployment publicly.

The cookie is a custom HMAC-SHA256 expiry token, not a JWT. Logout clears the
Logout persistently sets `revoked_at`; a copied cookie remains rejected after a
backend restart. Expired records are cleaned at startup and hourly. The runtime
database role can select/insert session rows and execute narrowly scoped
security-definer revoke/cleanup functions; it has no direct UPDATE or DELETE
grant on the session table.

The production WebSocket handshake goes directly to Render. The browser
generates a fresh ephemeral ECDSA P-256 key pair for each connection attempt;
the private key is non-extractable and never stored. It sends the uncompressed
65-byte public key, base64url-encoded, to authenticated
`POST /api/auth/ws-ticket`. The backend returns a random 32-byte ticket and
32-byte challenge, both base64url-encoded, with a 30–60 second expiry and
`Cache-Control: no-store`. The backend stores only the ticket and challenge
hashes, plus the public key, session fingerprint, and expiry. The browser signs
the exact decoded 32 challenge bytes with ECDSA P-256/SHA-256. The signature is
the 64-byte IEEE P1363 `r || s` representation, base64url-encoded, sent with
the ticket and challenge as WebSocket subprotocols (not URL parameters). The
backend verifies proof before atomically consuming the ticket. Invalid proofs
do not consume it; expired, reused, revoked, or unknown tickets are rejected.
Local development retains cookie-authenticated WebSockets as a compatibility
fallback; the current frontend uses proof-of-possession tickets in both
development and production.

Session state persists in PostgreSQL, but outstanding ticket state, WebSocket
connections, and alert fan-out remain process-local. Run one backend instance.
Horizontal scaling requires a shared ticket store and cross-instance socket
revocation/event distribution. Login has no dedicated rate limit, and the
configured operator password is not stored as a bcrypt/Argon2 hash. These
single-operator assessment limitations must be addressed before public
deployment.

## Vercel frontend with Render backend

The split-domain setup keeps REST same-origin to avoid third-party cookies.
`frontend/vercel.json` adds a server-side route transform for
`X-Mapup-Proxy-Secret`, rewrites `/api/:path*` to the Render backend with the
`/api` prefix removed, and uses `/index.html` as the React Router SPA fallback.
Static files are served normally. WebSocket traffic is not rewritten through
Vercel: the browser connects directly to Render over WSS after obtaining a
ticket through the authenticated `/api/auth/ws-ticket` endpoint. The ticket is
sent in the WebSocket subprotocol header, never in the URL or query string.
Proof is sent as additional subprotocols: `mapup-ticket.<ticket>`,
`mapup-challenge.<challenge>`, and `mapup-proof.<signature>`, alongside
`mapup-alerts-v1`. The P-256 private key is held only in browser memory and
regenerated for every reconnect.

Before deploying the session-aware backend to an existing database, take a
backup and apply `backend/migrations/004_auth_sessions.sql` once with an
administrative database role. Do not run it as `mapup_app`; the migration owns
the table/functions and grants the runtime role only its minimal required
access. Do not edit or rerun migration `002_application_schema.sql`. Apply the
migration before rolling out the new backend binary. A rollback to the prior
backend binary can leave the additive table and functions in place; do not drop
them while any new backend instance may still be running. Fresh Compose
initialization applies migration 004 automatically; normal startup on an
existing volume does not rerun initialization scripts.

Configure the Vercel project with:

| Setting | Value |
| --- | --- |
| Root Directory | `frontend` |
| Framework Preset | Vite |
| Install Command | `npm ci` |
| Build Command | `npm run build` |
| Output Directory | `dist` |
| `VITE_API_BASE_URL` | `/api` |
| `VITE_WEBSOCKET_URL` | `wss://mapup-backend-nr59.onrender.com/ws/alerts` |
| `VERCEL_PROXY_SECRET` | A random secret of at least 32 bytes; Production environment; **do not** prefix with `VITE_` |

Set these backend environment variables on Render alongside the existing
database and authentication variables:

| Variable | Production value |
| --- | --- |
| `ALLOWED_FRONTEND_ORIGINS` | Exact origin, for example `https://<your-project>.vercel.app`; comma-separate any additional exact production/custom origins |
| `EXPECTED_RENDER_HOST` | `mapup-backend-nr59.onrender.com` |
| `VERCEL_PROXY_SECRET` | The same private value configured for the Vercel route transform |
| `WS_TICKET_TTL` | `45s` |
| `AUTH_COOKIE_SECURE` | `true` |

Do not add wildcard Vercel origins. The frontend's host-only `Secure`,
`HttpOnly`, `SameSite=Strict` cookie belongs to the Vercel domain; browser
requests send it to same-origin `/api`, and Vercel forwards it to Render.
Because REST is same-origin, no cross-origin browser CORS policy is needed.
Authenticated API responses are `private, no-store`.

Session revocations persist in PostgreSQL and survive backend restarts.
Outstanding tickets and WebSocket connections remain in process memory, are
bound to the issuing session and browser public key, and are invalidated on
logout within that backend instance. Run the backend as one instance.
Horizontal scaling requires shared ticket state and cross-instance WebSocket
revocation/fan-out. The Vercel secret is inserted at request time by
`vercel.json`; never put it in a `VITE_` variable, source file, or browser
request.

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

For clean-clone Docker startup, existing-volume behavior, and health checks,
see [Run the local Compose deployment](#run-the-local-compose-deployment). Do
not use `docker compose down -v` on a database whose data must be retained.

## Run the local Compose deployment

For a fresh clone, follow the seven steps under
[Database and runtime role](#database-and-runtime-role), then build and start
the application:

```powershell
Set-Location 'E:\Assignments\Geofencing & Real-time Alert System'
docker compose config --quiet
docker-compose up -d --build
docker compose ps
```

If `.env` does not exist yet, create it with
`if (-not (Test-Path .env)) { Copy-Item .env.example .env }`, then configure
the local copy. Open `http://127.0.0.1:8081` (or `FRONTEND_PORT`). The
frontend proxy sends `/api/*` to the Go API and forwards `/ws/*` with WebSocket upgrades.
PostgreSQL listens inside Compose on `postgres:5432`, and its host port is
loopback-only. If host port `5433` is occupied by a local PostgreSQL service,
set `POSTGRES_HOST_PORT=5434` and use `127.0.0.1:5434` in the direct-run
`DATABASE_URL`. Do not change `DATABASE_URL_DOCKER`; it remains
`postgres:5432`.

The first startup creates schema and roles only if the PostgreSQL data
directory is empty. Restarting or rebuilding with an existing volume preserves
its database and credentials and skips initialization. For an existing volume
that predates automatic role provisioning or has missing migrations, perform a
backup and a deliberate administrator-side migration/role repair; never use
`docker compose down -v` as routine troubleshooting. Stop the stack without
removing data with `docker compose stop` or `docker compose down`.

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
logs in through the same-origin proxy. Its WebSocket reconnects use fresh
proof-of-possession tickets; the PowerShell smoke checks above validate REST
login, authenticated API access, and logout only.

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
DDL-failure tests. Apply migrations `003_alert_rule_status_permission.sql` and
`004_auth_sessions.sql` after the role exists. Never point either variable at
the normal development database.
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
