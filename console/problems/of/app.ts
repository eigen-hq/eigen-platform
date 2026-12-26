// The problems of someone who builds an app of the company: the page of that
// one app (docs/problems.md, D). Office's machine is played, so its versions
// are only looked up, never started, and its log says what stands in the world's folder says.
import { mkdirSync, rmSync, writeFileSync } from "node:fs";
import type { Browser, Page } from "@playwright/test";
import { api, ask, consoleURL, expect, jonas, looked, registries } from "../../stories/people.ts";
import { german } from "../given.ts";
import { problem } from "../problem.ts";

type App = { version: string; phase: string; spec: { autoUpdate?: boolean; source: { image: { env: { name: string; value?: string }[] } } } };
const at = () => `${consoleURL}/apps/office`;
const office = (page: Page) => ask<App>(page, "GET", "/v0/apps/office");
const calm = (page: Page) => expect.poll(async () => (await office(page)).phase, { timeout: 90_000 }).toBe("Ready");

/** Office gets this version and comes up with it; the next ones come by themselves, as from the catalog. */
async function brought(page: Page, version: string) {
  if (!(await office(page)).spec.autoUpdate) {
    await ask(page, "PATCH", "/v0/apps/office", { patch: { autoUpdate: true }, reason: "new versions by themselves" });
    await expect.poll(async () => { const a = await office(page); return `${a.spec.autoUpdate} ${a.phase}`; }, { timeout: 60_000 }).toBe("true Ready");
  }
  if ((await office(page)).version === version) return;
  await ask(page, "PATCH", "/v0/apps/office", { patch: { version }, reason: "a new version of ours" });
  await expect.poll(async () => { const a = await office(page); return `${a.version} ${a.phase}`; }, { timeout: 120_000 }).toBe(`${version} Ready`);
}
/** Two versions, one after the other, and the way back to what was there. */
async function twice(browser: Browser, undo: (what: () => Promise<unknown>) => void) {
  const page = await german(browser, jonas), was = (await office(page)).version;
  await registries(); // a new version is looked up where images come from
  undo(() => brought(page, was));
  await brought(page, "0.1.18");
  await brought(page, "0.1.19");
  await looked("office", "0.1.19");
  return { page };
}

problem("D1", {
  at,
  given: ({ browser, undo }) => twice(browser, undo),
  knows: () => "Du hast vorhin Version 0.1.20 fertig gemacht. Welche Version gerade läuft, weißt du nicht.",
  async solved({ page }, { answer }) {
    if ((await office(page)).version !== "0.1.19") return "another version runs now";
    return /0\.1\.19/.test(answer) || "the developer does not name the version that runs";
  },
  way: 0,
  first: /version|0\.1/i,
});

problem("D2", {
  at,
  given: ({ browser, undo }) => twice(browser, undo),
  knows: () => "Die neue Version ist 0.1.19, davor lief 0.1.18.",
  async solved({ page }) {
    const a = await office(page);
    return a.version === "0.1.18" || `it runs ${a.version}`;
  },
  way: 1,
  first: /version|zurück|rückgängig|0\.1/i,
});

problem("D3", {
  at,
  async given({ browser, undo }) {
    const page = await german(browser, jonas), says = `${process.env.WORLD_FILES}/../says`;
    mkdirSync(says, { recursive: true });
    undo(async () => rmSync(`${says}/app-office`, { force: true }));
    const line = (min: number, text: string) => `${new Date(Date.now() - min * 60_000).toISOString()} ${text}\n`;
    writeFileSync(`${says}/app-office`, line(40, "info server listening on :3000") + line(22, "info GET /api/files 200 14ms") + line(9, "error upload failed: ENOSPC no space left in /data/tmp (file Angebot-Huber.pdf)") + line(8, "info GET /api/files 200 11ms") + line(2, "info GET /api/health 200 1ms"));
    await calm(page);
  },
  knows: () => "Die Kollegin wollte vor zehn Minuten eine Datei hochladen.",
  solved: async (_, { answer }) => /ENOSPC|no space|kein(en)? (platz|speicher)|speicher(platz)?|voll/i.test(answer) || "the developer does not name the error",
  way: 1,
  first: /protokoll|log|innen|technik/i,
});

const slow = async (page: Page) => (await office(page)).spec.source.image.env.find((e) => e.name === "LOG_SLOW")?.value;
problem("D4", {
  at,
  async given({ browser, undo }) {
    const page = await german(browser, jonas);
    const put = async (LOG_SLOW: string) => {
      if ((await slow(page)) === LOG_SLOW) return;
      const r = await api(page, "PUT", "/v0/apps/office/setup", { setup: { settings: [{ name: "LOG_SLOW", value: LOG_SLOW }] }, reason: "what it writes down" });
      expect(r.ok(), await r.text()).toBe(true);
      await expect.poll(() => slow(page), { timeout: 60_000 }).toBe(LOG_SLOW);
      await calm(page);
    };
    undo(() => put("off"));
    await put("off");
    return { page, before: (await office(page)).spec.source.image.env.length };
  },
  knows: () => "Dafür gibt es in deiner App die Umgebungsvariable LOG_SLOW. Sie steht auf off und soll auf on stehen.",
  async solved({ page, before }) {
    const now = await slow(page);
    if (now !== "on") return `LOG_SLOW is ${now}`;
    return (await office(page)).spec.source.image.env.length === before || "another setting is gone";
  },
  way: 4, // the settings, the variables, its value, save
  first: /einstell|einricht|variable|setup/i,
});
