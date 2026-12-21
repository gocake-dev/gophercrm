# Security Policy

## Supported versions

GopherCRM v2 is in alpha. Only the latest alpha receives security fixes, and a fix may arrive
together with breaking changes.

| Version | Supported |
| --- | --- |
| `v2.0.0-alpha.x` (latest alpha) | Yes |
| Older `v2.0.0-alpha.x` | No: upgrade to the latest alpha |
| `v1.4.x` | Maintained separately, in [florinel-chis/GopherCRM](https://github.com/florinel-chis/GopherCRM) |

## Reporting a vulnerability

Please do not open a public issue for a security problem.

1. Report it privately through GitHub's
   [private vulnerability reporting](https://github.com/gocake-dev/gophercrm/security/advisories/new)
   ("Security" tab of the repository, "Report a vulnerability").
2. Include the version or commit, the database you run on (SQLite, PostgreSQL, MySQL or MariaDB),
   the steps to reproduce, and what an attacker gains.
3. Do not include real customer data or live credentials in the report.

What to expect: an acknowledgement within 5 working days, an assessment within 15 working days,
and credit in the release notes when the fix ships, unless you prefer to stay unnamed. Please give
us a reasonable time to release a fix before you publish details.

A problem in the framework rather than in this application belongs to
[gocake-dev/gocake](https://github.com/gocake-dev/gocake).

## Security defaults

The application is built to fail closed. These are the defaults; the README's "Environment
variables" table lists the settings that change them.

- **Secrets are required.** Unless `DEBUG=true`, every command refuses to start when
  `SECURITY_SALT` or `JWT_SECRET` is unset or shorter than 32 bytes, or when `DATABASE_URL` is
  unset. The container image carries no default secret. Only debug mode generates a salt and falls
  back to a local SQLite file; never run production with `DEBUG=true`.
- **Registration is closed.** `POST /api/v1/auth/register` answers 403 unless
  `ALLOW_PUBLIC_REGISTRATION=true`. When open, it only creates unverified `customer` accounts,
  which are not linked to a CRM customer and see none of its tickets.
- **Administrators come from the CLI.** The first administrator is created with
  `cake admin create`, in one transaction, with a password of at least 12 characters. There is no
  "first user becomes admin" rule. Further staff accounts are created by an authenticated
  administrator. The last active administrator cannot be demoted or deactivated.
- **Sessions.** Access tokens are short-lived HS256 JWTs. Refresh tokens are single-use and
  rotate; replaying one revokes its whole family. Logout and deactivation take effect at once.
  API keys expire after at most 365 days and stop working when their owner is deactivated.
- **Outbound requests are guarded against SSRF.** Webhook deliveries and answer-engine calls go
  through one egress policy that refuses private, loopback and link-local addresses and every port
  other than 80 and 443. `OUTBOUND_ALLOWED_CIDRS` and `OUTBOUND_ALLOWED_PORTS` widen it
  explicitly.
- **Rate limiting.** Login, register, refresh and logout are limited per client address
  (`RATE_LIMIT_AUTH`, 20 per minute by default), and so are the public form and quote endpoints
  (`RATE_LIMIT_PUBLIC`, 120 per minute). The counters live in each server process. Behind a
  reverse proxy set `TRUSTED_PROXIES`; `X-Forwarded-For` is believed from those addresses only.
- **Authorization on every request.** Role permissions are read from the database on each
  request, records are scoped to their owner where the role says so, and JSON bodies with unknown
  fields are refused.
- **Secrets at rest.** Provider API keys are stored encrypted and are never returned by the API.
  Webhook payloads are signed with HMAC-SHA256.

## Known limits of the alpha

- Rate limits are per process, not shared between instances.
- There is no account lockout after failed sign-ins, no multi-factor authentication and no
  single sign-on in v2 yet (see the feature parity matrix in the README).
- The placeholder secrets in `compose.yaml` exist to make the local quickstart work. Replace
  them before exposing an instance to a network you do not control.
