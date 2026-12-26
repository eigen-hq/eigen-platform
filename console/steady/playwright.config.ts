import { existsSync } from "node:fs";
import { chromium, defineConfig } from "@playwright/test";

// Whether pages hold still while they load (make steady). A port and a mock
// of their own: make console-mock may be running.
const port = 5223;

export default defineConfig({
  testDir: ".",
  outputDir: "../test-results/steady",
  timeout: 60_000,
  fullyParallel: true,
  workers: 4,
  reporter: "line",
  use: {
    baseURL: `http://localhost:${port}`,
    timezoneId: "UTC",
    // A computer that has another build of the browser uses that one.
    launchOptions: { executablePath: existsSync(chromium.executablePath()) ? undefined : "/opt/pw-browsers/chromium" },
  },
  projects: [
    { name: "desktop", use: { viewport: { width: 1440, height: 2600 } } },
    { name: "phone", use: { viewport: { width: 390, height: 3600 }, isMobile: true, hasTouch: true } },
  ],
  webServer: {
    command: `npx vite --mode mock --port ${port} --strictPort --logLevel error`,
    cwd: "..",
    url: `http://localhost:${port}`,
    reuseExistingServer: false,
    stderr: "ignore", // the mock repeats there what the pages log
  },
});
