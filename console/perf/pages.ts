// How the console opens its pages (E-590): how long until a page says its
// headline, how long when a person comes back to it, how much code and style
// the browser loads for it, how many requests it makes and how often the same
// one, how often it works out its styles while nobody touches it, and the size
// of the built files. It only measures; make perf holds the figures against
// test/perf/limits.json.
import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import { expect, test, type Page, type Request } from "@playwright/test";
import { built } from "./playwright.config";

type Row = { section: string; name: string; got: Record<string, number>; note?: string };
const rows: Row[] = [];
// The fastest counts: other work on the machine only ever makes a page slower,
// a change of the console makes all of them slower.
const RUNS = 5;
// As the API answers since E-585, with some room: a fifth of what the mock
// knows of the time before.
const SLOW = "0.2";
// Where a person goes in between.
const AWAY = "/backups";
// The same pages as test/perf/perf.go.
const PAGES = { Start: "/", Apps: "/apps", Changes: "/changes", Security: "/security", Team: "/team", Map: "/map" };

/** What these built files weigh on the wire, in kB: brotli, as the API hands them out. */
const weigh = (files: string[]) => files.reduce((n, f) => n + readFileSync(`${built}/assets/${f}.br`).length, 0) / 1024;

/**
 * The time until the page says its headline, counted from its start or from
 * act: neither the one it waits with nor, after act, the page before it.
 */
const headline = (page: Page, act?: "back" | string) =>
  page.evaluate(async (act) => {
    const said = () => [...document.querySelectorAll("h1")].find((h) => !h.closest("[aria-busy=true]"));
    const before = act ? said() : undefined, from = act ? performance.now() : 0;
    if (act === "back") history.back();
    else if (act) document.querySelector<HTMLElement>(`nav a[href="${act}"]`)!.click();
    while (!said() || said() === before) await new Promise(requestAnimationFrame);
    return performance.now() - from;
  }, act);

for (const [name, path] of Object.entries(PAGES)) {
  test(name, async ({ browser, baseURL }) => {
    const open: number[] = [], back: number[] = [];
    let requests = 0, same = 0, kB = 0, note = "";
    for (let run = 0; run < RUNS; run++) {
      const context = await browser.newContext();
      await context.addCookies([{ name: "mock-slow", value: SLOW, url: baseURL! }]);
      const page = await context.newPage();
      const asked = new Map<string, number>();
      let last = Date.now(), flying = 0;
      const api = (r: Request) => r.url().startsWith(`${baseURL}/v0/`) && !r.url().endsWith("/v0/events");
      const ended = (r: Request) => void (api(r) && (flying--, (last = Date.now())));
      page.on("request", (r) => {
        if (!api(r)) return;
        const at = r.url().slice(baseURL!.length);
        asked.set(at, (asked.get(at) ?? 0) + 1);
        flying++;
      });
      page.on("requestfinished", ended).on("requestfailed", ended);
      await page.goto(path);
      open.push(await headline(page));
      const loaded = await page.evaluate(() => performance.getEntriesByType("resource").map((r) => r.name));
      kB = Math.max(kB, weigh(loaded.filter((u) => /\/assets\/[^/]+\.(js|css)$/.test(u)).map((u) => u.slice(u.lastIndexOf("/") + 1))));
      // Until nothing is asked any more; 5 s after it opened the console
      // reads ahead for other pages, which is not this page's.
      while (flying || Date.now() - last < 300) await page.waitForTimeout(50);
      expect(await page.evaluate(() => performance.now()), "the page still reads when the console starts to read ahead").toBeLessThan(5000);
      requests = Math.max(requests, [...asked.values()].reduce((a, b) => a + b, 0));
      const [most, n] = [...asked].sort((a, b) => b[1] - a[1])[0]!;
      if (n > same) ((same = n), (note = n > 1 ? `${most} ${n} times` : ""));

      await headline(page, AWAY);
      back.push(await headline(page, "back"));
      await context.close();
    }
    rows.push({ section: "console", name: `${name} page`, got: { kB, open: Math.min(...open), back: Math.min(...back), requests, same }, note });
  });
}

// A page left open: what moves by itself moves in few steps a second, so the
// computer rests (E-1126). After what plays once a page opens, and after the
// console has read ahead.
test("at rest", async ({ browser }) => {
  await Promise.all((["Apps", "Changes"] as const).map(async (name) => {
    const page = await browser.newPage(), devtools = await page.context().newCDPSession(page);
    await page.goto(PAGES[name]);
    await devtools.send("Performance.enable");
    const styles = async () => (await devtools.send("Performance.getMetrics")).metrics.find((m) => m.name === "RecalcStyleCount")!.value;
    await page.waitForTimeout(9000);
    const before = await styles();
    await page.waitForTimeout(5000);
    rows.push({ section: "rest", name: `${name} page`, got: { styles: Math.round((await styles() - before) / 5) } });
    await page.context().close();
  }));
});

test("the built files", () => {
  // What draws the solid pictures runs beside the page, in a worker, and only where there is one (E-1829): it is weighed by itself.
  const files = readdirSync(`${built}/assets`), drawing = files.filter((f) => /^painter-.*\.js$/.test(f));
  expect(drawing, "the painter's file").toHaveLength(1);
  const size = (end: string) => weigh(files.filter((f) => f.endsWith(end) && !drawing.includes(f)));
  rows.push({ section: "files", name: "JavaScript", got: { kB: size(".js") } }, { section: "files", name: "Solid pictures", got: { kB: weigh(drawing) } }, { section: "files", name: "Styles", got: { kB: size(".css") } });
});

test.afterAll(() => writeFileSync(`${process.env.CELL_PERF}/console.json`, JSON.stringify(rows, null, 2)));
