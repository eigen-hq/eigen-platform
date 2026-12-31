// Whether the console moves without a hitch (E-1910): it opens each page as a
// person does, from the one before, moves the pointer over its pictures and
// writes down every frame that came late, what held it up, and how often each
// solid picture was drawn anew. Only a computer with a graphics card shows
// what a person sees; elsewhere the pictures stand still and only the page
// itself is measured.
//
//   node perf/smooth.ts [--only map,storage] [--out file.json] [--no-build] [--chrome] [--light] [--dir folder] [--port 5229]
import { spawn, spawnSync } from "node:child_process";
import { existsSync, writeFileSync } from "node:fs";
import { chromium, type Page } from "@playwright/test";

const arg = (name: string) => {
  const i = process.argv.indexOf(`--${name}`);
  return i < 0 ? undefined : (process.argv[i + 1] ?? "");
};
const has = (name: string) => process.argv.includes(`--${name}`);
const PORT = Number(arg("port") ?? 5229), DIR = arg("dir") ?? "../.perf/smooth", only = arg("only")?.split(",");
const PLACES: Record<string, string> = {
  start: "/", map: "/map", knowledge: "/knowledge", apps: "/apps", app: "/apps/nextcloud", catalog: "/catalog", installs: "/deploys", own: "/own", backups: "/backups", storage: "/storage", machines: "/machines", databases: "/databases", team: "/team", access: "/access", devices: "/devices", security: "/security", updates: "/updates", network: "/in-and-out", malware: "/malware", addresses: "/addresses", mail: "/mail", ai: "/ai", agents: "/agents", changes: "/changes", audit: "/audit", evidence: "/evidence", privacy: "/privacy",
};

/** Runs in the page before anything else: it notes what the browser says about each frame. */
function watch() {
  type Loaf = PerformanceEntry & { blockingDuration: number; renderStart: number; styleAndLayoutStart: number; scripts: { invoker: string; invokerType: string; sourceFunctionName: string; sourceURL: string; duration: number; forcedStyleAndLayoutDuration: number }[] };
  const w = window as unknown as { __smooth: { frames: number[]; loafs: object[]; drawn: [number, number, number][]; hot: number[] } }, me: (typeof w)["__smooth"] = { frames: [], loafs: [], drawn: [], hot: [] };
  w.__smooth = me;
  const tick = (t: number) => (me.frames.push(t), requestAnimationFrame(tick));
  requestAnimationFrame(tick);
  new PerformanceObserver((l) => {
    for (const e of l.getEntries() as Loaf[])
      me.loafs.push({ at: e.startTime, ms: e.duration, block: e.blockingDuration, layout: e.styleAndLayoutStart ? e.startTime + e.duration - e.styleAndLayoutStart : 0, by: e.scripts.map((s) => ({ ms: s.duration, forced: s.forcedStyleAndLayoutDuration, who: `${s.invoker} ${s.sourceFunctionName} ${s.sourceURL.split("/").pop()}` })).sort((a, b) => b.ms - a.ms).slice(0, 4) });
  }).observe({ type: "long-animation-frame", buffered: true });
  const ids = new WeakMap<object, number>();
  let n = 0;
  const p = ImageBitmapRenderingContext.prototype, was = p.transferFromImageBitmap;
  p.transferFromImageBitmap = function (b) {
    if (!ids.has(this)) ids.set(this, n++);
    if (b) me.drawn.push([ids.get(this)!, performance.now(), b.width]);
    return was.call(this, b);
  };
}

type Got = { frames: number[]; loafs: { at: number; ms: number; block: number; layout: number; by: { ms: number; forced: number; who: string }[] }[]; drawn: [number, number, number][] };
const from = (page: Page, t: number) => page.evaluate((t) => {
  const s = (window as unknown as { __smooth: Got }).__smooth;
  return { frames: s.frames.filter((x) => x >= t), loafs: s.loafs.filter((x) => x.at + x.ms >= t), drawn: s.drawn.filter((x) => x[1] >= t) };
}, t);
const now = (page: Page) => page.evaluate(() => performance.now());
const at = (l: number[], q: number) => (l.length ? l.toSorted((a, b) => a - b)[Math.min(l.length - 1, Math.floor(l.length * q))]! : 0);
const gaps = (l: number[]) => l.slice(1).map((x, i) => x - l[i]!);
const r1 = (n: number) => Math.round(n * 10) / 10;

