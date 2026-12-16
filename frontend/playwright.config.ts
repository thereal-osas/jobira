import { defineConfig, devices } from "@playwright/test";

// End-to-end tests run the real frontend against a real API and database.
// Start the API first (see TESTING.md), then: npm run test:e2e
const apiUrl = process.env.E2E_API_URL ?? "http://localhost:8080";
const baseURL = process.env.E2E_BASE_URL ?? "http://localhost:5173";

// E2E_LAUNCH_MODE=waitlist runs only the pre-launch spec, against an API
// started with LAUNCH_MODE=waitlist. Normal runs skip it.
const waitlistRun = process.env.E2E_LAUNCH_MODE === "waitlist";

export default defineConfig({
  testDir: "./e2e",
  ...(waitlistRun ? { testMatch: /launch\.spec\.ts/ } : { testIgnore: /launch\.spec\.ts/ }),
  globalSetup: "./e2e/global-setup.ts",
  fullyParallel: false,
  workers: 1,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  timeout: 45_000,
  expect: { timeout: 10_000 },
  use: {
    baseURL,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  projects: [
    { name: "desktop", use: { ...devices["Desktop Chrome"] } },
    { name: "mobile", use: { ...devices["Pixel 7"] }, grep: /@mobile/ },
  ],
  webServer: process.env.E2E_BASE_URL
    ? undefined
    : {
        command: "npm run dev -- --port 5173 --strictPort",
        url: baseURL,
        reuseExistingServer: true,
        env: { VITE_API_URL: apiUrl },
        timeout: 120_000,
      },
});
