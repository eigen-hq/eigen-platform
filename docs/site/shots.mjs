// Pictures of the console for the guide (E-1850), taken from the console as it
// is, in the mock's made-up company on a day without trouble. Where a page's
// first steps open a page of the console, that page is taken in the reader's
// language, with a ring around the first thing the steps tell one to press.
// Nobody makes or updates them: docs.yml takes all of them anew each time.
//   node shots.mjs [slug ...]     (readme: those of the README on GitHub)
// The console's packages and a Chromium are needed (npm ci in console).
import { spawn } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import sharp from "sharp";
import { LANGS, firstSteps } from "./steps.mjs";

const here = dirname(fileURLToPath(import.meta.url));
const consoleDir = join(here, "../../console");
const { chromium } = createRequire(join(consoleDir, "package.json"))("@playwright/test");
const only = process.argv.slice(2);
const out = join(here, "public/console");
const SIZE = { width: 1120, height: 720 };

const guide = join(here, "../guide");
const jobs = [];
for (const lang of Object.keys(LANGS)) {
  for (const f of readdirSync(join(guide, LANGS[lang].dir)).filter((f) => f.endsWith(".md") && f !== "README.md")) {
    const slug = f.slice(0, -3);
    if (only.length && !only.includes(slug)) continue;
    const steps = firstSteps(readFileSync(join(guide, LANGS[lang].dir, f), "utf8"));
    if (steps) jobs.push({ lang, slug, ...steps });
  }
}

// What docs/setup shows with <!-- shot: name -->: a cell right after its install.
const NEW = { setup: "/setup" };
for (const [slug, route] of Object.entries(NEW)) {
  if (!only.length || only.includes(slug)) for (const lang of Object.keys(LANGS)) jobs.push({ lang, slug, route, labels: [], fresh: true });
}

// What the README on GitHub shows. It links to them here, so they never grow
// old there either. The first is the whole window, the others the page alone.
const README = { overview: "/", app: "/apps/nextcloud", backups: "/backups", security: "/security", machines: "/machines" };
for (const [slug, route] of Object.entries(README)) {
  if (!only.length || only.includes("readme")) jobs.push({ lang: "en", slug, route, labels: [], readme: true });
}

const servers = {};
const browser = await chromium.launch({
  executablePath: existsSync(chromium.executablePath()) ? undefined : "/opt/pw-browsers/chromium",
  args: ["--host-resolver-rules=MAP *.example.com 127.0.0.1", `--unsafely-treat-insecure-origin-as-secure=${Object.keys(LANGS).flatMap((l) => [origin(l), origin(l, true)]).join(",")}`],
});
function origin(lang, fresh = false) {
  return `http://console.${LANGS[lang].domain}:${(fresh ? 5250 : 5240) + Object.keys(LANGS).indexOf(lang)}`;
}

/** The first of these labels one can press on the page, and see without opening anything. */
async function target(page, labels) {
  for (const label of labels) {
    for (const role of ["button", "link", "tab"]) {
      // A tile says more behind its name: "Change server, with all that runs here".
      const starts = new RegExp(`^\\s*${label.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}(\\s|$)`);
      const exact = await page.getByRole(role, { name: label, exact: true }).all();
      for (const el of [...exact, ...(await page.locator("main").getByRole(role, { name: starts }).all())]) {
        if (!(await el.isVisible())) continue;
        await el.evaluate((e) => {
          const r = e.getBoundingClientRect();
          if (r.top < 60 || r.bottom > innerHeight - 60) e.scrollIntoView({ block: "center" });
        });
        await page.waitForTimeout(400);
        const box = await el.boundingBox();
        if (box && box.y >= 0 && box.y + box.height <= SIZE.height && box.width < 700) return { label, box };
      }
    }
  }
}

