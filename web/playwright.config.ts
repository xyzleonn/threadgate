import { defineConfig, devices } from '@playwright/test';

const port = 8790;
// Test value for the throwaway database only.
export const password = 'e2e-only-password';

export default defineConfig({
  testDir: 'e2e',
  // All tests share one server and one database.
  workers: 1,
  use: { baseURL: `http://127.0.0.1:${port}`, locale: 'de-DE', trace: 'retain-on-failure' },
  webServer: {
    command: './e2e/server.sh',
    url: `http://127.0.0.1:${port}/api/health`,
    env: { E2E_PORT: String(port), E2E_PASSWORD: password },
    timeout: 120_000,
  },
  projects: [
    { name: 'desktop', use: { ...devices['Desktop Chrome'] } },
    // WebKit is the engine of Safari on the iPhone.
    { name: 'iphone', use: { ...devices['iPhone 13 mini'] } },
  ],
});
