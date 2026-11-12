# Geofencing & Real-time Vehicle Tracking System

MapUp is a full-stack fleet operations application for defining monitored
geographic zones, reporting vehicle locations, detecting geofence transitions,
and notifying authenticated operators about configured entry and exit events.
It uses a Go REST API, a React and TypeScript interface, and PostgreSQL with
PostGIS for spatial data and durable event history.

> **Project status:** This repository contains a local development and
> Docker Compose implementation. No public deployment, Docker Hub publication,
> video upload, or external assignment submission is claimed here.

## Key features

- Create and list polygon geofences in four categories, filter by category,
  draw polygons on an interactive map, and view their boundaries.
- Register vehicles and view their latest reported positions and current
  geofence membership.
- Submit GPS-style location reports through the UI or REST API.
- Detect entry and exit transitions using PostGIS; the first location report
  initializes membership without generating a transition.
- Configure alert rules for entry, exit, or both, scoped to one vehicle or all
  vehicles; activate or deactivate a rule.
- Persist violations and matching alert events, then deliver pending alerts to
  connected clients over authenticated WebSockets.
- Browse generated alert and violation history with filters and pagination.
- Use a responsive operations interface with Overview, Tracking, Geofences,
  Vehicles, Alerts, and Violations pages, light/dark themes, loading and error
  states, and live connection indicators.
- Protect business APIs and WebSockets with a signed session cookie. Health and
  readiness probes remain public. REST responses include `time_ns`.
- Apply a configurable, in-process fixed-window limit to location updates
  (default: 120 requests per minute, shared by the backend process).

## Technology stack

| Area | Technologies |
| --- | --- |
| Backend | Go 1.25, Gin, pgx/v5 |
| Spatial database | PostgreSQL 16, PostGIS 3.4 |
| Real-time transport | Gorilla WebSocket |
| Frontend | React 19, TypeScript, Vite 8, React Router 7 |
| UI and maps | Material UI, Leaflet, React Leaflet |
| API and charts | Axios, Recharts |
| Tests and lint | Go `testing`, Vitest, Testing Library, Oxlint, TypeScript |
| Containers | Docker Compose, multi-stage Go and frontend Dockerfiles, Nginx |

Dependency versions are recorded in [backend/go.mod](./backend/go.mod) and
[frontend/package.json](./frontend/package.json).

## Application architecture

```mermaid
flowchart LR
    Browser["Browser: React and TypeScript"] -->|"Local REST /api/* and WS /ws/*"| LocalProxy["Vite dev proxy or Nginx"]
    LocalProxy -->|"HTTP REST; WebSocket upgrade"| API["Go API: Gin handlers"]
    Browser -->|"Production REST /api/* with session cookie"| Vercel["Vercel static host and API rewrite"]
    Vercel -->|"HTTP via trusted proxy header"| API
    Browser -->|"Production WSS with one-use ticket"| API
    API --> Services["Application services and validation"]
    Services --> Repos["pgx repositories"]
    Repos --> DB[("PostgreSQL and PostGIS")]
    DB -->|"Committed pending alert rows"| Dispatcher["Async alert dispatcher"]
    Dispatcher --> Hub["In-process WebSocket hub"]
    Hub -->|"Alert event JSON"| Browser
```

In local development, Vite proxies `/api` to the Go server and strips that
prefix, while `/ws` is proxied with WebSocket upgrades. In the Compose setup,
Nginx serves the production frontend and proxies the same paths to the backend.
The API itself is not published on a host port in Compose; the frontend is
published on loopback.

### Location update flow

1. The browser submits a vehicle ID, latitude, longitude, and ISO 8601
   timestamp to `POST /vehicles/location`.
2. The handler validates the request and applies the location-update rate
   limit. The service passes the validated input to the repository.
3. The repository takes a transaction-scoped advisory lock for the vehicle,
   stores the location, checks active geofence polygons with PostGIS, and
   compares the result with the prior membership state.
