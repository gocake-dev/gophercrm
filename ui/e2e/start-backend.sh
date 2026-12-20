#!/usr/bin/env bash
set -euo pipefail

PORT="${1:-18877}"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
UI_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

# Backend: the root of this repository, which the UI folder lives in.
# GOPHERCRM_API_DIR (absolute, or relative to the UI folder) names another one.
API_DIR="${GOPHERCRM_API_DIR:-..}"
if ! BACKEND_DIR="$(cd "$UI_DIR" && cd "$API_DIR" 2> /dev/null && pwd)" || [ ! -d "$BACKEND_DIR/cmd/cake" ]; then
  echo "start-backend.sh: no GopherCRM backend at '$API_DIR'; set GOPHERCRM_API_DIR" >&2
  exit 1
fi

TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/gophercrm-e2e.XXXXXX")"
trap 'rm -rf "$TMP_DIR"' EXIT

# The backend runs as in production (DEBUG=false): it needs a database and
# secrets of at least 32 bytes. These are random values of this test run.
export DEBUG="false"
export DATABASE_URL="sqlite:///$TMP_DIR/e2e.sqlite"
export SECURITY_SALT="$(openssl rand -hex 32)"
export JWT_SECRET="$(openssl rand -hex 32)"
export CORS_ALLOWED_ORIGINS="http://127.0.0.1:15277,http://localhost:15277"
# Open public registration only for the registration E2E test (always creates unverified customer role).
export ALLOW_PUBLIC_REGISTRATION="true"
# Every test signs in from this machine: far more than the default limits.
export RATE_LIMIT_AUTH="100000"
export RATE_LIMIT_PUBLIC="100000"
# Webhook deliveries may reach the receiver the tests start on this machine;
# by default the backend refuses private addresses and unusual ports.
export OUTBOUND_ALLOWED_CIDRS="127.0.0.0/8"
export OUTBOUND_ALLOWED_PORTS="${E2E_HOOK_PORT:-18879}"

(cd "$BACKEND_DIR" && go build -o "$TMP_DIR/gophercrm" ./cmd/cake)
# Run from the scratch folder: Vite serves the UI in the tests, so the
# backend must not find a built ui/dist to serve.
unset UI_DIST_DIR
cd "$TMP_DIR"
"$TMP_DIR/gophercrm" migrations migrate
"$TMP_DIR/gophercrm" admin create --name "E2E Admin" --email admin@e2e.test --password "Password!123"
exec "$TMP_DIR/gophercrm" server -H 127.0.0.1 -p "$PORT"
