# GopherCRM 2.0 (Headless Pure-JSON GoCake API)

**GopherCRM 2.0** is a complete **pure headless JSON CRM backend** built directly on [`github.com/gocake-dev/gocake`](https://github.com/gocake-dev/gocake) with **zero workarounds**, **zero HTML templates**, **zero `webroot/`**, and **zero CSV endpoints**.

## Implemented Modules

- **Auth & RBAC (`authentication` + `authorization`):**
  - HS256 Bearer JWT (`15m`) + single-use rotating refresh tokens (`TokenStore` with automatic replay-detection family revocation) + immediate logout (`token_version++`) via `authentication.NewJWTFlow[model.User]`.
  - Per-user revocable API Keys (`X-API-Key` / `Authorization: ApiKey <token>`, lifetime 1 to 365 days, 365 by default) automatically invalidated when a user is deactivated or GDPR-erased.
  - 4 system roles (`admin`, `sales`, `support`, `customer`) + DB-backed **Custom Roles** (`authorization.WithScopeResolver` + `authorization.MatchPermissionMap`), last-active-admin protection, and immutable **Audit Logs**.
  - Fail-closed defaults: public registration is off, administrators are created with `cake admin create`, and login, register, refresh and the public endpoints are rate limited per client address.
- **Sales CRM:**
  - **Leads** (`/api/v1/leads`) + atomic transactional `POST /api/v1/leads/{id}/convert` (`Table.Transactional` + `GetForUpdate` + `source_lead_id` unique guard + GDPR Art. 17 scrubbing).
  - **Customers** (`/api/v1/customers`) with canonicalized email uniqueness and GDPR Art. 17 scrubbing.
  - **Companies** (`/api/v1/companies`) with normalized unique domain and history-preserving unlink on delete.
  - **Deals & Pipeline** (`/api/v1/deals`, `GET /api/v1/deals/pipeline`, `GET /api/v1/deals/{id}/history`) across 5 stages with automatic stage-history recording and per-currency minor-unit totals.
  - **Products & Quotes** (`/api/v1/products`, `/api/v1/quotes`, `GET/PUT /api/v1/quotes/{id}/lines`, `POST /api/v1/quotes/{id}/transition`, plus unauthenticated `GET /api/v1/public/quotes/{token}` and `POST /api/v1/public/quotes/{token}/respond`) with exact integer 3-decimal line-item pricing.
- **Support & Productivity:**
  - **Tickets & Comments** (`/api/v1/tickets`, `GET/POST /api/v1/tickets/{id}/comments`) with customer portal isolation hiding internal notes (`is_internal = true`).
  - **Tasks & Labels** (`/api/v1/tasks`, `POST /api/v1/tasks/{id}/complete`, `GET/PUT /api/v1/tasks/{id}/labels`, `?label_id=` filter, `/api/v1/labels`).
  - **Notifications** (`/api/v1/notifications`, `POST /api/v1/notifications/{id}/read`) and **Dashboard KPIs** (`GET /api/v1/dashboard`).
- **Integrations, Web Forms & Automations:**
  - **Webhooks** (`/api/v1/webhooks`, `POST /rotate-secret`, `POST /ping`, `GET /deliveries`): each webhook subscribes to domain events (`lead.created`, `lead.converted`, `customer.created`, `deal.created`, `deal.stage_changed`, `ticket.created`, `quote.sent`, `quote.accepted`, `quote.rejected`, `form.submitted`) or to all of them. Every event is POSTed as JSON by the background worker, signed with HMAC-SHA256 (`X-GopherCRM-Signature`, plus `X-GopherCRM-Signature-Previous` after a secret rotation), retried up to 5 times, and recorded in the delivery log with its status code, attempts and last error. `ping` sends a `webhook.ping` at once and reports the real outcome.
  - **Settings** (`/api/v1/settings`, `POST /api/v1/settings/{id}/reset`).
  - **Web Forms** (`/api/v1/forms`, `GET /submissions`, `GET /api/v1/public/forms/{slug}`, `POST /api/v1/public/forms/{slug}/submit`, `POST /api/v1/public/forms/confirm/{token}`): answers are validated against the form's own fields (required, max length, email, select options, checkbox); origin allowlist, honeypot and time trap absorb spam silently; with double opt-in the visitor gets an email whose link opens the UI page that confirms the request, and only then is the lead or ticket created.
  - **Follow-Up Automations** (`/api/v1/automations`, `POST /{id}/run` with `dry_run` simulation, `GET /{id}/runs`): an active rule runs by itself when its trigger happens (`lead.created`, `deal.stage_changed`, `ticket.created`, or daily for `schedule.daily`), if its condition holds for the record as it was at that moment. Steps: `create_task`, `notify_user`, `assign_owner`. A run is one transaction: a step that fails leaves nothing behind.

- **GEO / AEO visibility** (`/api/v1/aeo/profile`, `/aeo/prompts`, `/aeo/providers`, `POST /aeo/runs`, `GET /aeo/runs/{id}`, `/aeo/dashboard`, `/aeo/export`): a run asks every configured answer engine (Messages API and chat-completions-compatible answer engines, including custom endpoints) each active prompt and records brand mentions, competitor mentions and cited domains from the real answers. `POST /aeo/runs` answers 202 and the background worker executes the run, one at a time; a failed engine call is stored with a sanitized error. Provider API keys are stored encrypted and never returned. Engine traffic goes through the same egress policy as webhooks: plain-http or private base URLs work only when `OUTBOUND_ALLOWED_CIDRS` allows them.

## Background jobs

Domain events, webhook deliveries, triggered automation runs, AEO visibility runs and emails go through GoCake's database-backed job queue (`jobs`), queued in the same transaction as the write that causes them. `cake server` runs the worker and the daily scheduler in the same process (`command.BackgroundRunner`). To run them apart, start the server with `EMBEDDED_WORKER=false` and run `cake jobs work` beside it; `cake jobs status` and `cake jobs retry-dead` inspect and requeue jobs.

## Quick Start

Local development (debug mode generates a salt in `tmp/security-salt` and uses `tmp/dev.sqlite`):

```bash
export DEBUG=true
go run ./cmd/cake migrations migrate
go run ./cmd/cake admin create --name "Admin" --email admin@example.com --password 'a-long-passphrase-1'
go run ./cmd/cake server            # http://localhost:8765
cd ui && npm install && npm run dev # http://127.0.0.1:5173, proxies /api/v1 to :8765
```

Run backend tests:
```bash
go vet ./... && go test -race ./...
```

## Production

Without `DEBUG=true` the application fails closed: every command refuses to start unless `SECURITY_SALT`, `JWT_SECRET` (each at least 32 bytes) and `DATABASE_URL` are set.

```bash
export SECURITY_SALT="$(openssl rand -hex 32)" JWT_SECRET="$(openssl rand -hex 32)"
export DATABASE_URL='postgres://user:pass@db:5432/gophercrm?sslmode=require'
export APP_FULL_BASE_URL='https://crm.example.com' MAILER_URL='smtp://user:pass@smtp.example.com:587'

(cd ui && npm ci && npm run build)   # ui/dist
go build -o gophercrm ./cmd/cake
./gophercrm migrations migrate
ADMIN_PASSWORD='...' ./gophercrm admin create --name "Admin" --email admin@example.com
./gophercrm deploy check             # verifies the settings above, the database and pending migrations
UI_DIST_DIR=ui/dist ./gophercrm server -H 0.0.0.0
```

- **One process serves everything.** With `UI_DIST_DIR` (or a `ui/dist` folder in the working directory) the server answers `/api/v1/...`, `/healthz`, `/readyz` and the UI from one origin; any other GET falls back to `index.html` for the UI's router. No CORS setup is needed then.
- **Port.** `cake server` listens on `8765`; `-p` or the `PORT` variable change it.
- **Health.** `/healthz` is liveness. `/readyz` pings the database and answers 503 while it is unreachable.
- **First administrator.** `cake admin create` (`--name`, `--email`, `--password`, or `ADMIN_NAME`, `ADMIN_EMAIL`, `ADMIN_PASSWORD`) creates an active admin in one transaction. It refuses an email that is taken and a password under 12 characters or without a letter and a digit or symbol. Prefer `ADMIN_PASSWORD` to `--password`, which shows in the process list.
- **Registration is closed.** `POST /api/v1/auth/register` answers 403 unless `ALLOW_PUBLIC_REGISTRATION=true`. When open it always creates unverified `customer` accounts (`email_verified: false`) and never staff or administrators: nobody checked that the email is the registrant's, so it is not linked to the CRM customer with that email and sees none of that customer's tickets. Staff and administrator accounts are created via `cake admin create` or by an authenticated administrator (`POST /api/v1/users` with `name`, `email`, `password` and an optional `role`) and are marked verified.
- **Behind a reverse proxy** set `TRUSTED_PROXIES` to the proxy's addresses, or every client shares the proxy's rate limit. `TRUST_PROXY=true` without `TRUSTED_PROXIES` is refused at startup unless `DEBUG=true`, and `X-Forwarded-For` is only believed from the listed proxies.
- **Rate limits** are counted per client address in each server process; with several instances behind a load balancer each keeps its own count.

## Environment Variables

| Variable | Purpose |
| --- | --- |
| `DEBUG` | Only `true` enables development mode (verbose errors, generated salt, default SQLite database). Anything else is production. |
| `SECURITY_SALT` | Secret for encryption and signing, at least 32 bytes. Required unless `DEBUG=true`. |
| `JWT_SECRET` | HMAC-SHA256 signing secret of access tokens, at least 32 bytes. Required unless `DEBUG=true`. |
| `DATABASE_URL` | SQLite/MySQL/PostgreSQL DSN. Required unless `DEBUG=true` (then `tmp/dev.sqlite`). |
| `PORT` | Port of `cake server` when `-p` is not given (default `8765`). |
| `UI_DIST_DIR` | Folder of the built UI to serve from the same origin (default `ui/dist` when it exists). |
| `APP_FULL_BASE_URL` | Public origin of the UI, used in email links (default `http://localhost:5173`). `PUBLIC_BASE_URL` is still read when it is unset. |
| `MAILER_URL` | Mail transport DSN such as `smtp://user:pass@host:587`; without it emails are only logged. `MAIL_URL` is still read when it is unset. |
| `MAIL_FROM` | Sender address of emails (default `noreply@gophercrm.local`). |
| `EMBEDDED_WORKER` | `false` stops `cake server` from running the job worker and scheduler itself. `BACKGROUND_JOBS=off` is still read when it is unset. |
| `CORS_ALLOWED_ORIGINS` | Comma-separated origins of a UI served elsewhere (default: the local Vite ports). |
| `TRUSTED_PROXIES` | Comma-separated addresses or CIDR ranges of reverse proxies whose `X-Forwarded-*` headers are trusted. |
| `RATE_LIMIT_AUTH` | Requests per minute and client address on each of login, register, refresh and logout (default `20`). |
| `RATE_LIMIT_PUBLIC` | Requests per minute and client address on the public form and quote endpoints under `/api/v1/public/` (default `120`). |
| `ALLOW_PUBLIC_REGISTRATION` | `true` opens `POST /api/v1/auth/register` (closed by default). |
| `PUBLIC_REGISTRATION_ROLE` | Role of self-registered accounts: only `customer` (default) is permitted. |
| `ADMIN_NAME`, `ADMIN_EMAIL`, `ADMIN_PASSWORD` | Defaults of `cake admin create`. |
| `OUTBOUND_ALLOWED_CIDRS`, `OUTBOUND_ALLOWED_PORTS` | Comma-separated networks and ports webhook deliveries and answer engines may reach besides public addresses on ports 80 and 443. |
| `AEO_MODEL_<ENGINE>` | Default model of an answer engine (`AEO_MODEL_PERPLEXITY`, `AEO_MODEL_CUSTOM`, ...), replacing the built-in one; a provider's own model override still wins. |

The names `cake deploy check` verifies (`SECURITY_SALT`, `DATABASE_URL`, `APP_FULL_BASE_URL`, `MAILER_URL`) are the ones the application reads first.

## API conventions

- **Status codes.** `400` is a body that cannot be read: malformed JSON, a wrong type, or a field the endpoint does not have. `422` is a readable request that breaks a rule (a missing or invalid value, a weak password, an invalid quote transition), with the fields under `errors` where they apply. `409` is a conflict with existing data, `429` a rate limit (with `Retry-After`).
- **Unknown fields are refused**, not ignored, on every endpoint that takes a JSON body. Read-only fields a record came with (`id`, timestamps) may be sent back and are ignored.
- **Lists.** Resource indexes are paginated by GoCake's scaffold (`?page=`, `?limit=`). Audit logs, deal history, ticket comments, webhook deliveries, automation runs and form submissions take `?limit=` (default 100, at most 200) and `?offset=`, and report `pagination: {limit, offset, has_more}`. The pipeline board lists at most 200 deals per stage; its counts and totals cover all of them.
- **API keys** expire after `expires_in_days` (1 to 365); without it they expire after 365 days.
- **Permissions** of a role are read on every request, so a change applies to the next request of its users.

## Module path

The Go module is `github.com/gocake-dev/gophercrm/v2`. Until GoCake `v0.4.0` is tagged, `go.mod` replaces `github.com/gocake-dev/gocake` with a checkout next to this repository (`../gocake`).

## UI

The React UI, its Storybook and the Playwright E2E suite live in [`ui/`](ui/README.md). `npm run test:e2e` there builds this backend, creates its administrator with `cake admin create` and runs the browser tests against it.
