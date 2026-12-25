import { defineConfig } from "@playwright/test";

// The way in, against a real identity (make a11y-signin, E-1092): test/signin.sh
// starts it with the cell's realm and theme and says where it is.
export default defineConfig({
  testDir: ".",
  globalSetup: "./identity.ts",
  outputDir: "../../test-results/a11y-signin",
  timeout: 20_000,
  fullyParallel: true,
  workers: 4,
  reporter: "list",
  use: { baseURL: process.env.IDENTITY_URL, contextOptions: { reducedMotion: "reduce" } },
  // Each tone and each language once: colors do not hang on the width.
  projects: [
    { name: "desk", metadata: { tone: "dark", lang: "de" }, use: { locale: "de-DE", viewport: { width: 1280, height: 800 } } },
    { name: "phone", metadata: { tone: "light", lang: "en" }, use: { locale: "en-US", viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true } },
  ],
});
