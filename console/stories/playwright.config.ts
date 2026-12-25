import { existsSync } from "node:fs";
import { chromium, defineConfig } from "@playwright/test";

// The stories of docs/stories.md, and the smoke test, in a whole cell on
// this computer (make stories, make smoke). test/world/run starts it and
// says in WORLD_* how to reach it.

// GitHub's computers take their time while they fetch the images of a whole
// cell; here a page that takes this long is one that hangs.
const slow = process.env.CI ? 4 : 1;

export default defineConfig({
  testDir: ".",
  outputDir: "../test-results/stories",
  // A way with Tab has many stops.
  timeout: slow * (process.env.KEYS ? 300_000 : 120_000),
  expect: { timeout: slow * 15_000 },
  // One cell for all: a story may change what the next one meets.
  workers: 1,
  reporter: [["list", { printSteps: !!process.env.RUN }], ["./report.ts"]],
  use: {
    baseURL: `https://console.${process.env.WORLD_DOMAIN}`,
    proxy: { server: process.env.WORLD_OUTSIDE ?? "" },
    // The world has an authority of its own.
    ignoreHTTPSErrors: true,
    viewport: { width: 1280, height: 800 },
    contextOptions: { reducedMotion: "reduce" },
    actionTimeout: slow * 15_000,
    navigationTimeout: slow * 60_000,
    trace: "retain-on-failure",
    // A computer that has another build of the browser uses that one.
    launchOptions: { executablePath: existsSync(chromium.executablePath()) ? undefined : "/opt/pw-browsers/chromium" },
  },
  projects: [
    // The first day opens the cell, one story after the other; everything else starts from there.
    { name: "first day", testMatch: "first-day.story.ts" },
    { name: "smoke", testMatch: "smoke.spec.ts", dependencies: ["first day"] },
    { name: "stories", testMatch: "*.story.ts", testIgnore: "first-day.story.ts", dependencies: ["first day"] },
    { name: "keeps", testMatch: "keeps/*.spec.ts", dependencies: ["first day"] },
  ],
});
