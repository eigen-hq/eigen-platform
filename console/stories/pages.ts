// Every page of the console, opened one after the other for one person.
import type { Page } from "@playwright/test";
import { AREAS, MOVE, SETTINGS, START_TABS } from "../src/shell/nav.ts";

/** The pages the menu leads to. */
export const pages = [...new Set([...START_TABS, ...AREAS.flatMap((a) => (typeof a === "string" ? [] : [a, ...a.tabs])), SETTINGS, MOVE].map((p) => p.href))];

/** What kind of page an address leads to: of an app, a person or a change there are many, and all look alike. */
const kind = (path: string) => (pages.includes(path) ? path : path.split("/").map((part, i) => (i === 2 || /\d/.test(part) ? "*" : part)).join("/"));

/** Every page of the menu, or of what somebody finds in theirs, and of what they lead to one of each kind. Several people can take from it. */
export function everyKind(theirs = pages) {
  const todo = [...theirs], seen = new Set(theirs);
  return {
    next: () => todo.shift(),
    /** What a page leads to. */
    async more(page: Page) {
      for (const href of await page.locator("main a[href^='/']").evaluateAll((all) => all.map((a) => a.getAttribute("href")!))) {
        const path = href.split(/[?#]/)[0]!;
        if (seen.has(kind(path))) continue;
        seen.add(kind(path));
        todo.push(path);
      }
    },
  };
}

/**
 * Opens a page and waits until it says what it has to say; not when it still
 * waits after 15 seconds. A cell takes 20 calls a second from one person, 200
 * at once (internal/api/limits.go). No person opens pages that fast, a quick
 * computer does: then it waits for its turn.
 */
export function opener(page: Page) {
  let calls = 0;
  const from = Date.now();
  page.on("request", (r) => new URL(r.url()).pathname.startsWith("/v0/") && calls++);
  return async (path: string) => {
    await page.waitForTimeout(Math.max(0, (calls - 120) * 50 - (Date.now() - from)));
    await page.goto(path);
    return page
      .waitForFunction(() => document.querySelector("main h1:not([aria-busy=true])") && !document.querySelector("main [data-waiting]"), null, { timeout: 15_000 })
      .then(() => true, () => false);
  };
}
