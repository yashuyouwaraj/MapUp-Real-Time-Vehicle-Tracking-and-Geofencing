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

The backend launcher starts the Compose PostgreSQL/PostGIS and application-password synchronization services, applies missing authentication-session schema and vehicle-status permission changes using the configured database administrator, then verifies database readiness before starting the Go API. Docker Desktop must be running, and the root `.env` must be configured. The vehicle-status permission is also checked and applied automatically by Compose before starting the API.

Terminal 1 — backend:

```powershell
.\backend\start-backend.ps1
```

The database uses a named Docker volume and is preserved when the backend stops. On a fresh volume, the Compose initialization scripts create the schema and permissions. On an existing volume, the launcher applies the missing authentication-session migration and vehicle-status permission migration without resetting the database; other unapplied migrations must still be reviewed and applied manually.

Terminal 2 — frontend:

```powershell
.\frontend\start-frontend.ps1
```

Typical local addresses:

- Frontend: http://127.0.0.1:5173
- Backend: http://127.0.0.1:8080
- Liveness: http://127.0.0.1:8080/health
- Readiness: http://127.0.0.1:8080/ready

Sign in with the local operator credentials configured in `.env`. There is no default published password.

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

## 8. Safe local testing

Use a dedicated local or disposable test database. Never run seed/demo utilities or integration tests against the hosted production database. PostGIS integration tests may create and clean up fixture rows; configure their test database variables only for a disposable database.

For a repeatable local movement demonstration, create a test geofence and vehicle in the local app, configure an alert rule, report an initial location outside the polygon, then report a location inside and finally outside. This demonstrates baseline initialization, entry, and exit.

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
