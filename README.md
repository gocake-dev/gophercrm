# GopherCRM v2 (alpha)

**Status: `v2.0.0-alpha.1`.** An experiment, not yet a replacement for v1.

GopherCRM v2 is a rewrite of GopherCRM on the [GoCake](https://github.com/gocake-dev/gocake) framework: a **headless JSON API** in Go and a **React/Vite UI**, in one repository, served by one binary. It runs on SQLite, PostgreSQL, and MySQL or MariaDB.

It is the successor experiment to the stable [`florinel-chis/GopherCRM`](https://github.com/florinel-chis/GopherCRM) **v1.4.x**, which remains the version to run in production today. v2 covers the core of v1 but not all of it; the [feature parity matrix](#feature-parity-with-gophercrm-v14x) says exactly what is and is not here. Expect breaking changes between alphas, and no upgrade path from a v1 database yet.

- [Quick start](#quick-start): local SQLite, or Docker Compose with PostgreSQL
- [Feature parity with GopherCRM v1.4.x](#feature-parity-with-gophercrm-v14x)
- [Production](#production) and [environment variables](#environment-variables)
- [Development](#development), [SECURITY.md](SECURITY.md), [AGENTS.md](AGENTS.md), [LICENSE](LICENSE) (MIT)

## Feature parity with GopherCRM v1.4.x

What `v2.0.0-alpha.1` has, compared with the stable v1.4.x. "Yes" means implemented and covered by the API tests in this repository; it does not mean field-tested the way v1 is.

| Area | v1.4.x | v2.0.0-alpha.1 |
| --- | --- | --- |
| **Databases** | SQLite, MySQL 8, MariaDB 10.11 | SQLite, PostgreSQL, MariaDB (tested in CI on PostgreSQL 17 and MariaDB 11.4); MySQL 8 uses the same driver but is not in the test matrix yet |
| **Sign-in** | Email and password, remember me | Yes: JWT access tokens with rotating refresh tokens |
| Account lockout after failed sign-ins | Yes | **No.** Only per-address rate limiting |
| Password reset by email, change own password | Yes | **No** |
| Single sign-on (OpenID Connect) | Yes | **No** |
| SCIM 2.0 provisioning | Yes | **No** |
| Sign-in audit | Yes | **No** |
| **Roles** | 4 system roles, custom roles, role audit | Yes |
| API keys | Yes | Yes |
| **Leads** | CRUD, search, convert to customer | Yes |
| Lead and customer CSV export | Yes | **No.** v2 has no CSV endpoints by design; lists are JSON |
| External ids for integrators | Yes | **No** |
| **Customers** | CRUD, erasure of personal data on delete | Yes |
| Erasure cascading to the same person's lead, customer and login | Yes | **Partial:** each record scrubs its own personal data on delete |
| **Companies** | CRUD, normalised unique domain, unlink on delete | Yes |
| Live customer and lead counts per company | Yes | **No** |
| **Deals** | 5 stages, stage history, pipeline board with totals per currency | Yes |
| **Products and quotes** | Catalogue, line pricing, draft/sent/accepted/rejected/expired | Yes |
| Public quote page with accept or decline | Yes | Yes |
| Quote email, printable page, PDF | Yes | **No** |
| **Tickets** | Comments, internal notes, customer portal | Yes |
| Email a staff comment to the customer | Yes | **No** |
| **Tasks and labels** | Yes | Yes |
| **Web forms** | Builder, honeypot, time trap, origin allowlist, double opt-in, lead or ticket target | Yes |
| One-script-tag embed | Yes | **No.** A hosted form page and a JSON endpoint only |
| reCAPTCHA v3, purge of old spam | Yes | **No** |
| **Automations** | Triggers on lead, deal, ticket events and daily; dry run; run history | Yes |
| Steps | wait, condition and branch, create task, assign owner, email, notify | **Partial:** create task, assign owner, notify. One condition per rule; no wait, branch or email step; no cancelling a run |
| **Notifications** | Bell and inbox | Yes |
| **Dashboard** | Totals, conversion rate, pipeline, won this month, charts, recent activity | **Partial:** totals, conversion rate, breakdowns, pipeline and won amounts. No activity feed or sales chart |
| **Webhooks** | Signed, test ping, secret rotation, delivery log | Yes |
| Webhook events | Create, update and delete of 7 record types | **Partial:** 10 business events (lead created and converted, customer created, deal created and stage changed, ticket created, quote sent, accepted and rejected, form submitted) |
| Retry a delivery by hand | Yes | **No.** Automatic retries only (up to 5) |
| **Answer-engine visibility (AEO)** | Profile, prompts, 6 engines, dashboard, citations, export | Yes (JSON export) |
| Daily scheduled runs, suggested prompts, trend over time, CSV export | Yes | **No.** Runs start on demand |
| **Settings** | Categories, reset to default | **Partial:** values are stored, edited and reset, but none changes the application's behaviour yet; operations are configured through environment variables |
| **API reference** | OpenAPI (Swagger 2.0), offline page | **No.** `cake routes` and `cake inspect --json` list the endpoints |
| **Background jobs** | In process | Yes: database-backed queue with retries, in process or as a separate worker |
| **Packaging** | Docker Compose (SQLite, MySQL), release tarball, systemd guide | Dockerfile and Docker Compose (PostgreSQL). No release tarballs or systemd guide yet |
| **Documentation** | User, administrator and operations guides | This README, `SECURITY.md`, `AGENTS.md`, `ui/README.md` |
| **Upgrade from v1** | n/a | **No.** There is no migration of a v1 database |

New in v2 and not in v1: PostgreSQL support, one binary that serves the UI and the API from one origin, refresh-token replay detection, and the same test suite run on all three databases.

## Implemented modules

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

## Quick start

### Local development on SQLite

Needs Go 1.27 and Node 22. Debug mode generates a salt in `tmp/security-salt` and uses `tmp/dev.sqlite`, so nothing else has to be configured.

```bash
export DEBUG=true
go run ./cmd/cake migrations migrate
go run ./cmd/cake admin create --name "Admin" --email admin@example.com --password 'a-long-passphrase-1'
go run ./cmd/cake server            # terminal 1: API on http://localhost:8765
cd ui && npm install && npm run dev # terminal 2: UI on http://127.0.0.1:5173, proxies /api/v1 to :8765
```

Sign in at http://127.0.0.1:5173 with the email and password above. `make dev` runs the migrate and server steps.

### Docker Compose with PostgreSQL

Needs Docker with Compose v2. [`compose.yaml`](compose.yaml) builds the image (UI included), starts PostgreSQL 17, applies the migrations, and serves the API and the UI on one origin.

```bash
docker compose up -d --build
docker compose run --rm -e ADMIN_PASSWORD='a-long-passphrase-1' gophercrm \
  admin create --name "Admin" --email admin@example.com
```

Open http://localhost:8765 and sign in. `http://localhost:8765/readyz` answers 200 once the database is reachable.

- The `migrate` service runs `migrations migrate` before the server starts, on every `up`. To run it by hand: `docker compose run --rm gophercrm migrations migrate`.
- `compose.yaml` binds `127.0.0.1:8765:8765` (loopback-only) by default and ships **placeholder** values for `SECURITY_SALT`, `JWT_SECRET` and the PostgreSQL password so that the quickstart works locally without exposing placeholder credentials on the network. Before exposing an instance (`GOPHERCRM_BIND_HOST=0.0.0.0`), generate independent secrets (`openssl rand -hex 32`) and a strong administrator password in the environment or a `.env` file next to it. The image itself has no default secret and refuses to start without them.
- `docker compose down` keeps the data in the `postgres-data` volume; `docker compose down -v` deletes it.

## Production

Without `DEBUG=true` the application fails closed: every command refuses to start unless `SECURITY_SALT`, `JWT_SECRET` (each at least 32 bytes) and `DATABASE_URL` are set.

```bash
export SECURITY_SALT="$(openssl rand -hex 32)" JWT_SECRET="$(openssl rand -hex 32)"
export DATABASE_URL='postgres://user:pass@db:5432/gophercrm?ssl=true&ssl_mode=require'
export APP_FULL_BASE_URL='https://crm.example.com' MAILER_URL='smtp://user:pass@smtp.example.com:587'

(cd ui && npm ci && npm run build)   # ui/dist
go build -o gophercrm ./cmd/cake
./gophercrm migrations migrate
ADMIN_PASSWORD='change-this-admin-passphrase-1' ./gophercrm admin create --name "Admin" --email admin@example.com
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

## Development

The Go module is `github.com/gocake-dev/gophercrm/v2`, on a tagged GoCake release (see `go.mod`).

```bash
make lint          # gofmt, go vet, golangci-lint
make test          # go test -race ./... on SQLite
make test-multidb  # the portability test on SQLite, PostgreSQL and MySQL/MariaDB, then the whole suite on each server
make build-ui      # ui/dist
make test-e2e      # Playwright browser tests against a freshly built backend
make docker-build  # the container image
```

`make test-multidb` needs a PostgreSQL and a MySQL or MariaDB server. `GOCAKE_TEST_POSTGRES_URL` and `GOCAKE_TEST_MYSQL_URL` name them as `scheme://user:password@host:port`, without a database: every run creates and drops its own database named `gocake_gophercrm_<random>`, so the user needs the right to do that. Without the variables the tests run on SQLite only. `GOPHERCRM_TEST_DIALECT=postgres` (or `mysql`) runs every test of the root package on that server instead of SQLite.

CI (`.github/workflows/ci.yml`) runs the lint, the tests against PostgreSQL 17 and MariaDB 11.4, the UI build with the browser tests, and the image build. [AGENTS.md](AGENTS.md) describes the architecture and the rules a change has to keep.

## UI

The React UI, its Storybook and the Playwright E2E suite live in [`ui/`](ui/README.md). `npm run test:e2e` there builds this backend, creates its administrator with `cake admin create` and runs the browser tests against it.
