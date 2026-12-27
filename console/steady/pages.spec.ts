// Do the pages hold still while they load (E-1360)? Each opens twice, on a
// cell that takes its time: as for somebody who is here for the first time,
// and as the day after, when the console knows how much room each part takes.
// The window is as high as a page, so what moves further down counts too.
import { writeFileSync } from "node:fs";
import { expect, test, type Page, type Request } from "@playwright/test";
import { PLACES } from "../a11y/places";

/** What one row more or less moves is no jump: 49 px with the letters GitHub's machines have. */
const LIMIT = 52;
/** The first time only what one sees at once has to stand still: how long a list gets nobody knows beforehand. */
const SEEN = 800;
type Jump = { part: string; px: number; from: number; to: number; ms: number };

/** Notes in the page what moved, by how much and when. */
const watch = () => {
  const jumps: Jump[] = ((window as unknown as { jumps: Jump[] }).jumps = []);
  type Shift = PerformanceEntry & { sources: { node: Node | null; previousRect: DOMRectReadOnly; currentRect: DOMRectReadOnly }[] };
  new PerformanceObserver((list) => {
    for (const e of list.getEntries() as Shift[])
      for (const { node, previousRect: was, currentRect: is } of e.sources) {
        // What came or went did not move, and what is drawn moves on purpose.
        const el = node instanceof Element ? node : node?.parentElement;
        const px = Math.round(Math.abs(is.top - was.top));
        if (!el || !was.height || !is.height || px < 2 || el.closest("svg, [aria-hidden=true], .alone") || el.querySelector(":scope > [data-waiting]")) continue;
        const heading = el.querySelector("h1, h2, h3")?.textContent ?? el.textContent ?? "";
        jumps.push({ part: `${el.localName}.${el.classList[0] ?? ""} "${heading.trim().replace(/\s+/g, " ").slice(0, 40)}"`, px, from: Math.round(was.top), to: Math.round(is.top), ms: Math.round(e.startTime) });
      }
  }).observe({ type: "layout-shift", buffered: true });
};

/** Opens the page and waits until it asks for nothing more. */
async function open(page: Page, path: string, ready: string) {
  let last = Date.now(), flying = 0;
  const api = (r: Request) => /\/v0\//.test(r.url()) && !/\/(events|stream)$/.test(r.url());
  const ended = (r: Request) => void (api(r) && (flying--, (last = Date.now())));
  const asked = (r: Request) => void (api(r) && (flying++, (last = Date.now())));
  page.on("request", asked).on("requestfinished", ended).on("requestfailed", ended);
  await page.goto(path);
  await page.locator(ready).first().waitFor();
  const end = Date.now() + 10_000; // some ask again every few seconds
  while ((flying || Date.now() - last < 700) && Date.now() < end) await page.waitForTimeout(50);
  page.off("request", asked).off("requestfinished", ended).off("requestfailed", ended);
  return page.evaluate(() => (window as unknown as { jumps: Jump[] }).jumps);
}

// Apps that say more than most on their first screen: one of a person's own that
// looked for the internet, and one that shares its everyday name with another.
const MORE = [
  { name: "An app of somebody's own", path: "/apps/standup", ready: ".deeds" },
  { name: "An app with a name of its own", path: "/apps/umami", ready: ".deeds" },
];
for (const place of [...PLACES.filter((p) => !p.opener && !p.html), ...MORE])
  test(place.name, async ({ page, context, baseURL }, info) => {
    await page.addInitScript(watch);
    await context.addCookies([{ name: "mock-slow", value: "0.5", url: baseURL! }]);
    const first = await open(page, place.path, place.ready!);
    await page.goto("about:blank");
    const again = await open(page, place.path, place.ready!);
    if (process.env.OUT) writeFileSync(`${process.env.OUT}/${info.project.name}-${place.name.replace(/\W+/g, "-")}.json`, JSON.stringify({ first, again }));
    const far = (list: Jump[]) => list.filter((j) => j.px > LIMIT).sort((a, b) => b.px - a.px).slice(0, 5).map((j) => `${j.part} moved ${j.px} px, from ${j.from} to ${j.to}, after ${j.ms} ms`);
    expect.soft(far(first.filter((j) => j.from < SEEN)), "opened for the first time, the page jumps").toEqual([]);
    expect.soft(far(again), "opened again, the page jumps").toEqual([]);
  });

