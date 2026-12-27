import { defineConfig } from "@playwright/test";

// The tests drive the real app: its server build (Go tag "server") serves the
// UI over HTTP, on a data folder filled by cmd/demodata. No network is needed.
// `npm run e2e` builds both; e2e/app.ts starts one app per test file.
export default defineConfig({
  testDir: "./e2e",
  timeout: 45_000,
  workers: 2,
  reporter: process.env.CI ? [["github"], ["list"]] : "list",
  use: {
    viewport: { width: 1280, height: 800 },
    locale: "tr-TR",
    timezoneId: "Europe/Istanbul",
    trace: "off",
    launchOptions: process.env.PW_CHROMIUM ? { executablePath: process.env.PW_CHROMIUM } : {},
  },
});
