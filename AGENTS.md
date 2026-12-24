# AGENTS.md

## Project Structure

Monorepo with a Go backend and a React frontend.

- `server/` — Go backend. Entry: `server/main.go` → built to `server/dist/version-monitor`
  - `server/internal/store/` — SQLite storage (modernc.org/sqlite), schema init/migrations, settings seeding
  - `server/internal/api/` — HTTP handlers, auth middleware, static SPA serving
  - `server/internal/scheduler/` — cron scheduling (robfig/cron)
  - `server/internal/github/` — GitHub REST API client
  - `server/internal/notification/` — webhook, ntfy, VoceChat notifications
- `client/` — React 19 + Vite 8 + Tailwind 4 frontend. Entry: `client/src/main.tsx`
- `data/` — SQLite database file (`version-monitor.db`), gitignored

## Commands

```bash
# Install frontend dependencies (npm workspaces, dependencies hoisted to root node_modules)
npm install

# Development (from root)
npm run dev        # concurrently starts Go server (:3000) and client (:5173)

# Build (from root)
npm run build      # builds server (go build), then client (tsc -b && vite build)

# Production (from root)
npm run start      # runs ./server/dist/version-monitor

# Server only
cd server && go run .                          # starts Go server on :3000
cd server && go build -o dist/version-monitor .
cd server && go vet ./...

# Client only
cd client && npm run dev          # vite
cd client && npm run build        # tsc -b && vite build
cd client && npm run lint         # eslint
```

No root-level lint or test commands exist. Only `client/` has a `lint` script.

## Architecture

- API routes: `server/internal/api/` (`auth.go`, `repos.go`, `settings.go`, `misc.go`)
- Background scheduler: `server/internal/scheduler/scheduler.go` (robfig/cron)
- GitHub API: `server/internal/github/github.go` (net/http)
- Notifications: `server/internal/notification/notification.go` (webhook, ntfy, VoceChat, ServerChan Max)
- Database: `server/internal/store/store.go` (schema, migrations, settings seeding)
- Client state: Zustand stores in `client/src/stores/`
- UI: shadcn/ui components in `client/src/components/ui/`
- i18n: `client/src/i18n/`

## Gotchas

- **SQLite driver is pure Go** (`modernc.org/sqlite`): builds with `CGO_ENABLED=0` and cross-compiles without a C toolchain.
- **DB path is relative to the working directory** (`data/version-monitor.db`), overridable with `DATA_DIR`. Docker runs with `WORKDIR /app` and mounts `./data:/app/data`; `npm run dev` and `npm start` run from `server/`, so the DB lives at `server/data/version-monitor.db`.
- **Schema and default settings live in `Store.Initialize()`** (`server/internal/store/store.go`); keep the `CREATE TABLE` statements, migrations and default settings list in sync when changing tables.
- **Frontend still needs Node to build**; the Go runtime only serves the compiled `client/dist`.
- **npm workspaces**: `client/` is the only workspace; dependencies are hoisted to root `node_modules/`; run `npm install` only at the repo root. `overrides` must be declared in the root `package.json` (workspace-level fields are ignored). The Dockerfile runs a single root `npm ci` and builds the client in its own stage.
- **Server build**: `go.mod` targets Go 1.26+; Docker build stage uses `golang:1.27-alpine` with `GOPROXY` defaulting to `https://proxy.golang.org,direct` (override with `--build-arg GOPROXY=...`). The client stage accepts `NPM_REGISTRY` (default `https://registry.npmjs.org/`). Builder stages run on `$BUILDPLATFORM` and the server is cross-compiled via `TARGETOS`/`TARGETARCH`, so ARM images can be built with `docker buildx build --platform linux/arm64` without emulating the frontend/Go build.
- **Version**: `GET /api/status` reads `version` from root `package.json` at startup (can override with `-ldflags "-X main.version=x.y.z"`).
- **Client tsconfig**: `noUnusedLocals` and `noUnusedParameters` are strict. Unused imports will fail the build.
- **Client path alias**: `@/` maps to `client/src/` (configured in both `vite.config.ts` and `tsconfig.json`).
- **Vite proxy**: client dev server proxies `/api` to `http://localhost:3000`.

## CI/CD

GitHub Actions workflow (`.github/workflows/docker-publish.yml`) builds and pushes a Docker image to `ghcr.io` on tag push (`v*`). Tag format: `v1.0.0`.

## Git Commit Template

```txt
feat xxx
- feature A
- B

fix xxx

...
```

Do not add semicolons after `feat`,`fix`