// An app that is set up anew does not answer for a moment, and Start says so.
// Whoever is about to press a button there hits it all the same (E-1338).
test("Start stays where it is when an app stops answering and answers again", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "mock-state", value: "calm", url: baseURL! }]);
  let away = false;
  await page.route("**/v0/inbox", async (route) => {
    const answer = await route.fetch(), inbox = await answer.json();
    await route.fulfill({ response: answer, json: { ...inbox, unreached: away ? [{ app: "crm", title: "Eigen CRM" }] : [] } });
  });
  await page.clock.install();
  await page.goto("/");
  const invite = page.getByRole("link", { name: "Invite someone" }), note = page.getByText("Eigen CRM does not answer right now");
  await invite.waitFor();
  const places = () => page.locator(".wish > *, .cgrid > *").evaluateAll((all) => all.map((e) => Math.round(e.getBoundingClientRect().top + scrollY)));
  await page.clock.runFor(1000);
  const before = await places();
  for (away of [true, false]) {
    await page.clock.fastForward(31_000); // Start asks again every half minute
    await expect(note).toHaveCount(away ? 1 : 0);
    expect(await places(), away ? "it stopped answering" : "it answers again").toEqual(before);
  }
});

// Asked before there is an address, people answer what the address says anyway (E-1339).
test("The invite asks who it is only once an address is there, and nothing moves", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" }); // the sheet grows while it opens
  await page.goto("/team");
  await page.getByRole("button", { name: "Invite someone" }).first().click();
  const sheet = page.getByRole("dialog"), asks = sheet.getByRole("button", { name: "From outside" });
  const line = sheet.getByLabel("Name or mail address"), send = sheet.getByRole("button", { name: /^Invite/ });
  const room = async () => Math.round((await send.boundingBox())!.y - (await line.boundingBox())!.y);
  await expect(line).toBeVisible();
  await expect(asks).toHaveCount(0);
  const before = await room(), still = async () => expect(Math.abs((await room()) - before), "the button moved").toBeLessThan(3); // half pixels round both ways
  await line.fill("Nina Koch");
  await expect(asks).toHaveCount(0);
  await still();
  await line.fill("nina@gmail.com");
  await expect(asks).toBeVisible();
  await still();
  // Another company's address opens the choice of apps, and the line stays under one's fingers (E-1362).
  const top = async () => (await line.boundingBox())!.y, was = await top();
  await line.fill("carla@neumann-tax.example");
  await expect(sheet.getByText("Opens only", { exact: true })).toBeVisible();
  expect(Math.abs((await top()) - was), "the line moved").toBeLessThan(3);
});

// The whole line of a deleted folder brings it back, not only its button (E-1361).
test("Pressing a deleted folder brings it back", async ({ page }) => {
  await page.goto("/backups");
  const back = page.locator("#back");
  await back.getByRole("button", { name: /^A file/ }).click();
  await back.getByRole("button", { name: "Nextcloud" }).click();
  const line = page.getByRole("treeitem").filter({ hasText: "Scans" });
  const name = line.getByText("Scans").first();
  await name.scrollIntoViewIfNeeded();
  const at = (await name.boundingBox())!;
  await page.mouse.move(at.x + 5, at.y + 5);
  await page.mouse.down();
  await page.waitForTimeout(200); // a finger stays a moment, and the button has moved by then
  await page.mouse.up();
  await expect(line.getByRole("button", { name: "Bring back Scans" })).toHaveCount(0);
});

// The page of an app once ended its own reloads with the first answer: what a
// press did never showed, and what it reads second never came.
test("The page of an app reads on while it is open", async ({ page }) => {
  await page.clock.install();
  const asked: string[] = [];
  page.on("request", (r) => asked.push(new URL(r.url()).pathname));
  const times = (path: string) => () => asked.filter((p) => p === path).length;
  await page.goto("/apps/nextcloud");
  // The second round: how busy it was, and who gets in.
  await expect.poll(times("/v0/apps/nextcloud/usage")).toBeGreaterThan(0);
  await expect.poll(times("/v0/boundary")).toBeGreaterThan(0);
  const before = times("/v0/apps/nextcloud")();
  await page.clock.fastForward(16_000);
  await expect.poll(times("/v0/apps/nextcloud")).toBeGreaterThan(before);
});

test("The last click decides which page is there", async ({ page }) => {
  await page.goto("/apps");
  // What the page says once it has read, not while it still looks.
  const title = page.locator("main h1:not([data-waiting] *)");
  const apps = await title.first().textContent();
  // The code of the other page is still on its way when the person changes their mind.
  await page.route("**/Backups*", async (r) => {
    await new Promise((go) => setTimeout(go, 200));
    await r.continue();
  });
  // Pressed on the page itself: on a phone the menu lies over it.
  await page.evaluate(() => {
    for (const href of ["/backups", "/apps"]) {
      const a = Object.assign(document.createElement("a"), { href });
      document.body.append(a);
      a.click();
      a.remove();
    }
  });
  await page.waitForTimeout(1000);
  await expect(page).toHaveURL(/\/apps$/);
  await expect(title.first()).toHaveText(apps!);
});
