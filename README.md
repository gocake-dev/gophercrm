# GopherCRM 2.0 (Headless Pure-JSON GoCake API)

**GopherCRM 2.0** is a complete **pure headless JSON CRM backend** built directly on [`github.com/gocake-dev/gocake`](https://github.com/gocake-dev/gocake) with **zero workarounds**, **zero HTML templates**, **zero `webroot/`**, and **zero CSV endpoints**.

## Implemented Modules (~5.1K Production Go LOC)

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
  - **Webhooks** (`/api/v1/webhooks`, `POST /rotate-secret`, `POST /ping`, `GET /deliveries`) with HMAC-SHA256 signing and zero-downtime secret rotation.
  - **Settings** (`/api/v1/settings`, `POST /api/v1/settings/{id}/reset`).
  - **Web Forms** (`/api/v1/forms`, `GET /submissions`, `POST /api/v1/public/forms/{slug}/submit`, `GET /api/v1/public/forms/confirm/{token}`) with origin allowlist, honeypot, time trap, silent spam acceptance, and double opt-in.
  - **Follow-Up Automations** (`/api/v1/automations`, `POST /{id}/run` with `dry_run` simulation, `GET /{id}/runs`).

## Environment Variables

- `DATABASE_URL` — SQLite/MySQL/PostgreSQL DSN (defaults to `sqlite:///.../tmp/dev.sqlite`)
- `JWT_SECRET` — HMAC-SHA256 signing secret (falls back to `utility.Salt()` in local dev)
- `CORS_ALLOWED_ORIGINS` — comma-separated list of allowed frontend origins
- `DEBUG` — set `"true"` for verbose error details in dev

## Quick Start

```bash
go run ./cmd/cake migrations migrate
go run ./cmd/cake routes
go run ./cmd/cake server
```

Run backend tests:
```bash
go vet ./... && go test -race -v ./...
```

## Framework dependency

`go.mod` replaces `github.com/gocake-dev/gocake` with a local checkout, because this app needs framework changes that are not released yet (branch `feat/headless-api-gaps`).

## UI

The React UI and the Playwright E2E suite live in their own repository, `gophercrm-v2-ui`, expected next to this one.
