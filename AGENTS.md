# AGENTS.md

Guide for coding agents (and people) changing GopherCRM v2. Read it before the first edit.

## What this is

A headless JSON CRM API on [GoCake](https://github.com/gocake-dev/gocake) plus a React/Vite UI, in
one repository. Go module `github.com/gocake-dev/gophercrm/v2`, GoCake pinned to a tagged release
in `go.mod`, no `replace` directive.

| Path | Holds |
| --- | --- |
| `cmd/cake/` | The only binary: `server`, `migrations ...`, `admin create`, `jobs ...`, `routes`, `inspect`, `deploy check` |
| `application.go`, `settings.go`, `edge_middleware.go` | Wiring: settings from the environment, controllers, middleware, background runner |
| `config/routes.go` | Every route, under `/api/v1` |
| `controller/` | One controller per resource, mostly `scaffold.NewAPI` with hooks |
| `model/` | Tables, entities, validation, domain services, events, jobs, outbound (mail, webhooks, answer engines) |
| `migrations/` | Schema migrations, registered in order in `migrations.go` |
| `*_test.go` (root) | End-to-end API tests through the real HTTP handler |
| `ui/` | React 19 UI, Storybook, Playwright E2E (`ui/README.md`) |

## Start from the topology, not from grep

```bash
DEBUG=true go run ./cmd/cake inspect --json   # routes, controllers, scaffolds, migrations
DEBUG=true go run ./cmd/cake routes           # the route table
```

`inspect --json` is the source of truth for what is wired. Check it before adding a route or a
controller, and again after, to see that your change is registered.

## Anti-reinvention rules

GoCake already has it. Before writing a helper, look in the framework (`go doc
github.com/gocake-dev/gocake/<package>`).

- CRUD endpoints: `scaffold.NewAPI` and its hooks. Do not hand-write list, view, add, edit, delete.
- Auth: `authentication.NewJWTFlow`, the token store and the API-key authenticator. Do not parse or
  sign tokens yourself.
- Permissions: the `RolePermissionPolicy` from `auth.Policy()`. Do not compare role names in
  controllers.
- Database: the ORM tables in `model/tables.go`, `Table.Transactional`, `GetForUpdate`. Raw SQL
  only where the ORM has no equivalent, and then portable (see below).
- Schema: `migrations.Table(...).AddColumn(...)`. No dialect DDL.
- Background work: the `jobs` queue, enqueued in the same transaction as the write that causes it.
  No goroutines that outlive a request.
- Outbound HTTP: `client.NewSafeHTTPClient` with the application's egress policy
  (`model.Outbound`). Never `http.DefaultClient`.
- Mail: the `mailer` transport in `model.Outbound`.
- Errors: return `cakeerror` types and let the JSON error middleware render them.

Also: no HTML templates, no `webroot/`, no CSV endpoints, no new dependency without a reason
stated in the change.

## Security invariants (tests enforce them; do not weaken them)

1. Fail closed: without `DEBUG=true`, no command starts without `SECURITY_SALT`, `JWT_SECRET`
   (32 bytes or more each) and `DATABASE_URL`. No default secret anywhere, including the image.
2. Public registration is off by default and only ever creates unverified `customer` accounts.
3. Administrators are created by `cake admin create` (atomic) or by an administrator through
   `POST /api/v1/users`. No "first user is admin".
4. An unverified email never links a user to a CRM customer; the customer portal shows nothing
   to it. Internal ticket notes never reach a customer.
5. The last active administrator cannot be demoted or deactivated.
6. Every outbound request passes the egress policy (private addresses and ports other than 80 and
   443 refused unless `OUTBOUND_ALLOWED_*` allows them).
7. Login, register, refresh, logout and `/api/v1/public/*` stay rate limited.
8. JSON bodies with unknown fields are refused (400). Secrets (password hashes, webhook secrets,
   provider keys) never appear in a response.
9. Every route has a permission check; a new route needs a test for the roles that may and may
   not call it.

## Three databases, always

Everything must work on SQLite, PostgreSQL and MySQL/MariaDB.

- Migrations use the schema builder and its portable types (`TypeBoolean`, `TypeTimestamp`,
  `TypeText`, ...). Where SQL is unavoidable, branch on `m.Adapter().AdapterType()` as
  `migrations/20261218000300_webhook_events_as_json.go` does.
- Raw queries use `?` placeholders, no quoted identifiers, no `RETURNING`, no `INSERT OR ...`,
  `ON CONFLICT` or `ON DUPLICATE KEY`, no dialect functions (`||` versus `CONCAT`, date
  arithmetic, JSON operators). Compute in Go instead.
- Booleans and times go through the ORM as Go `bool` and `time.Time`; never compare a boolean
  column to `0`/`1` or a time to a formatted string.
- JSON documents are stored as text columns named `*_json` and decoded in Go.
- Do not rely on row order without `ORDER BY`, or on case sensitivity of string comparison
  (it differs per database); normalise in Go before saving.
- A change to `migrations/`, `model/` or a query is not done until `make test-multidb` passes.

## Workflow

```bash
make lint            # gofmt, go vet, golangci-lint: 0 issues
make test            # go test -race on SQLite
make test-multidb    # TestMultiDBEndToEndPortability on all three, then the whole suite on PostgreSQL and on MySQL
make build-ui        # ui/dist
make test-e2e        # Playwright against a freshly built backend
make docker-build    # the container image
```

- `GOCAKE_TEST_POSTGRES_URL` and `GOCAKE_TEST_MYSQL_URL` (`scheme://user:password@host:port`, no
  database name) point the tests at servers. Each run creates and drops its own database named
  `gocake_gophercrm_<random>`. Without them the tests run on SQLite only.
- `GOPHERCRM_TEST_DIALECT=postgres|mysql` runs every root test on that database instead of SQLite.
- Use `-p 1` with a database server.
- Tests are end-to-end: `newTestApp(t)` gives a migrated application and its HTTP handler; call
  it with `callAPI`. `runOnEveryDB` repeats a test per dialect. Add a feature's happy path to
  `multidb_test.go`.
- Write the failing test first, then the change.

## Hygiene

- No absolute paths of a developer machine, no real secrets, tokens or personal data in code,
  tests, docs or compose files. Placeholders must look like placeholders
  (`change-me-in-production-at-least-32-chars`).
- No tool or assistant attribution in code, comments, docs or commit messages.
- Keep `README.md` (environment table, parity matrix) and `SECURITY.md` true when behaviour
  changes.
- Do not commit `tmp/`, `*.sqlite`, `ui/dist`, `bin/`.