4. It writes any entry/exit violations and matching alert rows in the same
   transaction as the membership and location update. The transaction commits
   before alert delivery is signalled.
5. The dispatcher reads committed, undelivered alert rows and the hub sends
   their JSON payloads to connected WebSocket clients. Alert history remains
   available through the REST API.

## Repository structure

```text
.
├── backend/
│   ├── cmd/
│   │   ├── demo/                 # Additive REST/WebSocket demo client
│   │   └── server/               # API entry point and route registration
│   ├── internal/
│   │   ├── alert/                # Rule, history, and dispatch logic
│   │   ├── auth/                 # Session and origin checks
│   │   ├── config/               # Environment configuration
│   │   ├── database/             # PostgreSQL connection pool
│   │   ├── geofence/
│   │   ├── handlers/
│   │   ├── models/
│   │   ├── ratelimit/
│   │   ├── repository/
│   │   ├── vehicle/
│   │   ├── violation/
│   │   └── websocket/
│   ├── migrations/
│   ├── tests/                    # API and PostGIS integration tests
│   ├── Dockerfile
│   ├── go.mod
│   └── start-backend.ps1
├── frontend/
│   ├── src/
│   │   ├── api/
│   │   ├── components/
│   │   ├── contexts/
│   │   ├── hooks/
│   │   ├── layouts/
│   │   ├── pages/
│   │   ├── types/
│   │   └── utils/
│   ├── public/
│   ├── artifacts/ui-review/
│   ├── Dockerfile
│   ├── nginx.conf
│   ├── package.json
│   ├── package-lock.json
│   ├── vite.config.ts
│   └── start-frontend.ps1
├── .env.example
├── docker-compose.yml
├── SETUP.md
└── README.md
```

The root also contains `.dockerignore`, `.gitignore`, and the assignment Prep
Guide. The frontend source includes the six application pages and shared API,
authentication, data, theme, and WebSocket contexts.

## Getting started

For complete environment setup, database-role provisioning, authentication
configuration, API smoke checks, and troubleshooting, see [SETUP.md](./SETUP.md).
Do not overwrite an existing local `.env`; `.env.example` contains placeholders,
not ready-to-use credentials.

### Prerequisites

- Windows PowerShell for the included launcher scripts.
- Go 1.25 or newer.
- Node.js 20.19+ or 22.12+ with npm for the Vite 8 toolchain.
- PostgreSQL with PostGIS available for a direct local backend run, or Docker
  Desktop with Docker Compose for the containerized stack.
- A configured runtime database URL and authentication settings. See
  [SETUP.md](./SETUP.md); never commit local secrets.

### Local development

Ensure the local PostgreSQL/PostGIS database is ready and the root `.env` is
configured as described in [SETUP.md](./SETUP.md). Open two PowerShell
terminals at the repository root.

Terminal 1 — backend:

```powershell
.\backend\start-backend.ps1
```

Terminal 2 — frontend:

```powershell
.\frontend\start-frontend.ps1
```

The backend launcher verifies Go modules and performs a read-only database
readiness check. The frontend launcher checks the installed dependencies and
uses `npm ci` only when needed. Both scripts resolve paths relative to their
own locations and bind to loopback.

- Frontend: <http://127.0.0.1:5173>
- Backend: <http://127.0.0.1:8080>
- Backend liveness: <http://127.0.0.1:8080/health>
- Backend readiness: <http://127.0.0.1:8080/ready>

Open the frontend and sign in with the operator credentials configured in the
local environment. The application does not provide a default password. Press
**Ctrl+C** in each terminal to stop its server.

### Docker Compose

The Compose stack includes PostgreSQL/PostGIS, the Go API, and the Nginx-served
React build. On a clean clone, copy `.env.example` to `.env` (do not overwrite
an existing `.env`), replace the placeholder credentials and secrets, and run
from the repository root:

