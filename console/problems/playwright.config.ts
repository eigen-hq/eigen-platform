import { defineConfig } from "@playwright/test";
import stories from "../stories/playwright.config.ts";

// make problems: the world and the first day are those of the stories, and a
// test person takes the time they take.
export default defineConfig({
  ...stories,
  testDir: "..",
  outputDir: `../test-results/problems-${process.env.RUN ?? "all"}`,
  timeout: 60 * 60_000,
  reporter: [["line"]],
  // The browser's own fields for a day or a time speak its language, not the page's.
  // And their computer stands in Cologne: the setup takes the cell's time zone from it.
  use: { ...stories.use, timezoneId: "Europe/Berlin", launchOptions: { ...stories.use?.launchOptions, env: { ...process.env, LANGUAGE: "de" } } },
  projects: [
    { name: "first day", testMatch: "stories/first-day.story.ts" },
    { name: "problems", testMatch: "problems/problems.spec.ts", dependencies: ["first day"] },
  ],
});