function sum(g: Got, long: number) {
  const d = gaps(g.frames), pics = new Map<number, number[]>();
  for (const [id, t] of g.drawn) pics.set(id, [...(pics.get(id) ?? []), t]);
  return {
    fps: r1((d.length / (d.reduce((a, b) => a + b, 0) || 1)) * 1000), mid: r1(at(d, 0.5)), p95: r1(at(d, 0.95)), worst: r1(Math.max(0, ...d)),
    /** Frames that came more than half a frame late, and the time lost in all. */
    late: d.filter((x) => x > 25).length, lost: Math.round(d.reduce((a, x) => a + Math.max(0, x - 17), 0)),
    pictures: [...pics.values()].map((t) => ({ n: t.length, first: Math.round(t[0]! - (g.frames[0] ?? 0)), mid: r1(at(gaps(t), 0.5)), p95: r1(at(gaps(t), 0.95)), worst: r1(Math.max(0, ...gaps(t))) })),
    long: g.loafs.filter((x) => x.ms > long).sort((a, b) => b.ms - a.ms).slice(0, 4).map((x) => ({ at: Math.round(x.at - (g.frames[0] ?? 0)), ms: Math.round(x.ms), layout: Math.round(x.layout), by: x.by.map((b) => `${Math.round(b.ms)} (${Math.round(b.forced)}) ${b.who}`) })),
  };
}

if (!has("no-build")) {
  const env = { ...process.env, CELL_PERF: DIR };
  const b = spawnSync("npx", ["vite", "build", "--config", "perf/vite.config.ts", "--outDir", `${DIR}/console`, "--emptyOutDir", "--logLevel", "error"], { stdio: "inherit", env });
  if (b.status) process.exit(b.status);
}
const served = spawn("npx", ["vite", "preview", "--config", "perf/vite.config.ts", "--outDir", `${DIR}/console`, "--port", String(PORT), "--strictPort"], { stdio: "ignore", detached: true });
const end = () => {
  try {
    process.kill(-served.pid!);
  } catch {}
};
process.on("exit", end).on("SIGINT", () => process.exit(1));
const base = `http://localhost:${PORT}`;
for (let i = 0; ; i++) {
  if (await fetch(base).then((r) => r.ok, () => false)) break;
  if (i > 60) throw new Error("the made-up cell did not start");
  await new Promise((r) => setTimeout(r, 500));
}

const mac = process.platform === "darwin", own = "/opt/pw-browsers/chromium";
const browser = await chromium.launch({
  ...(has("chrome") ? { channel: "chrome" } : existsSync(own) ? { executablePath: own } : { channel: "chromium" }),
  args: [...(mac ? ["--use-angle=metal"] : []), "--enable-gpu", "--ignore-gpu-blocklist", ...(has("fast") ? ["--disable-frame-rate-limit", "--disable-gpu-vsync"] : [])],
});
const out: Record<string, unknown> = {};
const context = await browser.newContext({ viewport: { width: Number(arg("width") ?? 1512), height: Number(arg("height") ?? 860) }, deviceScaleFactor: 2, colorScheme: has("light") ? "light" : "dark", timezoneId: "UTC" });
await context.addCookies([{ name: "mock-slow", value: "0.2", url: base }]);
await context.addInitScript(watch);
if (has("light")) await context.addInitScript(() => localStorage.setItem("cell.look", JSON.stringify({ mode: "light" })));
const page = await context.newPage();
page.on("pageerror", (e) => console.error("page error:", e.message));
page.on("console", (m) => m.type() === "error" && console.error("console:", m.text()));
await page.goto(base);
await page.waitForSelector("main h1:not([aria-busy=true])");
out.gpu = await page.evaluate(() => {
  const g = document.createElement("canvas").getContext("webgl2"), x = g?.getExtension("WEBGL_debug_renderer_info");
  const name = g ? String(g.getParameter(x ? x.UNMASKED_RENDERER_WEBGL : g.RENDERER)) : "none";
  g?.getExtension("WEBGL_lose_context")?.loseContext();
  return name;
});
console.log(out.gpu);
await page.waitForTimeout(7000);