```powershell
if (-not (Test-Path .env)) { Copy-Item .env.example .env }
docker-compose up -d --build
docker compose ps
```

`POSTGRES_ADMIN_USER` (default `mapup`) initializes PostgreSQL and `mapup_app`
is the restricted backend account. Keep `POSTGRES_APP_PASSWORD` identical to
the password component in both `DATABASE_URL` values. The administrator must
not be `mapup_app`: PostgreSQL's initdb bootstrap role is an immutable
superuser and database owner. The legacy `POSTGRES_USER` setting in `.env` is
ignored by Compose; set `POSTGRES_ADMIN_USER` instead. The example URLs
interpolate `POSTGRES_APP_PASSWORD` to keep runtime credentials aligned. A
fresh volume automatically runs PostGIS, the four ordered migrations, the
restricted role/grants, and secure password setup; subsequent startups skip
all initialization scripts and do not rotate credentials. The backend
connects to `postgres:5432` inside Compose. PostgreSQL is published only on
`127.0.0.1:${POSTGRES_HOST_PORT:-5433}`; set `POSTGRES_HOST_PORT=5434` if the
default host port is occupied, and update the direct-run `DATABASE_URL` port
accordingly. `DATABASE_URL_DOCKER` remains on `postgres:5432`.

Open <http://127.0.0.1:8081> and sign in using the configured operator
credentials. The frontend proxy routes `/api/*` and `/ws/*`. See
[SETUP.md](./SETUP.md) for credential encoding, health checks, troubleshooting,
and existing-volume migration or repair. Do not use `docker compose down -v`
on a database whose data must be retained.

## How geofencing works

- Geofences are closed polygons stored as `geometry(Polygon, 4326)`. Creation
  requires at least four coordinate pairs (at least three unique vertices plus
  the closing point), matching first and last points, valid coordinate ranges,
  and one of `delivery_zone`, `restricted_zone`, `toll_zone`, or `customer_area`.
- The API represents each point as `[latitude, longitude]`. PostGIS geometry
  uses X/Y order, so the repository converts each pair to
  `[longitude, latitude]` when building the polygon.
- On a location update, the repository evaluates active geofences using
  `ST_Covers`. A point on a polygon boundary therefore counts as inside.
- The first location report records current membership but emits no entry or
  exit transition. Later reports compare prior membership with the new
  position: outside → inside is an entry; inside → outside is an exit.
- Remaining inside or outside does not create another transition. Violations
  are written for membership transitions; generated alerts are written only
  when an active rule matches that transition and vehicle.

## Vehicle movement demonstration

Use the **Geofences** page to draw and save a polygon, then use **Vehicles** to
register a vehicle. In **Alerts**, create an entry/exit rule for that geofence
and vehicle, or choose all vehicles. On **Tracking**, report an initial
location outside the polygon, then select a point inside, submit it, and
submit a point outside. The initial report establishes the baseline; the
subsequent transitions create history records and matching alert events. Keep
the **Alerts** page or another authenticated browser session open to see live
notifications.

The map-click control fills the location form with a selected coordinate; it
simulates a GPS report and does not move a physical vehicle. Real tracking
hardware would periodically send its GPS coordinates to the same
`POST /vehicles/location` endpoint.

## API documentation

The backend listens at `http://127.0.0.1:8080` in local development. The
Compose frontend proxy is available at `http://127.0.0.1:8081`; prefix backend
REST paths with `/api` when calling through that proxy (for example,
`/api/geofences`). Direct backend calls use the paths shown below without
`/api`.

`POST /auth/login`, `GET /auth/session`, and `POST /auth/logout` are public
authentication routes. `POST /auth/ws-ticket` requires an active session.
Health and readiness routes are public. Every business REST endpoint requires
the session cookie. The current frontend uses proof-of-possession tickets for
`/ws/alerts`; the backend retains cookie authentication as a local fallback.
All REST responses, including errors, contain a string-valued `time_ns` field.

