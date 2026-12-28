import { existsSync } from "node:fs";
import { chromium, defineConfig } from "@playwright/test";

// The console's accessibility tests (make a11y, E-591). A port of their own:
// make console-mock may be running. A mock of their own too, since it keeps
// in memory what a test answers.
const port = 5221;
const desk = { width: 1280, height: 800 };

export default defineConfig({
  testDir: ".",
  outputDir: "../test-results/a11y",
  timeout: 60_000,
  fullyParallel: true,
  workers: 2,
  reporter: "./report.ts",
  use: {
    baseURL: `http://localhost:${port}`,
    viewport: desk,
    // In UTC: elsewhere the first admin's browser sets a new cell's time zone, once (E-416).
    timezoneId: "UTC",
    // What a page looks like once it stands still; that it does is a check of its own.
    contextOptions: { reducedMotion: "reduce" },
    // A computer that has another build of the browser uses that one.
    launchOptions: { executablePath: existsSync(chromium.executablePath()) ? undefined : "/opt/pw-browsers/chromium" },
  },
  projects: [
    { name: "desktop", testMatch: "pages.spec.ts" },
    { name: "phone", testMatch: "pages.spec.ts", use: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true } },
    // Last: these answer what waits, and the other pages would show it. They find everything by its English name.
    ...(process.env.CELL_LANG ? [] : [{ name: "keyboard", testMatch: "keyboard.spec.ts", dependencies: ["desktop", "phone"] }]),
  ],
  webServer: {
    command: `npx vite --mode mock --port ${port} --strictPort --logLevel error`,
    cwd: "..",
    url: `http://localhost:${port}`,
    reuseExistingServer: false,
    stderr: "ignore", // the mock repeats there what the pages log
  },
});