async function shoot({ lang, slug, route, labels, fresh, readme }) {
  const size = !readme ? SIZE : route === "/" ? { width: 1280, height: 800 } : { width: 1280, height: 860 };
  const context = await browser.newContext({ viewport: size, deviceScaleFactor: 2, reducedMotion: "reduce", timezoneId: "UTC", locale: lang });
  if (!fresh) await context.addCookies([{ name: "mock-state", value: "calm", url: origin(lang) }]);
  const page = await context.newPage();
  try {
    await page.goto(origin(lang, fresh) + route);
    await page.locator("main h1, h1").first().waitFor({ timeout: 40_000 });
    await page.waitForTimeout(readme ? 5000 : 2500);
    const at = await target(page, labels);
    if (at) {
      await page.evaluate(({ x, y, width, height }) => {
        const ring = document.createElement("div");
        ring.style.cssText = `position:fixed;z-index:99999;pointer-events:none;box-sizing:border-box;left:${x - 7}px;top:${y - 7}px;width:${width + 14}px;height:${height + 14}px;border:3px solid #2fd68b;border-radius:${Math.min(22, (height + 14) / 2)}px;box-shadow:0 0 0 5px #2fd68b40`;
        document.body.append(ring);
      }, at.box);
    }
    // A solid picture (.dio) is painted late without a graphics card: until then its
    // canvas has the size every canvas starts with, as in console/look/look.spec.ts.
    await page.waitForFunction(() => [...document.querySelectorAll(".dio canvas")].every((c) => !c.offsetWidth || c.width !== 300 || c.height !== 150), null, { timeout: 40_000 });
    if (await page.locator(".dio canvas").count()) await page.waitForTimeout(1500); // It fills up to its level.
    // A page alone is cut out of the window, and the picture gets round corners of
    // its own: the sheet's would leave black between the two.
    if (readme && route !== "/") await page.evaluate(() => { for (const e of document.querySelectorAll(".sheet, .aur")) e.style.borderRadius = "0"; });
    const png = await page.screenshot();
    if (readme) {
      const main = await page.locator("main").boundingBox();
      const left = route === "/" ? 0 : Math.round(main.x * 2), width = size.width * 2 - left, height = size.height * 2;
      // Near lossless: the soft light behind the headline turns into blocks otherwise.
      const corners = Buffer.from(`<svg width="${width}" height="${height}"><rect width="${width}" height="${height}" rx="36"/></svg>`);
      mkdirSync(join(out, "readme"), { recursive: true });
      await sharp(png).extract({ left, top: 0, width, height }).composite([{ input: corners, blend: "dest-in" }]).webp({ nearLossless: true, quality: 60 }).toFile(join(out, "readme", `${slug}.webp`));
      return { readme };
    }
    mkdirSync(join(out, lang), { recursive: true });
    await sharp(png).webp({ quality: 82 }).toFile(join(out, lang, `${slug}.webp`));
    return { lang, slug, route, label: at?.label, page: (await page.title()).split(" · ")[0] };
  } finally {
    await context.close();
  }
}

const shots = {};
try {
  for (const fresh of [false, true]) for (const lang of Object.keys(LANGS)) {
    if (!jobs.some((j) => j.lang === lang && !!j.fresh === fresh)) continue;
    const at = new URL(origin(lang, fresh));
    // detached: a group of its own, so that npx takes vite along when it ends.
    servers[at.port] = spawn("npx", ["vite", "--mode", "mock", "--port", at.port, "--strictPort", "--host", "127.0.0.1", "--logLevel", "error"], {
      cwd: consoleDir, detached: true, stdio: "ignore", env: { ...process.env, CELL_LANG: lang, __VITE_ADDITIONAL_SERVER_ALLOWED_HOSTS: at.hostname, ...(fresh && { MOCK_NEW: "1" }) },
    });
    let up = false;
    for (let i = 0; i < 60 && !up; i++) {
      up = await fetch(`http://127.0.0.1:${at.port}/`).then((r) => r.ok, () => false);
      if (!up) await new Promise((r) => setTimeout(r, 1000));
    }
    if (!up) throw new Error(`the console's mock did not start in ${lang}`);
  }
  if (!only.length) rmSync(out, { recursive: true, force: true });
  // The first look makes the dev server build the page: alone, then several at once.
  const done = async (job) => {
    const s = await shoot(job).catch(() => shoot(job));
    if (s.readme) return;
    (shots[s.lang] ??= {})[s.slug] = { route: s.route, label: s.label, page: s.page };
  };
  const rest = [...jobs];
  for (const fresh of [false, true]) for (const lang of Object.keys(LANGS)) {
    const i = rest.findIndex((j) => j.lang === lang && !!j.fresh === fresh);
    if (i >= 0) await done(rest.splice(i, 1)[0]);
  }
  await Promise.all(Array.from({ length: 4 }, async () => {
    for (let j = rest.shift(); j; j = rest.shift()) await done(j);
  }));
} finally {
  await browser.close();
  for (const s of Object.values(servers)) process.kill(-s.pid);
}
const list = join(out, "shots.json");
const before = only.length && existsSync(list) ? JSON.parse(readFileSync(list, "utf8")) : {};
for (const lang of Object.keys(shots)) before[lang] = { ...before[lang], ...shots[lang] };
writeFileSync(list, JSON.stringify(before, null, 1));
for (const [lang, all] of Object.entries(shots)) {
  const n = Object.values(all);
  console.log(`${lang}: ${n.length} pictures, ${n.filter((s) => s.label).length} with a ring`);
}
