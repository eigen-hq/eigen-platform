import { existsSync } from "node:fs";
import { chromium, defineConfig } from "@playwright/test";

// What a page does with an answer no cell gives when asked (make pages). A port
// and a made-up cell of their own: make console-mock may be running.
const port = 5225;

export default defineConfig({
  testDir: ".",
  outputDir: "../test-results/pages",
  timeout: 60_000,
  // The dev server hands a page out in hundreds of files: with four at once on a small computer the first look takes five seconds.
  expect: { timeout: 15_000 },
  fullyParallel: true,
  workers: 4,
  reporter: "line",
  use: {
    baseURL: `http://localhost:${port}`,
    viewport: { width: 1280, height: 800 },
    timezoneId: "UTC",
    contextOptions: { reducedMotion: "reduce" },
    // A computer that has another build of the browser uses that one.
    launchOptions: { executablePath: existsSync(chromium.executablePath()) ? undefined : "/opt/pw-browsers/chromium" },
  },
  webServer: {
    command: `npx vite --mode mock --port ${port} --strictPort --logLevel error`,
    cwd: "..",
    url: `http://localhost:${port}`,
    reuseExistingServer: false,
    stderr: "ignore", // the mock repeats there what the pages log
  },
});
