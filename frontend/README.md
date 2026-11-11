# MapUp Fleet Operations frontend

React, TypeScript, Vite, Material UI, Leaflet, and Recharts client for the MapUp Go API.

## Development

1. Start PostgreSQL from the repository root with `docker compose up -d postgres`.
2. From `backend/`, start the API with `go run ./cmd/server`. It listens on port `8080`; `GET /health` checks process liveness and `GET /ready` checks database readiness.
3. Copy `.env.example` to `.env.local` if you need to change the API or proxy target.
4. From `frontend/`, run:

```sh
npm install
npm run dev
```

By default, Vite proxies `/api/*` to `http://127.0.0.1:8080/*` and `/ws/*` to the same backend. This avoids browser CORS restrictions in development.

## Configuration

- `VITE_API_BASE_URL`: REST API base URL. Defaults to `/api`, which is rewritten by the development proxy. For a deployed frontend, configure same-origin routing for `/api` and `/ws/alerts`, or set this to the backend's absolute API origin.
- `VITE_DEV_PROXY_TARGET`: backend origin used by Vite's development proxy. Defaults to `http://127.0.0.1:8080`.

The WebSocket client connects to `/ws/alerts` on the configured API host (or current origin for a relative API base). Production deployments should route that WebSocket path to the Go service. The current backend does not enable cross-origin REST requests, so production should use a same-origin reverse proxy; a directly cross-origin `VITE_API_BASE_URL` requires separately enabling CORS on the backend.

The frontend marks the API online only when `GET /ready` succeeds. Transient
REST GET failures are retried twice with increasing delays; readiness checks
back off up to 30 seconds while offline. When readiness recovers, the active
page reloads its API data. WebSocket reconnection remains independently
managed.

## Scripts

```sh
npm run dev       # Vite development server
npm run lint      # oxlint
npm run test      # Vitest unit tests
npm run build     # TypeScript project checks and production build
npm run preview   # Serve the production build locally
```

## Data notes

- Vehicle locations are read from the location endpoint and refreshed every 15 seconds. Alert events do not update map positions.
- `GET /alerts` contains configured rules. Generated alerts are shown separately and only for the current browser session because the API does not expose a generated-alert history endpoint.
- Dashboard alert activity reflects events received over the current WebSocket session. Violation charts use the latest 500 records returned by the history API, not an unbounded total.
