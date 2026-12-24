# Version Monitor

[![GHCR](https://img.shields.io/badge/GHCR-ghcr.io/pdone/version--monitor-2496ED?logo=github)](https://ghcr.io/pdone/version-monitor)
[![Docker Hub](https://img.shields.io/badge/Docker%20Hub-pdone/version--monitor-2496ED?logo=docker)](https://hub.docker.com/r/pdone/version-monitor)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

A web application to monitor GitHub repository releases. Get notified when new versions are available.

> [中文文档](https://github.com/pdone/version-monitor/blob/master/README.zh.md)

## Features

- Monitor GitHub repositories for new releases
- Global cron schedule & per-repo custom cron schedule
- Dark/Light/System theme support
- Multi-language support (English, 简体中文)
- Notifications via Webhook, ntfy, VoceChat, and ServerChan Max
- Independent enable switch for each notification channel (off by default)
- Custom HTTP method & headers for Webhook, ntfy, and VoceChat
- Message template with variable substitution
- Test notification sending
- Batch notification for global cron repos
- SQLite database for local storage
- Modern UI with shadcn/ui components
- Optional password protection for web interface
- About page displaying README documentation

## Screenshots

### Dashboard
![](https://cdn.awaw.cc/raw/pdone/static/master/img/project/version-monitor/1.png)

### Repositories
![](https://cdn.awaw.cc/raw/pdone/static/master/img/project/version-monitor/2.png)

### Settings
![](https://cdn.awaw.cc/raw/pdone/static/master/img/project/version-monitor/3.png)

> The screenshots in this document may not be updated in time, please refer to the actual effect

## Tech Stack

### Backend
- Go
- net/http
- modernc.org/sqlite (pure Go SQLite driver)
- robfig/cron
- GitHub REST API

### Frontend
- React 19 + TypeScript
- Vite
- Tailwind CSS + shadcn/ui
- Zustand
- React Router

## Getting Started

### Docker (Recommended)

1. Create a `docker-compose.yml` file:

```yaml
services:
  version-monitor:
    image: ghcr.io/pdone/version-monitor:latest
    container_name: version-monitor
    ports:
      - "3000:3000"
    volumes:
      - ./data:/app/data
    environment:
      - PORT=3000
    restart: unless-stopped
```

2. Start the service:

```bash
docker compose up -d
```

3. Open http://localhost:3000 in your browser

Environment variables:

| Variable | Description | Default |
|----------|-------------|---------|
| `PORT` | Server listen port | `3000` |
| `DATA_DIR` | SQLite database directory | `data` (`/app/data` in the container) |

### Docker Build from Source

```bash
git clone https://github.com/pdone/version-monitor.git
cd version-monitor
docker compose up -d --build
```

The build stage accepts `GOPROXY` (default: `https://proxy.golang.org,direct`) and `NPM_REGISTRY` (default: `https://registry.npmjs.org/`) build arguments. Both the frontend and Go builds run on the current build platform while the runtime stage uses the target architecture image, so ARM images can be cross-built directly:

```bash
docker buildx build --platform linux/arm64 -t version-monitor:arm64 .
```

### Manual Installation

#### Prerequisites

- Go 1.26+
- Node.js 22+
- npm

#### Steps

1. Install dependencies:
```bash
npm install
```

2. Start the development server:
```bash
# From root directory
npm run dev
```

This will start:
- Backend server on http://localhost:3000
- Frontend dev server on http://localhost:5173

#### Production Build

```bash
npm run build
npm start
```

Open http://localhost:3000 (the Go server serves both API and frontend static files)

## Usage

1. Open http://localhost:3000 (or http://localhost:5173 in dev mode)
2. Go to "Repositories" page and click "Add Repository"
3. Enter the GitHub owner and repository name
4. Configure the cron expression (default: use global schedule)
5. The app will automatically check for new releases

## Configuration

### GitHub Token (Optional)

To avoid rate limiting, you can add a GitHub Personal Access Token:

1. Go to Settings page
2. Enter your GitHub token
3. Click Save

### Authentication (Optional)

You can protect the web interface with a password:

1. Go to Settings page
2. Enter your access password
3. Click Save

When enabled, users must enter the password to access the interface. The authentication state is maintained by the backend via an HttpOnly cookie; if "Remember me" is checked, the cookie is kept for 30 days, otherwise it lasts for the current session only. Use `POST /api/auth/logout` to log out.

### Notifications

Configure one or more notification channels in Settings. Each channel has an independent enable switch (off by default for new installs; channels that were already configured on upgrade keep their enabled state). Notifications and tests are only sent for enabled channels:

- **Webhook**: Send HTTP request to a URL when new release is detected
- **ntfy**: Push notifications via ntfy.sh
- **VoceChat**: Send notifications to a VoceChat channel or user
- **ServerChan Max**: Push notifications via [Server酱 Max](https://doc.max.ft07.com/api/) using a `scx-<uid>-...` SendKey; the dedicated endpoint is resolved automatically and requests are authenticated with Bearer auth

Webhook, ntfy, and VoceChat support:
- Custom HTTP method (GET/POST)
- Custom request headers
- Custom message body template

ServerChan Max supports custom title/message templates and optional tags (separated by `|`, up to 10 tags).

#### Template Variables

| Variable | Description |
|----------|-------------|
| `{owner}` | Repository owner |
| `{repo}` | Repository name |
| `{repo_full}` | Full name (owner/repo) |
| `{latest_ver}` | Latest version |
| `{local_ver}` | Local version: uses the manually marked version first, falls back to the last checked version, or `N/A` if neither exists |
| `{release_url}` | Release URL |
| `{timestamp}` | ISO timestamp |

### Cron Schedule

- **Global cron**: Applies to all repos that use the global schedule (default: `0 2 * * *`, daily at 2 AM)
- **Per-repo cron**: Override for individual repos (default: `0 */6 * * *`, every 6 hours)

## Cron Expression Examples

| Expression | Description |
|------------|-------------|
| `0 */6 * * *` | Every 6 hours |
| `0 */12 * * *` | Every 12 hours |
| `0 0 * * *` | Every day at midnight |
| `0 2 * * *` | Every day at 2 AM (global default) |
| `0 9 * * 1` | Every Monday at 9 AM |
| `*/30 * * * *` | Every 30 minutes |

Use [crontab.guru](https://crontab.guru) for help with cron expressions.

## API Endpoints

### Repositories

| Method | Path | Description |
|--------|------|-------------|
| GET | /api/repos | List all repositories |
| GET | /api/repos/:id | Get a repository |
| POST | /api/repos | Add a repository |
| PUT | /api/repos/:id | Update repository settings |
| DELETE | /api/repos/:id | Remove a repository |
| POST | /api/repos/:id/mark-updated | Mark as updated |
| POST | /api/repos/:id/check | Trigger manual check |

### Settings

| Method | Path | Description |
|--------|------|-------------|
| GET | /api/settings | Get all settings |
| GET | /api/settings/defaults | Get default notification templates |
| PUT | /api/settings | Update settings |
| POST | /api/settings/test-notification | Send test notification |

### Authentication

| Method | Path | Description |
|--------|------|-------------|
| GET | /api/auth/check | Check if authentication is required |
| POST | /api/auth/verify | Verify password |
| POST | /api/auth/logout | Log out (clears the auth cookie) |

### About

| Method | Path | Description |
|--------|------|-------------|
| GET | /api/about | Get README content (supports `?lang=zh` for Chinese) |

### Status

| Method | Path | Description |
|--------|------|-------------|
| GET | /api/status | Server status |
| GET | /api/latest-version | Get the latest release version of the project |

## CI/CD

When a new tag is pushed (e.g., `v1.0.0`), GitHub Actions will automatically build and publish the Docker image to GitHub Container Registry (ghcr.io).

```bash
git tag v1.0.0
git push origin v1.0.0
```

## Core Logic

```
Add repository → fetch latest release → record both local_version and latest_version
    ↓
Scheduled polling (global cron / per-repo cron) → fetch latest release
    ↓
New version detected (differs from both local_version and the previous latest_version) → has_update = true + send one notification
    ↓
Subsequent checks for the same version do not notify again; latest_version is updated to the new version
    ↓
User clicks "Mark as updated" → local_version = latest_version → has_update = false
```

In notifications, `{local_ver}` uses the manually marked `local_version` first, falling back to the last checked `latest_version` when unmarked.

## License

MIT