for (const [name, path] of Object.entries(PLACES)) {
  if (only && !only.includes(name)) continue;
  // As a press on a link does it.
  const away = path === "/" ? "/me" : "/";
  const go = async (href: string) => {
    const t = await page.evaluate((href) => {
      const a = Object.assign(document.createElement("a"), { href });
      document.querySelector("nav")!.append(a);
      const t = performance.now();
      a.click();
      a.remove();
      return t;
    }, href);
    await page.waitForFunction((h) => location.pathname === h, href);
    return t;
  };
  if (new URL(page.url()).pathname !== away) await go(away);
  await page.mouse.move(5, 5);
  await page.waitForTimeout(1500);
  let t = await go(path);
  await page.waitForTimeout(4500);
  const opened = sum(await from(page, t), 50);
  await page.screenshot({ path: `${DIR}/${name}.png`, scale: "css" });
  // Over everything that is drawn, as somebody who looks around: across it, and down its middle.
  const boxes = await page.evaluate(() => [...document.querySelectorAll<HTMLElement>("main .dio, main .dr, main canvas")].map((e) => e.getBoundingClientRect()).filter((r) => r.width > 160 && r.height > 100 && r.top < innerHeight - 80 && r.bottom > 80).map((r) => ({ x: r.left, y: Math.max(70, r.top), w: r.width, h: Math.min(innerHeight - 20, r.bottom) - Math.max(70, r.top) })));
  const seen = boxes.filter((b, i) => !boxes.slice(0, i).some((o) => Math.abs(o.x - b.x) < 30 && Math.abs(o.y - b.y) < 30)).slice(0, 3);
  if (!seen.length) seen.push({ x: 300, y: 200, w: 1000, h: 500 });
  t = await now(page);
  for (const b of seen) {
    const STEPS = 90;
    for (let i = 0; i <= STEPS; i++) {
      const k = i / STEPS;
      await page.mouse.move(b.x + b.w * (0.08 + 0.84 * k), b.y + b.h * (0.5 + 0.3 * Math.sin(k * Math.PI * 4)));
      await page.waitForTimeout(12);
    }
  }
  const over = sum(await from(page, t), 40);
  await page.mouse.move(5, 5);
  t = await now(page);
  await page.waitForTimeout(400);
  await page.mouse.move(800, 500);
  for (let i = 0; i < 24; i++) (await page.mouse.wheel(0, 90), await page.waitForTimeout(16));
  await page.waitForTimeout(300);
  const scrolled = sum(await from(page, t), 40);
  out[name] = { opened, over, scrolled };
  const say = (s: ReturnType<typeof sum>) => `${String(s.fps).padStart(5)} fps, worst ${String(s.worst).padStart(6)} ms, ${String(s.late).padStart(3)} late, ${String(s.lost).padStart(5)} ms lost${s.pictures.length ? `, pictures ${s.pictures.map((p) => `${p.n}x every ${p.mid}/${p.p95}/${p.worst} from ${p.first}`).join("; ")}` : ""}`;
  const held = (s: ReturnType<typeof sum>) => s.long.slice(0, 3).map((x) => `\n      ${x.ms} ms at ${x.at}, layout ${x.layout}: ${x.by.slice(0, 3).join(" | ").slice(0, 220)}`).join("");
  console.log(`${name}\n  opens    ${say(opened)}${held(opened)}\n  pointer  ${say(over)}${held(over)}\n  scrolls  ${say(scrolled)}${held(scrolled)}`);
}
writeFileSync(arg("out") ?? `${DIR}/smooth.json`, JSON.stringify(out, null, 2));
await browser.close();
process.exit(0);