| Method | Path | Authentication | Description |
| --- | --- | --- | --- |
| `POST` | `/auth/login` | Public | Validate configured operator credentials and set the session cookie. |
| `GET` | `/auth/session` | Public | Report whether the request has a valid session. |
| `POST` | `/auth/logout` | Public | Revoke the current session, its unused tickets, and its active WebSocket connections; clear the cookie. |
| `POST` | `/auth/ws-ticket` | Required | Issue a short-lived ticket and challenge bound to the session and supplied P-256 public key. |
| `POST` | `/geofences` | Required | Create a validated polygon geofence. |
| `GET` | `/geofences` | Required | List geofences; optional `category` filter. |
| `POST` | `/vehicles` | Required | Register a vehicle. |
| `GET` | `/vehicles` | Required | List vehicles with latest location and current geofence membership. |
| `POST` | `/vehicles/location` | Required | Save a location and evaluate geofence transitions. |
| `GET` | `/vehicles/location/{vehicle_id}` | Required | Get a vehicle's latest location and current membership. |
| `POST` | `/alerts/configure` | Required | Create a rule for a geofence and optional vehicle. |
| `GET` | `/alerts` | Required | List configured rules; optional geofence, vehicle, and event-type filters. |
| `GET` | `/alerts/history` | Required | List persisted generated alerts with filters and pagination. |
| `PATCH` | `/alerts/{alert_id}/status` | Required | Activate or deactivate a rule by changing only its status. |
| `GET` | `/violations/history` | Required | List persisted entry/exit transitions with filters and pagination. |
| `GET` | `/health` | Public | Liveness response. |
| `GET` | `/ready` | Public | Readiness response that checks database connectivity. |
| `GET` | `/ws/alerts` (WebSocket) | Required | Receive matching persisted alert events. |

### Request and response examples

Create a geofence. Coordinate pairs are `[latitude, longitude]`; the closing
pair must equal the first:

```http
POST /geofences
Content-Type: application/json

{
  "name": "Demo delivery area",
  "description": "A sample polygon for local testing",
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

The creation response is `201 Created`:

```json
{
  "id": "geo_<generated-uuid>",
  "name": "Demo delivery area",
  "status": "active",
  "time_ns": "123456"
}
```

Register a vehicle; all four fields are required:

```http
POST /vehicles
Content-Type: application/json

{
  "vehicle_number": "DEMO-TRUCK-01",
  "driver_name": "Demo Driver",
  "vehicle_type": "truck",
  "phone": "+10000000000"
}
```

Report a location using the IDs returned by the create requests. The timestamp
must be ISO 8601/RFC 3339 with a timezone:

```http
POST /vehicles/location
Content-Type: application/json

{
  "vehicle_id": "veh_<generated-uuid>",
  "latitude": 12.9716,
  "longitude": 77.5946,
  "timestamp": "2026-11-12T10:00:00Z"
}
```

The response includes the vehicle ID, `location_updated`, its current
geofences, and `time_ns`. The exact response fields are:

```json
{
  "vehicle_id": "veh_<generated-uuid>",
  "location_updated": true,
  "current_geofences": [
    {
      "geofence_id": "geo_<generated-uuid>",
      "geofence_name": "Demo delivery area",
      "status": "inside"
    }
  ],
  "time_ns": "123456"
}
```

Configure a rule with `event_type` set to `entry`, `exit`, or `both`. Omit
`vehicle_id` to apply the rule to all vehicles:

```http
POST /alerts/configure
Content-Type: application/json

