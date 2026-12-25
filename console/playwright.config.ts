import { existsSync } from "node:fs";
import { chromium, defineConfig, devices } from "@playwright/test";

// Runs against a cell's console (CONSOLE_URL); started by TestConsoleLogin
// in test/e2e, which creates the accounts and passes them in.
export default defineConfig({
  testDir: "tests",
  timeout: 60_000,
  retries: 0,
  // One cell, one identity server: parallel logins slow it past the waits.
  workers: 1,
  reporter: "line",
  use: {
    baseURL: process.env.CONSOLE_URL,
    // The local cell's certificates come from its own CA.
    ignoreHTTPSErrors: true,
    // The world's addresses open through its proxy (make e2e-world).
    proxy: process.env.WORLD_OUTSIDE ? { server: process.env.WORLD_OUTSIDE } : undefined,
    trace: "retain-on-failure",
    // A computer that has another build of the browser uses that one.
    launchOptions: { executablePath: existsSync(chromium.executablePath()) ? undefined : "/opt/pw-browsers/chromium" },
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
});
