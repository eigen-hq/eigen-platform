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
  projects: [
    { name: "first day", testMatch: "stories/first-day.story.ts" },
    { name: "problems", testMatch: "problems/problems.spec.ts", dependencies: ["first day"] },
  ],
});
