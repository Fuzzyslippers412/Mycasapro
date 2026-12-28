import { defineConfig } from "@playwright/test";
import { apiPort, smtpPort, webPort, webURL } from "./e2e/ports";

// Runs the real API with its memory store, and the real web app. Nothing is mocked.
// Uses installed Google Chrome, so there is no browser to download.
export default defineConfig({
  testDir: "./e2e",
  workers: 1,
  timeout: 90_000,
  expect: { timeout: 10_000 },
  forbidOnly: Boolean(process.env.CI),
  reporter: "list",
  use: { baseURL: webURL, channel: "chrome", screenshot: "only-on-failure", trace: "retain-on-failure" },
  projects: [
    { name: "phone", use: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true } },
    { name: "desktop", use: { viewport: { width: 1280, height: 800 } } },
  ],
  webServer: [
    {
      command: "go run ./cmd/server",
      cwd: "../app",
      stderr: process.env.CI ? "pipe" : "ignore",
      url: `http://127.0.0.1:${apiPort}/healthz`,
      timeout: 120_000,
      env: {
        APP_ADDR: `127.0.0.1:${apiPort}`,
        APP_STORE_BACKEND: "memory",
        APP_DATABASE_URL: "",
        APP_UPLOAD_DIR: "../web/test-results/uploads",
        APP_WEB_URL: webURL,
        APP_ALLOWED_ORIGINS: webURL,
        APP_PAYMENTS_PROVIDER: "disabled",
        APP_MAIL_MODE: "smtp",
        APP_MAIL_FROM_EMAIL: "hello@example.test",
        APP_SMTP_HOST: "127.0.0.1",
        APP_SMTP_PORT: String(smtpPort),
        APP_SMTP_TLS_MODE: "none",
      },
    },
    {
      command: `npx next dev --port ${webPort}`,
      url: webURL,
      timeout: 120_000,
      env: { MYCASAPRO_INTERNAL_API_URL: `http://127.0.0.1:${apiPort}`, NEXT_TELEMETRY_DISABLED: "1" },
    },
  ],
});
