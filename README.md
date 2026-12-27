# GrabPic

[![Go](https://img.shields.io/badge/Go-1.26.4-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-17-4169E1?logo=postgresql&logoColor=white)](https://www.postgresql.org/)
[![Redis](https://img.shields.io/badge/Redis-7-DC382D?logo=redis&logoColor=white)](https://redis.io/)

Backend API for **GrabPic**, an event photo-sharing platform. Guests upload event photos directly to Cloudflare R2, while the server handles accounts, sessions, upload verification, asynchronous email delivery, and background jobs.

> [!NOTE]
> This repository currently contains the Go backend under [`backend/`](backend/). See [Current scope](#current-scope) for what is implemented and what is still in progress.

## Features

- Email/password registration, email verification, login, and logout via Authboss
- Redis-backed sessions using SCS and secure, `HttpOnly`, `SameSite=Lax` cookies
- Optional Google OAuth2 sign-in with CSRF state validation and safe post-login redirects
- Login tracking with new-device email alerts
- Transactional outbox for reliable asynchronous email delivery through Resend and Asynq
- Direct-to-Cloudflare R2 photo uploads using short-lived presigned URLs
- Upload confirmation with object metadata verification and copy to a final event key
- Event membership checks before uploads
- Background cleanup of stale pending uploads every 30 minutes
- Structured JSON logging, health/readiness checks, and graceful shutdown
- Dependencies vendored under `backend/vendor/`

## How it works

The API runs as a single Go process (`backend/cmd/api`) that hosts:

- A `chi` HTTP server with session, authentication, recovery, and compression middleware
- An outbox relay polling every 2 seconds and dispatching jobs to Asynq
- An Asynq worker (concurrency 10) for email delivery and scheduled tasks
- An Asynq scheduler running the stale photo sweep every 30 minutes

**Auth and email flow**

1. Registration stores the user with a 24-hour verification token and inserts a `send_confirm_email` outbox job in the same database transaction.
2. The relay forwards pending outbox jobs to Asynq using the job's idempotency key as the task ID.
3. The worker claims the idempotency key in Redis and sends the email via Resend. Failed sends release the claim so retries can proceed.
4. Email verification marks the account verified and queues a welcome email. Successful logins record a login event and email a new-device alert when the fingerprint is new.

**Photo upload flow**

1. `POST /events/{eventID}/photos/upload` creates a `pending` photo row and returns a presigned R2 PUT URL valid for 10 minutes.
2. The client uploads the file directly to R2 using that URL with the declared `Content-Type` and byte size.
3. `POST /photos/{photoID}/confirm` verifies the object's size and content type, transitions the photo from `pending` to `processing`, copies it from `pending/...` to `events/{eventID}/...`, queues a `face:detect` task, and deletes the pending object.

## Project structure

```text
backend/
├── cmd/api/                  # Server, relay, scheduler, and worker entrypoint
├── internal/
│   ├── config/               # Environment loading and validation
│   ├── handlers/             # HTTP handlers (auth, photos, health)
│   ├── mailer/               # Resend email templates and client
│   ├── middleware/           # Session context and event membership checks
│   ├── models/               # GORM models
│   ├── observability/        # slog logger configuration
│   ├── relay/                # Outbox to Asynq relay
│   ├── server/               # Router setup and auth event hooks
│   ├── store/                # Postgres, Redis, R2, sessions, and user persistence
│   ├── tasks/                # Asynq task definitions and handlers
│   ├── util/                 # Request fingerprinting and JSON helpers
│   └── worker/               # Asynq server mux, email worker, logger adapter
├── migrations/               # golang-migrate SQL migrations
├── deploy/                   # Dockerfile.api and docker-compose.yml
├── Makefile
├── go.mod
├── go.sum
└── vendor/
```

## Getting started

### Prerequisites

- Go 1.26.4 (see `backend/.go-version`)
- Docker and Docker Compose
- [`migrate`](https://github.com/golang-migrate/migrate) CLI for database migrations
- A Resend API key and a verified sender address
- Optional: Cloudflare R2 bucket and credentials for photo uploads
- Optional: Google OAuth2 client credentials for Google sign-in
- Optional: Air for live reload and `golangci-lint` for linting

### 1. Start PostgreSQL and Redis

```bash
cd backend
make services
```

This starts PostgreSQL on `localhost:5433` (database, user, and password all `grabpic`) and Redis on `localhost:6379`, matching the default migration connection string.

To start the full stack in Docker (API, PostgreSQL, Redis, and RedisInsight on port 5540):

```bash
make up
```

> [!NOTE]
> Compose reads `backend/deploy/.env` for `RESEND_API_KEY`, `AUTH_MAIL_FROM`, and `LOG_FILE`, and overrides database and Redis hosts to the Compose service names. Run migrations separately with `make migrate-up`.

### 2. Configure environment variables

Create `backend/.env` (gitignored) with at least:

```dotenv
PORT=8080
LOG_LEVEL=info
LOG_FILE=stdout

DB_HOST=localhost
DB_PORT=5433
DB_USER=grabpic
DB_PASSWORD=grabpic
DB_NAME=grabpic
DB_SSL=disable
# Or set a full DSN instead of the DB_* values above:
# DB_CONN_STRING=postgres://grabpic:grabpic@localhost:5433/grabpic?sslmode=disable

REDIS_HOST=localhost
REDIS_PORT=6379

RESEND_API_KEY=re_your_api_key
AUTH_MAIL_FROM="GrabPic <noreply@your-domain.example>"

AUTH_ROOT_URL=http://localhost:8080
AUTH_SESSION_NAME=grabpic_session
AUTH_SESSION_SECURE=false

# Optional — enables Google sign-in when both values are set
# GOOGLE_OAUTH_CLIENT_ID=your-client-id
# GOOGLE_OAUTH_CLIENT_SECRET=your-client-secret
# GOOGLE_OAUTH_SUCCESS_URL=http://localhost:5173/
# GOOGLE_OAUTH_FAILURE_URL=http://localhost:5173/login

# Optional — enables photo uploads when all four values are set
# R2_ACCOUNT_ID=your-account-id
# R2_ACCESS_KEY_ID=your-access-key-id
# R2_SECRET_ACCESS_KEY=your-secret-access-key
# R2_BUCKET_NAME=grabpic-photos
# R2_ENDPOINT=https://your-account-id.r2.cloudflarestorage.com
```

> [!IMPORTANT]
> `AUTH_ROOT_URL` is used as the Authboss root URL, the base for email verification links (`/verify`), and the base for Google OAuth callbacks (`/auth/oauth2/callback/google`). Use the public origin that routes to this API (`http://localhost:8080` for direct local development). When Google OAuth is enabled, register `{AUTH_ROOT_URL}/auth/oauth2/callback/google` verbatim in the Google Cloud Console.

### Environment reference

| Variable | Required | Default | Purpose |
| --- | --- | --- | --- |
| `PORT` | No | `8080` | HTTP server port |
| `LOG_LEVEL` | No | `info` | slog level (`debug`, `info`, `warn`, `error`); `debug` writes text logs to stderr |
| `LOG_FILE` | No | `app.log` | Log file path; use `stdout` or `-` for JSON logs on stdout |
| `DB_HOST` | Yes* | — | PostgreSQL host |
| `DB_PORT` | Yes* | — | PostgreSQL port |
| `DB_USER` | Yes* | — | PostgreSQL user |
| `DB_PASSWORD` | Yes* | — | PostgreSQL password |
| `DB_NAME` | Yes* | — | PostgreSQL database name |
| `DB_SSL` | No | `disable` | PostgreSQL `sslmode` for the constructed DSN |
| `DB_CONN_STRING` | Yes* | — | Full PostgreSQL DSN; when set, overrides the `DB_*` settings |
| `REDIS_HOST` | Yes | — | Redis host |
| `REDIS_PORT` | Yes | — | Redis port |
| `RESEND_API_KEY` | Yes | — | Resend API key |
| `AUTH_MAIL_FROM` | Yes | — | Verified sender address used for emails |
| `AUTH_ROOT_URL` | No | `http://localhost:3000` | Public API origin used in callbacks, verification links, and OAuth redirects |
| `AUTH_SESSION_NAME` | No | `grabpic_session` | Session cookie name |
| `AUTH_SESSION_SECURE` | No | `false` | Set to `true` to send the session cookie only over HTTPS |
| `GOOGLE_OAUTH_CLIENT_ID` | No* | — | Google OAuth client ID |
| `GOOGLE_OAUTH_CLIENT_SECRET` | No* | — | Google OAuth client secret |
| `GOOGLE_OAUTH_SUCCESS_URL` | No | `AUTH_ROOT_URL` | Redirect target after successful Google sign-in |
| `GOOGLE_OAUTH_FAILURE_URL` | No | `AUTH_ROOT_URL` | Redirect target after failed Google sign-in; receives `?error=<code>` |
| `R2_ACCOUNT_ID` | No* | — | Cloudflare account ID |
| `R2_ACCESS_KEY_ID` | No* | — | R2 access key ID |
| `R2_SECRET_ACCESS_KEY` | No* | — | R2 secret access key |
| `R2_BUCKET_NAME` | No* | — | R2 bucket for event photos |
| `R2_ENDPOINT` | No | `https://<account-id>.r2.cloudflarestorage.com` | Optional custom R2 endpoint |

\* One of `DB_CONN_STRING` or all five of `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, and `DB_NAME` is required. Google OAuth is enabled only when both Google credentials are set; setting just one is a startup error. Photo uploads are enabled only when all four of `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, and `R2_BUCKET_NAME` are set; a partial group is a startup error.

### 3. Run database migrations

```bash
make migrate-up
```

Migrations are managed with `golang-migrate`; GORM does not auto-migrate. The Makefile uses `DB_CONN_STRING` (defaulting to the local Compose PostgreSQL instance).

### 4. Start the API

```bash
make run
```

For live reload with Air:

```bash
make dev
```

Verify the server:

```bash
curl http://localhost:8080/health
curl http://localhost:8080/ready
```

## API overview

| Method | Path | Access | Description |
| --- | --- | --- | --- |
| `GET` | `/health` | Public | Liveness check; returns `{"status":"ok"}` |
| `GET` | `/ready` | Public | Readiness check; pings PostgreSQL and Redis |
| `POST` | `/register` | Public | Create an account and queue a verification email |
| `GET` | `/verify` | Public | Verify an email using `selector` and `verifier` query parameters |
| `GET`, `POST` | `/auth/login` | Public | Authboss email/password login (JSON `email` and `password`) |
| `POST` | `/auth/logout` | Session | Clear the current session |
| `GET` | `/auth/oauth2/google` | Public | Start Google OAuth2 sign-in (optional `redir` query parameter) |
| `GET` | `/auth/oauth2/callback/google` | Public | Complete Google OAuth2 callback |
| `POST` | `/events/{eventID}/photos/upload` | Session + event member | Request a presigned R2 upload URL |
| `POST` | `/photos/{photoID}/confirm` | Session (uploader) | Confirm a completed upload and queue processing |

Notes:

- Registration expects JSON `{ "username", "email", "password" }`; passwords must be at least 8 characters.
- Photo upload requests expect JSON `{ "content_type", "size_bytes" }`. Allowed content types are `image/jpeg`, `image/png`, and `image/heic`; the maximum size is 20 MiB.
- The upload endpoint requires a matching row in `event_memberships`. There is no event or membership management API yet, so rows must be created directly or by a future service.
- Photo routes are only registered when all required R2 variables are configured. Google OAuth routes return `404` when Google credentials are not configured.
- Client IPs are read from the `X-Real-IP` header. Device fingerprints combine the `User-Agent` header with the optional `X-Device_Id` header.

### Photo upload example

```bash
# 1. Request an upload URL
curl -X POST "http://localhost:8080/events/${EVENT_ID}/photos/upload" \
  -b cookies.txt \
  -H "Content-Type: application/json" \
  -d '{"content_type":"image/jpeg","size_bytes":524288}'

# Response:
# {
#   "photo_id": "…",
#   "upload_url": "https://…",
#   "content_type": "image/jpeg",
#   "expires_in": 600
# }

# 2. PUT the file directly to upload_url with matching Content-Type and size

# 3. Confirm the upload
curl -X POST "http://localhost:8080/photos/${PHOTO_ID}/confirm" \
  -b cookies.txt
```

## Development

| Command | Description |
| --- | --- |
| `make run` | Run the API with `go run ./cmd/api` |
| `make dev` | Run with Air live reload (`air -c .air.toml`) |
| `make build` | Build the API binary to `./tmp/main` |
| `make test` | Run all Go tests |
| `make lint` | Run `golangci-lint run ./...` |
| `make services` | Start PostgreSQL and Redis with Docker Compose |
| `make up` | Start the full Docker Compose stack |
| `make down` | Stop the Docker Compose stack |
| `make logs` | Follow Docker Compose logs |
| `make migrate-up` | Apply all database migrations |
| `make migrate-down` | Roll back the latest migration |
| `make migrate-create` | Create a new sequential migration pair |
| `make vendor` | Run `go mod tidy` and `go mod vendor` |
| `make clean` | Remove `tmp/` and `app.log` |

Tests cover Google OAuth2 start, callback state handling, failure responses, and redirect validation.

## Current scope

Implemented: user registration and email verification, password login/logout, Google OAuth2 sign-in, Redis sessions, login tracking with new-device alerts, transactional outbox email delivery via Resend, presigned R2 uploads with confirmation, and stale pending-upload cleanup.

Not yet implemented: event creation and membership management endpoints, photo listing/retrieval endpoints, and a worker handler for the `face:detect` task. Upload confirmation enqueues `face:detect` tasks, but no handler is registered to consume them yet.
