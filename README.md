# GopherCRM 2.0 (Headless Pure-JSON GoCake API)

**GopherCRM 2.0** is a complete **pure headless JSON CRM backend** built directly on [`github.com/gocake-dev/gocake`](https://github.com/gocake-dev/gocake) with **zero workarounds**, **zero HTML templates**, **zero `webroot/`**, and **zero CSV endpoints**.

## Implemented Modules

- **Auth & RBAC (`authentication` + `authorization`):**
  - HS256 Bearer JWT (`15m`) + single-use rotating refresh tokens (`TokenStore` with automatic replay-detection family revocation) + immediate logout (`token_version++`) via `authentication.NewJWTFlow[model.User]`.
  - Per-user revocable API Keys (`X-API-Key` / `Authorization: ApiKey <token>`) automatically invalidated when a user is deactivated or GDPR-erased.
  - 4 system roles (`admin`, `sales`, `support`, `customer`) + DB-backed **Custom Roles** (`authorization.WithScopeResolver` + `authorization.MatchPermissionMap`), last-active-admin protection, and immutable **Audit Logs**.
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

Domain events, webhook deliveries, triggered automation runs, AEO visibility runs and emails go through GoCake's database-backed job queue (`jobs`), queued in the same transaction as the write that causes them. `cake server` runs the worker and the daily scheduler in the same process (`command.BackgroundRunner`). To run them apart, start the server with `BACKGROUND_JOBS=off` and run `cake jobs work` beside it; `cake jobs status` and `cake jobs retry-dead` inspect and requeue jobs.

## Environment Variables

- `DATABASE_URL` — SQLite/MySQL/PostgreSQL DSN (defaults to `sqlite:///.../tmp/dev.sqlite`)
- `JWT_SECRET` — HMAC-SHA256 signing secret (falls back to `utility.Salt()` in local dev)
- `CORS_ALLOWED_ORIGINS` — comma-separated list of allowed frontend origins
- `DEBUG` — set `"true"` for verbose error details in dev
- `BACKGROUND_JOBS` — `off` stops `cake server` from running the job worker and scheduler itself
- `OUTBOUND_ALLOWED_CIDRS`, `OUTBOUND_ALLOWED_PORTS` — comma-separated networks and ports webhook deliveries may reach besides public addresses on ports 80 and 443 (private and loopback addresses are refused by default)
- `MAIL_URL` — mail transport DSN such as `smtp://user:pass@host:587`; without it emails are only logged
- `MAIL_FROM` — sender address of emails (default `noreply@gophercrm.local`)
- `PUBLIC_BASE_URL` — origin of the UI, used in the links of emails (default `http://localhost:5173`)

## Quick Start

```bash
go run ./cmd/cake migrations migrate
go run ./cmd/cake routes
go run ./cmd/cake server
```

Run backend tests:
```bash
go vet ./... && go test -race ./...
```

## Framework dependency

`go.mod` replaces `github.com/gocake-dev/gocake` with a local checkout, because this app needs framework changes that are not released yet (branch `feat/headless-api-gaps`).

## UI

The React UI and the Playwright E2E suite live in their own repository, `gophercrm-v2-ui`, expected next to this one.
