# GopherCRM 2.0 UI

React 19 + Vite UI for the GopherCRM 2.0 JSON API (the Go backend at the root of this repository), with a Storybook component library and a Playwright E2E suite.

```bash
npm install
npm run dev          # http://127.0.0.1:5173, proxies /api/v1 to the backend on port 8765
npm run build        # tsc --noEmit && vite build, into dist/
npm run storybook    # http://localhost:6006
npm run test:e2e     # builds the backend, starts it on a fresh SQLite database, runs Chromium tests
```

## Environment variables

- `GOPHERCRM_API_DIR`: backend used by the E2E suite, absolute or relative to this folder (default `..`, the root of this repository)
- `VITE_API_ORIGIN`: backend the dev server proxies to (default `http://127.0.0.1:8765`, where `cake server` listens)
- `PORT`: dev server port (default `5173`)
- `E2E_API_PORT`, `E2E_UI_PORT`: ports of the E2E servers (defaults `18877`, `15277`)

## Production

`npm run build` writes `dist/`. The backend serves it from its own origin when started with `UI_DIST_DIR=ui/dist` (or from a working directory that has `ui/dist`), so the UI and `/api/v1` need no proxy and no CORS setup.

## E2E suite

`e2e/start-backend.sh` builds the backend, runs it as in production (`DEBUG=false`, random secrets, a fresh SQLite database), migrates, and creates the administrator the tests sign in as with `cake admin create`. It opens public registration as sales staff, which the tests use for their other users, and raises the rate limits, since every test signs in from the same address.
