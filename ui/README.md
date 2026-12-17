# GopherCRM 2.0 UI

React 19 + Vite UI for the GopherCRM 2.0 JSON API (`gophercrm-v2`), with a Storybook component library and a Playwright E2E suite.

```bash
npm install
npm run dev          # http://127.0.0.1:5173, proxies /api/v1 to the backend on port 8788
npm run build        # tsc --noEmit && vite build
npm run storybook    # http://localhost:6006
npm run test:e2e     # builds the backend, starts it on a fresh SQLite database, runs Chromium tests
```

## Environment variables

- `GOPHERCRM_API_DIR`: backend checkout used by the E2E suite, absolute or relative to this folder (default `../gophercrm-v2`)
- `VITE_API_ORIGIN`: backend the dev server proxies to (default `http://127.0.0.1:8788`)
- `PORT`: dev server port (default `5173`)
- `E2E_API_PORT`, `E2E_UI_PORT`: ports of the E2E servers (defaults `18877`, `15277`)
