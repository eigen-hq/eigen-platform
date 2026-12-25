// The smoke test (make smoke): every page of the console opens. The first day
// (first-day.story.ts) runs before it: a new cell is installed, set up and
// has its people.
import type { Page } from "@playwright/test";
import { AREAS, MOVE, SETTINGS, START_TABS } from "../src/shell/nav.ts";
import { anna, consoleURL, expect, jonas, open } from "./people.ts";
import { test } from "./story.ts";

const pages = [...new Set([...START_TABS, ...AREAS.flatMap((a) => (typeof a === "string" ? [] : [a, ...a.tabs])), SETTINGS, MOVE].map((p) => p.href))];

test("every page of the console opens", async ({ browser }) => {
  const todo = [...pages];
  const wrong: string[] = [];
  const look = async (page: Page) => {
    // A cell takes 20 calls a second from one person, 200 at once
    // (internal/api/limits.go). No person opens pages that fast, a quick
    // computer does: then it waits for its turn.
    let calls = 0;
    const from = Date.now();
    page.on("request", (r) => new URL(r.url()).pathname.startsWith("/v0/") && calls++);
    for (let path = todo.shift(); path; path = todo.shift()) {
      const says = (what: string) => wrong.push(`${path}: ${what}`);
      const listen = [
        (m: { type(): string; text(): string }) => m.type() === "error" && !m.text().startsWith("Failed to load resource") && says(m.text()),
        (e: Error) => says(e.message),
        (r: { status(): number; url(): string }) => r.status() >= 400 && says(`${r.status()} ${r.url().replace(consoleURL, "")}`),
      ] as const;
      page.on("console", listen[0]).on("pageerror", listen[1]).on("response", listen[2]);
      await page.waitForTimeout(Math.max(0, (calls - 120) * 50 - (Date.now() - from)));
      await page.goto(path);
      await page
        .waitForFunction(() => document.querySelector("main h1:not([aria-busy=true])") && !document.querySelector("main [data-waiting]"), null, { timeout: 15_000 })
        .catch(() => says("still waits after 15 seconds"));
      const title = await page.evaluate(() => document.querySelector<HTMLElement>("main h1")?.innerText ?? "");
      if (/^(|Nothing lives here|This page is for.*|I could not.*)$/.test(title)) says(`its headline is "${title}"`);
      page.off("console", listen[0]).off("pageerror", listen[1]).off("response", listen[2]);
    }
  };
  // Two people side by side: nobody opens pages faster than the cell answers one.
  await Promise.all([look(await open(browser, anna)), look(await open(browser, jonas))]);
  expect(wrong).toEqual([]);
});
