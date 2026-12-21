import { defineConfig, devices } from '@playwright/test';

const apiPort = process.env.E2E_API_PORT || '18877';
const uiPort = process.env.E2E_UI_PORT || '15277';
const uiBaseURL = `http://127.0.0.1:${uiPort}`;

export default defineConfig({
  testDir: './e2e/tests',
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: [['list']],
  timeout: 30_000,
  use: {
    baseURL: uiBaseURL,
    trace: 'on-first-retry',
    screenshot: 'only-on-failure',
    actionTimeout: 10_000,
    navigationTimeout: 20_000,
  },
  projects: [
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
    },
  ],
  webServer: [
    {
      command: `bash ./e2e/start-backend.sh ${apiPort}`,
      url: `http://127.0.0.1:${apiPort}/api/v1/health`,
      reuseExistingServer: false,
      timeout: 180_000,
      stdout: 'pipe',
      stderr: 'pipe',
    },
    {
      command: `VITE_API_ORIGIN=http://127.0.0.1:${apiPort} PORT=${uiPort} npm run dev -- --strictPort`,
      url: uiBaseURL,
      reuseExistingServer: false,
      timeout: 60_000,
      stdout: 'ignore',
      stderr: 'pipe',
    },
  ],
});