{
  "geofence_id": "geo_<generated-uuid>",
  "vehicle_id": "veh_<generated-uuid>",
  "event_type": "both"
}
```

The configured-rule response contains `alert_id`, `geofence_id`, nullable
`vehicle_id`, `event_type`, `status`, and `time_ns`. `GET /alerts` returns these
configured rules; it is distinct from generated-event history at
`GET /alerts/history`. Rule status updates accept only
`{"status":"active"}` or `{"status":"inactive"}` and return
`alert_id`, `status`, and `time_ns`.

Both history endpoints accept optional vehicle/geofence IDs, ISO 8601
`start_date` and `end_date`, `page`, and `limit`. Alert history also accepts
`event_type=entry|exit`. Date boundaries are inclusive; results are newest
first with a deterministic ID tie-breaker. Pagination defaults to page `1`
and limit `50`; the maximum limit is `500`. Invalid filters return `400`.

`GET /alerts/history` returns `alerts`, `total_count`, `page`, `limit`,
`total_pages`, `has_previous`, `has_next`, and `time_ns`. Its event records
contain `event_id`, `event_type`, `timestamp`, nested `vehicle`, `geofence`,
and `location` objects. `GET /violations/history` has the same pagination
metadata and returns a `violations` array; it supports vehicle, geofence, and
date filters but no event-type filter.

The WebSocket alert payload contains `event_id`, `event_type`, `timestamp`,
`vehicle` (`vehicle_id`, `vehicle_number`, `driver_name`), `geofence`
(`geofence_id`, `geofence_name`, `category`), and `location` (`latitude`,
`longitude`). In the Vercel/Render deployment, REST uses the same-origin
`/api` rewrite and direct WSS uses a short-lived, single-use ticket obtained
through the authenticated API. Local development can still authenticate
WebSockets with the session cookie through the backend's compatibility
fallback; the current frontend uses proof-of-possession tickets in both
development and production.

For login and authenticated API smoke-check commands, see
[Authentication/API smoke checks in SETUP.md](./SETUP.md#authenticationapi-smoke-checks).

## Database design

The numbered migrations enable PostGIS, create the application schema, and
add persistent authentication sessions. Migrations are administrative
operations; the backend uses a restricted
runtime role. `geofences.polygon` is an SRID 4326 PostGIS polygon with a GiST
index, and the schema also indexes categories, vehicle location history,
membership lookups, and event-history lookups.

| Table | Responsibility |
| --- | --- |
| `geofences` | Polygon geometry, category, descriptive fields, and status. |
| `vehicles` | Registered vehicle and driver information. |
| `vehicle_locations` | Timestamped latitude/longitude reports. |
| `vehicle_geofence_states` | Current inside/outside membership for each vehicle/geofence pair. |
| `alert_rules` | Active/inactive event matching rules, optionally scoped to a vehicle. |
| `violations` | Durable entry/exit transition records. |
| `alerts` | Durable generated alert payloads and delivery timestamps. |

```mermaid
erDiagram
    GEOFENCES ||--o{ VEHICLE_GEOFENCE_STATES : evaluates
    VEHICLES ||--o{ VEHICLE_GEOFENCE_STATES : has
    VEHICLES ||--o{ VEHICLE_LOCATIONS : reports
    GEOFENCES ||--o{ ALERT_RULES : monitors
    VEHICLES o|--o{ ALERT_RULES : optionally_scopes
    ALERT_RULES ||--o{ ALERTS : matches
    VEHICLES ||--o{ ALERTS : generates
    GEOFENCES ||--o{ ALERTS : occurs_in
    VEHICLES ||--o{ VIOLATIONS : transitions
    GEOFENCES ||--o{ VIOLATIONS : boundary

    GEOFENCES {
        text id PK
        text category
        geometry polygon
        timestamptz created_at
    }
    VEHICLES {
        text id PK
        text vehicle_number UK
        text driver_name
    }
    VEHICLE_LOCATIONS {
        text id PK
        text vehicle_id FK
        double latitude
        double longitude
        timestamptz timestamp
    }
    VEHICLE_GEOFENCE_STATES {
        text vehicle_id PK, FK
        text geofence_id PK, FK
        boolean is_inside
        timestamptz updated_at
    }
    ALERT_RULES {
        text id PK
        text geofence_id FK
        text vehicle_id FK
        text event_type
        text status
    }
    ALERTS {
        text id PK
        text alert_rule_id FK
        text vehicle_id FK
        text geofence_id FK
        jsonb payload_json
        timestamptz delivered_at
    }
    VIOLATIONS {
        text id PK
        text vehicle_id FK
        text geofence_id FK
        text event_type
        timestamptz timestamp
    }
```

## Testing and quality

Run backend checks from `backend/`:

```powershell
go test ./... -count=1
go vet ./...
go build ./...
```

Run frontend checks from `frontend/`:

```powershell
npm ci
npm test
npm run lint
node ./node_modules/typescript/bin/tsc -b --pretty false
npm run build
```

The production build includes the TypeScript project build. PostGIS integration
tests require `TEST_DATABASE_URL` and `TEST_DATABASE_ADMIN_URL` pointing to the
same **disposable test database**. Those tests create fixtures and some
intentionally exercise database failures; never point them at a development
or production database. See [SETUP.md](./SETUP.md) for test-database setup.
No test-pass count is asserted here; run the commands against the checkout you
intend to submit.

## Security and design decisions

- The backend reads `AUTH_USERNAME`, `AUTH_PASSWORD`, `AUTH_SECRET`, and
  `AUTH_COOKIE_SECURE` from its environment. `AUTH_SECRET` must be at least
  32 bytes. Login sets an eight-hour HMAC-SHA256 signed expiry cookie named
  `mapup_session`; it is `HttpOnly`, `SameSite=Strict`, and `Secure` is
  configurable. The cookie is a custom signed token, not a JWT. The backend
  stores only the SHA-256 token fingerprint, creation/expiry timestamps, and
  revocation timestamp in `auth_sessions`; database failures fail closed.
- Logout persistently revokes the session, so replayed cookies remain rejected
  after a backend restart. Expired session records are cleaned at startup and
  periodically. Migration `004_auth_sessions.sql` must be applied by an
  administrative database role before deploying the session-aware backend;
  the restricted runtime role receives only SELECT/INSERT and execution of
  narrowly scoped revoke/cleanup functions.
- This is a single configured operator account, not a multi-user identity or
  role system. Credentials and signing secrets must be supplied by local
  environment configuration or a deployment secret store; no real secret
  belongs in Git.
- Health and readiness are public. Production REST traffic must pass through
  the Vercel proxy, whose request-time secret, exact frontend Origin, and
  expected Render host are validated by the backend. The direct WebSocket
  handshake requires a single-use ticket bound to the issuing session and an
  exact allowlisted Origin; local development retains session-cookie fallback.
  Authenticated responses are marked `private, no-store`.
- WebSocket ticket requests require an authenticated session and an ephemeral
  browser-generated P-256 key pair. The browser sends the uncompressed public
  key (base64url) and retains the non-extractable private key only in memory.
  The backend returns a random, single-use ticket and challenge with
  `Cache-Control: no-store`; it stores ticket/challenge hashes, the public key,
  the issuing session fingerprint, and expiry in process memory. The browser
  signs the 32 challenge bytes using ECDSA P-256 with SHA-256; the signature is
  base64url-encoded IEEE P1363 `r || s` (64 bytes) and sent with the ticket and
  challenge as WebSocket subprotocols. The backend verifies proof before
  atomically consuming the ticket. New keys and tickets are created for every
  reconnect. Logout revokes outstanding tickets and closes active sockets;
  sockets also close at session expiry.
- Ticket storage, WebSocket fan-out, and live socket revocation remain
  process-local and require a single backend instance. Persistent REST session
  revocation survives restarts, but horizontal scaling requires shared ticket
  storage and cross-instance socket/event coordination. Login has no dedicated
  rate-limit. The configured password is held as a SHA-256 digest in memory
  for constant-time comparison; it is not a salted, deliberately slow
  password hash such as bcrypt or Argon2.
- The application runtime database role is intended to be restricted and
  separate from the administrative migration role. Alert-rule status changes
  use a column-scoped `UPDATE(status)` grant rather than table-wide `UPDATE`.
  See [SETUP.md](./SETUP.md) for provisioning and grant details.
- Location updates use a per-vehicle transaction advisory lock and commit
  location, membership, violations, and alert rows atomically. The location
  rate limiter is a fixed-window counter shared by the backend process, not a
  per-client limit. The limiter and WebSocket hub are in-process; multi-instance
  deployments need shared rate limiting and cross-instance event distribution.
- Alert dispatch is asynchronous after commit and relies on persisted pending
  rows. A slow client can cause a pending event to be retried after other
  clients already received it. The browser suppresses duplicate `event_id`
  values in memory for up to 500 IDs, but this is not durable acknowledgement,
  replay, or exactly-once delivery; a reload or later retry can show a duplicate.
  Reconnection alone does not replay events already marked delivered.

Run the current deployment as a single backend instance. Horizontal scaling
requires shared rate limiting, coordinated pending-alert claims, and
cross-instance event distribution. Durable per-client recovery would also
require an acknowledgement or replay/cursor protocol.

These are assessment-scale design choices, not a claim of production
readiness. Review the security and scaling limitations before any public
deployment.

## Deployment

The supported deployment artifact in this repository is the local Docker
Compose stack. It builds the Go API and frontend locally, keeps PostgreSQL in
Compose with the `postgres_data` named volume, serves the React build with
Nginx, and routes REST and WebSocket traffic to the backend. Compose binds the
frontend and database ports to loopback by default; it does not publish an
image or deploy the service.

| Submission item | Current value |
| --- | --- |
| Frontend deployment | Not deployed — `<FRONTEND_HTTPS_URL>` |
| Backend deployment | Not deployed — `<BACKEND_HTTPS_URL>` |
| Backend Docker Hub image | Published — `yashuyouwaraj/mapup-geofencing-backend:v1.0.0` |

### Docker Hub – Backend Image

The backend Docker image is publicly available on Docker Hub.

- **Repository:** `yashuyouwaraj/mapup-geofencing-backend`
- **Version:** `v1.0.0`
- **Pull command:**

```
docker pull yashuyouwaraj/mapup-geofencing-backend:v1.0.0
```

Before hosting, configure secrets through the platform, set
`AUTH_COOKIE_SECURE=true`, and follow the Vercel/Render proxy and WebSocket
ticket configuration in [SETUP.md](./SETUP.md#vercel-frontend-with-render-backend).
Use verified TLS for remote PostgreSQL and do not expose an HTTP deployment
publicly.

The assignment also requires a private GitHub repository, nine specified
collaborators, image publication, backend and frontend deployments, and Google
Form submission. Verify and complete those external steps manually; this
README does not claim that they have been done. The collaborator list and
submission checklist are in [SETUP.md](./SETUP.md).

## Demo video

**Status: not recorded or uploaded.** Add the real 30–45 minute assessment
video URL here after recording it and verifying its sharing permissions:

`<DEMO_VIDEO_URL>`

A useful outline is a 10–12 minute product walkthrough, a 12–18 minute
architecture/code walkthrough, and a 10–15 minute discussion of trade-offs,
limitations, and next steps.

## Future improvements

- Add individual users, roles, password hashing, login throttling, and
  revocable server-side sessions.
- Replace process-local rate limiting and WebSocket fan-out with shared
  infrastructure for multiple API replicas.
- Add durable WebSocket replay/acknowledgement semantics and operational
  metrics.
- Add pagination or bounded queries to geofence, vehicle, and configured-rule
  lists, and evaluate spatial-query plans as data volume grows.
- Integrate a real GPS telemetry source and deployment-specific observability,
  secret management, and TLS configuration.
