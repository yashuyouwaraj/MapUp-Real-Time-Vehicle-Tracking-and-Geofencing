<p align="center">
  <img src="./frontend/public/mapup-logo.png" alt="MapUp logo" width="180" />
</p>

<h1 align="center">MapUp — Geofencing & Real-time Vehicle Tracking</h1>

<p align="center">
  <a href="https://mapup-kappa.vercel.app/">Live application</a> ·
  <a href="https://mapup-backend-nr59.onrender.com">Backend API</a> ·
  <a href="https://github.com/yashuyouwaraj/Geofencing-Real-time-Alert-System">Source code</a>
</p>

MapUp is a full-stack fleet-monitoring application for managing vehicles, drawing geofences, tracking reported locations, detecting zone entry/exit events, and notifying operators in real time.

## Live application

| Component | URL / image |
| --- | --- |
| Frontend | [https://mapup-kappa.vercel.app/](https://mapup-kappa.vercel.app/) |
| Backend API | [https://mapup-backend-nr59.onrender.com](https://mapup-backend-nr59.onrender.com) |
| Backend container | https://hub.docker.com/r/yashuyouwaraj/mapup-geofencing-backend |
| Source repository | https://github.com/yashuyouwaraj/Geofencing-Real-time-Alert-System |

The frontend is hosted on Vercel, the Go API runs on Render, and PostgreSQL with PostGIS provides persistent application and spatial data storage. The backend image is published on Docker Hub.

> **Demo login:** The deployed application uses the following demo operator account:
>
> | Field | Value |
> | --- | --- |
> | User ID | `mapupadmin` |
> | Password | `mapupadmin` |
>
> This is a shared demo credential for assessment access. Do not reuse it for personal accounts or sensitive environments. Rotate or disable it after the assessment.
>
> Never commit production database credentials, connection strings, session-signing secrets, or proxy secrets.

## Assessment demo video

[Watch the MapUp full-stack assessment demo on Loom](https://www.loom.com/share/54e0f386649a453b93a2b22506da3899)

## Application screenshots

The screenshots below are stored in [`frontend/public/`](./frontend/public/) and show the main application workflows.

| Overview dashboard | Live vehicle tracking |
| --- | --- |
| ![MapUp overview dashboard](./frontend/public/Overview.png) | ![MapUp live vehicle tracking](./frontend/public/LiveTracking.png) |

| Geofence management | Vehicle management |
| --- | --- |
| ![MapUp geofence management](./frontend/public/Geofences.png) | ![MapUp vehicle management](./frontend/public/Vechicles.png) |

| Alerts and notifications | Violation history |
| --- | --- |
| ![MapUp alerts page](./frontend/public/Alerts.png) | ![MapUp violation history](./frontend/public/ViolationsHistory.png) |

## Features

- **Geofence management:** Create, view, and filter polygon zones across delivery, restricted, toll, and customer-area categories.
- **Vehicle management:** Register vehicles and inspect their reported locations and current geofence membership.
- **Map-based tracking:** View vehicles on an interactive map, distinguish vehicles using stable ID-based marker colors, select vehicles from the map or list, and group nearby markers to reduce clutter.
- **Location reporting:** Select a point on the map or submit latitude/longitude coordinates to report a vehicle location.
- **Spatial transition detection:** Use PostGIS to detect when a vehicle enters or exits a geofence. The first location report establishes the initial membership baseline and does not generate a transition.
- **Configurable alert rules:** Configure entry, exit, or both event types for a specific vehicle or all vehicles.
- **Live notifications:** Deliver generated alert events to connected clients over authenticated WebSockets, with a notification center for recent events and read/unread state.
- **History:** Review generated alert history and violation history separately, with filters and pagination.
- **Authentication:** Register user accounts with unique usernames and emails, then use the existing signed session-cookie and short-lived WebSocket-ticket system. The environment-configured operator login remains supported.
- **Responsive UI:** Dashboard pages for Overview, Tracking, Geofences, Vehicles, Alerts, and Violations.

## Technology stack

| Layer | Technologies |
| --- | --- |
| Frontend | React, TypeScript, Vite, React Router |
| UI and mapping | Material UI, Leaflet, React Leaflet |
| Backend | Go, Gin, pgx |
| Database and spatial queries | PostgreSQL, PostGIS |
| Real-time events | WebSocket |
| Frontend hosting | Vercel |
| Backend hosting | Render |
| Container image | Docker Hub |
| Testing | Go testing, Vitest, Testing Library, TypeScript, Oxlint |

See [backend/go.mod](./backend/go.mod) and [frontend/package.json](./frontend/package.json) for dependency versions.

## Architecture

```mermaid
flowchart LR
    U[Browser] --> V[Vercel frontend and API proxy]
    V -->|HTTPS REST| A[Go API on Render]
    U -->|WSS with short-lived ticket| A
    A --> S[Services and validation]
    S --> R[Repositories]
    R --> D[(PostgreSQL + PostGIS)]
    D -->|Committed alert events| Q[Alert dispatcher]
    Q --> W[WebSocket hub]
    W --> U
```

- The browser loads the React application from Vercel.
- REST requests use the frontend's same-origin `/api` route, which is proxied to the Render backend.
- The browser establishes the WebSocket connection directly to Render using a short-lived ticket issued through the authenticated API.
- The backend validates requests, applies business rules, and uses PostGIS for polygon containment checks.
- Location updates, membership changes, violations, and matching alert records are persisted in PostgreSQL. Live alert delivery is signalled after the database transaction commits.

The current backend uses process-local WebSocket and ticket state and is intended to run as a **single backend instance**. Horizontal scaling requires shared ticket storage and coordinated event delivery across instances.

## How geofencing works

1. A geofence is stored as a closed polygon in SRID 4326.
2. API coordinate pairs use **[latitude, longitude]**. PostGIS geometry uses X/Y order, so the backend converts values to **[longitude, latitude]** for spatial operations.
3. When a vehicle location is reported, the backend checks active geofences using PostGIS `ST_Covers`. A point on a polygon boundary is treated as inside.
4. The first location report establishes the vehicle's current membership baseline.
5. Subsequent reports can produce transitions:
   - Outside → inside: **entry**
   - Inside → outside: **exit**
   - No membership change: no new transition
6. Violations record transitions. Generated alert events are created when an active alert rule matches the event type, geofence, and vehicle scope.

## Alert rules, alerts, and violations

These are distinct concepts in the application:

| Concept | Meaning |
| --- | --- |
| Alert rules | Configuration that decides which entry/exit events should generate alerts. Returned by `GET /alerts`. |
| Generated alerts | Persisted events produced when a transition matches an active rule. Returned by `GET /alerts/history` and delivered over WebSocket. |
| Violations | Historical geofence entry/exit transitions. Returned by `GET /violations/history`. |

## Running locally

For local environment configuration, Docker Compose, database initialization, and test commands, see [SETUP.md](./SETUP.md).

### Prerequisites

- Go version compatible with [backend/go.mod](./backend/go.mod).
- Node.js and npm compatible with the Vite version in [frontend/package.json](./frontend/package.json).
- PostgreSQL with PostGIS, or Docker Desktop with Docker Compose.
- PowerShell for the included Windows launcher scripts.

### Direct local development

1. Clone the repository.
2. Configure a local root `.env` using [.env.example](./.env.example) as a reference. Do not overwrite an existing `.env` and do not use production secrets locally.
3. Ensure the local PostgreSQL/PostGIS database is running and the required migrations have been applied.
4. Start the backend and frontend in separate PowerShell terminals from the repository root:

Backend:
```powershell
.\\backend\\start-backend.ps1
```

Frontend:
```powershell
.\\frontend\\start-frontend.ps1
```

Local URLs:

- Frontend: http://127.0.0.1:5173
- Backend: http://127.0.0.1:8080
- Liveness: http://127.0.0.1:8080/health
- Readiness: http://127.0.0.1:8080/ready

The local app uses the operator credentials configured in the local environment. The demo login above is for the hosted assessment application.

### Docker Compose

For a clean local setup, create the ignored `.env` file only when one does not already exist, replace every placeholder, and start the stack:

```powershell
if (-not (Test-Path .env)) { Copy-Item .env.example .env }
docker compose up -d --build
docker compose ps
```

The local Compose frontend is normally available at http://127.0.0.1:8081. Read [SETUP.md](./SETUP.md) before using an existing database volume or changing database credentials. Do not use `docker compose down -v` on a database volume containing data you need.

## API overview

The backend REST API is hosted at `https://mapup-backend-nr59.onrender.com`. Business endpoints require authentication. Health and readiness probes are public.

| Method | Route | Purpose |
| --- | --- | --- |
| POST | `/auth/register` | Register a user account |
| POST | `/auth/login` | Authenticate an account or the configured environment operator |
| GET | `/auth/session` | Check the current session |
| POST | `/auth/logout` | Revoke the current session |
| POST | `/auth/ws-ticket` | Issue a short-lived WebSocket ticket |
| POST / GET | `/geofences` | Create and list geofences |
| POST / GET | `/vehicles` | Register and list vehicles |
| POST | `/vehicles/location` | Report a vehicle location and evaluate geofence transitions |
| GET | `/vehicles/location/{vehicle_id}` | Get a vehicle's latest location and membership |
| POST | `/alerts/configure` | Create an alert rule |
| GET | `/alerts` | List configured alert rules |
| GET | `/alerts/history` | List persisted generated alert events |
| PATCH | `/alerts/{alert_id}/status` | Activate/deactivate a rule |
| GET | `/violations/history` | List historical geofence transitions |
| GET | `/health` | Liveness probe |
| GET | `/ready` | Readiness probe |
| WebSocket | `/ws/alerts` | Receive generated alert events |

REST responses include a `time_ns` field. History routes support filtering and pagination. See the handlers and models under [backend/internal](./backend/internal) for the implementation contract.

### Example: create a geofence

Coordinates are [latitude, longitude]. The polygon must be closed (the final pair matches the first).

```http
POST /geofences
Content-Type: application/json

{
  "name": "Demo delivery area",
  "description": "Sample delivery zone",
  "category": "delivery_zone",
  "coordinates": [
    [12.9716, 77.5946],
    [12.9726, 77.5946],
    [12.9726, 77.5956],
    [12.9716, 77.5956],
    [12.9716, 77.5946]
  ]
}
```

### Example: report a vehicle location

```http
POST /vehicles/location
Content-Type: application/json

{
  "vehicle_id": "veh_<id-returned-by-vehicle-create>",
  "latitude": 12.9716,
  "longitude": 77.5946,
  "timestamp": "2026-11-13T10:00:00Z"
}
```

Use IDs returned by the API rather than the illustrative placeholder above.

## Repository layout

```text
.
├── backend/
│   ├── cmd/                 # API server and demo utilities
│   ├── internal/            # Auth, geofence, vehicle, alerts, repositories, WebSocket
│   ├── migrations/          # Ordered SQL migrations
│   ├── tests/               # Integration tests
│   └── Dockerfile
├── frontend/
│   ├── src/                 # React application
│   ├── public/
│   ├── package.json
│   └── Dockerfile
├── docker-compose.yml
├── .env.example
├── SETUP.md
└── README.md
```

## Security notes

- Never commit `.env`, production database credentials, database URLs, session-signing secrets, or proxy secrets.
- Use HTTPS for hosted deployments and keep the session cookie secure flag enabled.
- Do not expose the database publicly.
- Do not use production data for demo scripts or integration tests.
- Keep the backend at one instance unless ticket and WebSocket coordination are moved to shared infrastructure.

## Current deployment references

- Frontend: [mapup-kappa.vercel.app](https://mapup-kappa.vercel.app/)
- Backend: [mapup-backend-nr59.onrender.com](https://mapup-backend-nr59.onrender.com)
- Docker image: [yashuyouwaraj/mapup-geofencing-backend](https://hub.docker.com/r/yashuyouwaraj/mapup-geofencing-backend) — tag `v1.0.7`

---

Built as the MapUp full-stack geofencing and real-time vehicle tracking assignment.
