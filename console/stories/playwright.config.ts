import { existsSync } from "node:fs";
import { chromium, defineConfig } from "@playwright/test";

// The stories of docs/stories.md, and the smoke test, in a whole cell on
// this computer (make stories, make smoke). test/world/run starts it and
// says in WORLD_* how to reach it.
export default defineConfig({
  testDir: ".",
  testMatch: ["*.story.ts", "smoke.spec.ts"],
  outputDir: "../test-results/stories",
  timeout: 120_000,
  expect: { timeout: 15_000 },
  // One cell for all: a story may change what the next one meets.
  workers: 1,
  reporter: [["list"], ["./report.ts"]],
  use: {
    baseURL: `https://console.${process.env.WORLD_DOMAIN}`,
    proxy: { server: process.env.WORLD_OUTSIDE ?? "" },
    // The world has an authority of its own.
    ignoreHTTPSErrors: true,
    viewport: { width: 1280, height: 800 },
    contextOptions: { reducedMotion: "reduce" },
    actionTimeout: 15_000,
    trace: "retain-on-failure",
    // A computer that has another build of the browser uses that one.
    launchOptions: { executablePath: existsSync(chromium.executablePath()) ? undefined : "/opt/pw-browsers/chromium" },
  },
  projects: [
    // The first day opens the cell, one story after the other; every other test starts from there.
    { name: "first day", testMatch: "first-day.story.ts" },
    { name: "stories", testIgnore: "first-day.story.ts", dependencies: ["first day"] },
  ],
});
