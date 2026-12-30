import { existsSync } from "node:fs";
import { chromium, defineConfig } from "@playwright/test";

// Pictures of what somebody just built, for whoever builds it to look at (make
// look, E-1900). A port and a made-up cell of their own: make console-mock may
// be running.
const port = 5226;
const desk = { viewport: { width: 1440, height: 900 } };

export default defineConfig({
  testDir: ".",
  outputDir: "../test-results/look",
  timeout: 90_000,
  fullyParallel: true,
  workers: 3,
  reporter: "line",
  use: {
    baseURL: `http://localhost:${port}`,
    timezoneId: "UTC",
    contextOptions: { reducedMotion: "reduce" },
    // A computer that has another build of the browser uses that one.
    launchOptions: { executablePath: existsSync(chromium.executablePath()) ? undefined : "/opt/pw-browsers/chromium" },
  },
  projects: [
    { name: "dark", use: { ...desk, colorScheme: "dark" } },
    { name: "light", use: { ...desk, colorScheme: "light" } },
    { name: "phone", use: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, colorScheme: "dark" } },
  ],
  webServer: {
    command: `npx vite --mode mock --port ${port} --strictPort --logLevel error`,
    cwd: "..",
    url: `http://localhost:${port}`,
    reuseExistingServer: false,
    stderr: "ignore", // the mock repeats there what the pages log
  },
});
