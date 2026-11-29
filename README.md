# Time Tells

Build timelines (events with a date, text and an optional image) in a small admin area,
and share each one as a public, vertically scrolling page at `/t/<slug>`.

- `backend/`: Go (chi, pgx), login via OIDC, JSON API under `/api`, serves the built SPA when `STATIC_DIR` is set.
- `frontend/`: Vue 3 + Vite single-page app.
- `compose.yml`: Postgres and Dex (a dev-only OIDC provider).

## Prerequisites

- Go 1.27+
- Node.js 22+ and npm
- Docker with Compose (for Postgres and Dex)

## Dev quick start

```sh
# 1. Postgres + Dex
docker compose up -d
```

If port 5432 is already taken on your machine, pick another host port and use it in `DATABASE_URL`:

```sh
POSTGRES_PORT=5433 docker compose up -d
export DATABASE_URL='postgres://timetells:timetells@localhost:5433/timetells?sslmode=disable'
```

```sh
# 2. Backend on :8080 (applies the schema on start)
cd backend
APP_URL=http://localhost:5173 go run ./cmd/server

# 3. Frontend on :5173 (proxies /api and /auth to :8080)
cd frontend
npm install
npm run dev
```

Open http://localhost:5173/create and log in with the dev user **admin@example.com** / **password**.

Without the Vite dev server: build the SPA and let the backend serve it on :8080.

```sh
(cd frontend && npm run build)
cd backend && STATIC_DIR=../frontend/dist go run ./cmd/server
# open http://localhost:8080
```

Checks:

```sh
(cd backend && go vet ./... && go test ./...)
(cd frontend && npx vue-tsc --noEmit && npx vitest run)
```

## Environment variables (backend)

All have dev defaults that match `compose.yml`; see `.env.example`.

| Variable | Default | Meaning |
|---|---|---|
| `DATABASE_URL` | `postgres://timetells:timetells@localhost:5432/timetells?sslmode=disable` | Postgres connection string |
| `LISTEN_ADDR` | `:8080` | HTTP listen address |
| `APP_URL` | `http://localhost:8080` | Public base URL. OIDC redirect is `APP_URL/auth/callback`; after login the user lands on `APP_URL/create`. Use `http://localhost:5173` with the Vite dev server. `https://` turns on secure cookies. |
| `OIDC_ISSUER` | `http://localhost:5556/dex` | OIDC issuer URL |
| `OIDC_CLIENT_ID` | `time-tells` | OIDC client id |
| `OIDC_CLIENT_SECRET` | `dev-secret` | OIDC client secret |
| `SESSION_SECRET` | dev placeholder | Signs session cookies, at least 32 characters (`openssl rand -hex 32`) |
| `ALLOWED_EMAILS` | empty | Comma-separated emails that may log in (case-insensitive; the ID token must have `email_verified: true`). Empty: every account of the provider (WARN at startup with `https://`) |
| `STATIC_DIR` | empty | Directory of the built SPA; when set, it is served with `index.html` fallback |

`POSTGRES_PORT` (default `5432`) is only read by `compose.yml`: the host port for Postgres.

## Production notes

- Use a real OIDC provider. Register a client with the redirect URI `APP_URL/auth/callback`
  (e.g. `https://timeline.example.com/auth/callback`) and set `OIDC_ISSUER`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`.
  Also allow the post-logout redirect URI `APP_URL/`: "Log out" ends the provider session too, when the provider
  has an `end_session_endpoint`.
- Set `SESSION_SECRET` to a random value of 32+ characters. Changing it logs everyone out.
- Serve over HTTPS and set `APP_URL` to the `https://` address.
- Set `ALLOWED_EMAILS` when the provider has accounts that should not use the app; otherwise any user who can log in
  at the provider can create timelines. Each user sees and edits only their own.
- Kubernetes: see `helm/README.md`.
- Images are stored in Postgres (`images` table), so the database backup covers them.
  Images are not deleted when an event or timeline is deleted.
- Every stored image (PNG, JPEG, WebP) is re-encoded: metadata such as EXIF/GPS is removed, the EXIF rotation is applied
  and the long edge is at most 1600 px (max 30 megapixels in). GIFs are kept as they are (animation). Images stored
  before this are cleaned once in the background at startup.
- Event images come from a file upload, a pasted image (Ctrl/Cmd+V in the event form), or a URL
  (`POST /api/admin/images/from-url`, `{"url": "https://..."}`): the server downloads and stores a copy,
  max 10 MB, at most 3 redirects, and refuses private, loopback and link-local addresses (checked at connect time).

## MCP

`APP_URL/mcp` is an MCP server (Streamable HTTP, stateless, so any number of replicas works). Add it in Claude as a
custom connector; every request needs an OAuth bearer token, and each user works only on their own timelines.
Tools: `list_timelines`, `get_timeline`, `create_timeline`, `update_timeline`, `delete_timeline`, `add_event`,
`update_event`, `delete_event`, `upload_image_from_url`, `upload_image` (base64). Updates are partial: omitted fields
keep their value.

### OAuth

The app is its own OAuth 2.1 authorization server for MCP clients (authorization code + PKCE S256 only).

- Discovery: `/.well-known/oauth-authorization-server` (also at `/.well-known/openid-configuration`),
  `/.well-known/oauth-protected-resource` and `/.well-known/oauth-protected-resource/mcp`.
- `POST /oauth/register`: dynamic client registration (RFC 7591). **It is open**: anyone can register a client.
  Redirect URIs must be `https://…` or `http://localhost|127.0.0.1|[::1]` (any port). A client is useless without a
  user's consent, and users must log in (and pass `ALLOWED_EMAILS`) to give it.
- `GET/POST /oauth/authorize`: login via OIDC if needed, then a consent page (Allow / Cancel).
- `POST /oauth/token` (`authorization_code`, `refresh_token`), `POST /oauth/revoke` (RFC 7009).
- Lifetimes: code 10 min (single use), access token 1 h, refresh token 30 days, rotated on every use. Reusing a code
  or an old refresh token revokes the whole connection. Only SHA-256 hashes of codes, tokens and secrets are stored.
- Users see and revoke their connections via `GET/DELETE /api/admin/connections[/{id}]`.

## Container image

```sh
docker build -t time-tells:dev .
docker run --rm -p 8080:8080 \
  -e DATABASE_URL='postgres://USER:PASS@DBHOST:5432/timetells?sslmode=require' \
  -e APP_URL=https://timeline.example.com \
  -e OIDC_ISSUER=https://login.example.com \
  -e OIDC_CLIENT_ID=time-tells \
  -e OIDC_CLIENT_SECRET=... \
  -e SESSION_SECRET="$(openssl rand -hex 32)" \
  time-tells:dev
```

The image runs as a non-root user, serves the SPA from `/app/dist` and listens on 8080 (`GET /healthz` returns 204).

To try the image locally against the compose Postgres and Dex, use the `app` profile:

```sh
docker compose --profile app up -d --build   # add POSTGRES_PORT=5433 in front if you use it
# open http://localhost:8081/create, log in as admin@example.com / password
docker compose --profile app rm -sf app      # stop only the app
```

The app container shares Dex's network (`network_mode: service:dex`), so `http://localhost:5556/dex`
is the same issuer for the app and for your browser. That is why the app listens on port 8081,
published by the `dex` service. Plain `docker compose up -d` still starts only Postgres and Dex.
