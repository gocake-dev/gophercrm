#!/usr/bin/env bash
set -euo pipefail

PORT="${1:-18877}"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
UI_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

# Backend checkout: GOPHERCRM_API_DIR (absolute, or relative to the UI folder),
# by default the sibling folder ../gophercrm-v2.
API_DIR="${GOPHERCRM_API_DIR:-../gophercrm-v2}"
if ! BACKEND_DIR="$(cd "$UI_DIR" && cd "$API_DIR" 2> /dev/null && pwd)" || [ ! -d "$BACKEND_DIR/cmd/cake" ]; then
  echo "start-backend.sh: no GopherCRM backend at '$API_DIR'; set GOPHERCRM_API_DIR" >&2
  exit 1
fi

TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/gophercrm-v2-e2e.XXXXXX")"
trap 'rm -rf "$TMP_DIR"' EXIT

export DATABASE_URL="sqlite:///$TMP_DIR/e2e.sqlite"
export SECURITY_SALT="gophercrm-v2-e2e-salt-at-least-32-characters-long"
export JWT_SECRET="gophercrm-v2-e2e-jwt-secret-at-least-32-chars-long"
export CORS_ALLOWED_ORIGINS="http://127.0.0.1:15277,http://localhost:15277"
# Webhook deliveries may reach the receiver the tests start on this machine;
# by default the backend refuses private addresses and unusual ports.
export OUTBOUND_ALLOWED_CIDRS="127.0.0.0/8"
export OUTBOUND_ALLOWED_PORTS="${E2E_HOOK_PORT:-18879}"

cd "$BACKEND_DIR"
go build -o "$TMP_DIR/gophercrm-v2" ./cmd/cake
"$TMP_DIR/gophercrm-v2" migrations migrate
exec "$TMP_DIR/gophercrm-v2" server -H 127.0.0.1 -p "$PORT"
