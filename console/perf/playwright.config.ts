import { defineConfig, devices } from "@playwright/test";

// The console's performance tests (make perf, E-590). A port of their own:
// make console-mock may be running.
const port = 5219;
export const built = process.env.CELL_PERF + "/console";

export default defineConfig({
  testDir: ".",
  testMatch: "pages.ts",
  outputDir: built + "-failed",
  timeout: 120_000,
  workers: 1,
  reporter: "line",
  // In UTC: elsewhere the first admin's browser sets a new cell's time zone, once (E-416).
  use: { ...devices["Desktop Chrome"], baseURL: `http://localhost:${port}`, timezoneId: "UTC" },
  webServer: {
    command: `npx vite build --config perf/vite.config.ts --outDir "${built}" --emptyOutDir --logLevel error && npx vite preview --config perf/vite.config.ts --outDir "${built}" --port ${port} --strictPort`,
    cwd: "..",
    url: `http://localhost:${port}`,
    reuseExistingServer: false,
    timeout: 120_000,
  },
});
