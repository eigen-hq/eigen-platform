// Takes the pictures of make look. It judges nothing: whoever built it does,
// by "Look at your own work" in CLAUDE.md.
//   RUN=Backups       every page and window with that in its name (a11y/places.ts)
//   PAGE=/apps/wiki   any address of the console
//   CLI="apps list"   what the command prints, in a terminal 100 wide (COLS)
import { execFile } from "node:child_process";
import { mkdirSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";
import { test, type Page } from "@playwright/test";
import { calm, visit } from "@cell/ui/a11y";
import { PLACES, type Place } from "../a11y/places";

const { RUN, PAGE, CLI } = process.env;
const COLS = process.env.COLS || "100";
const root = fileURLToPath(new URL("../../", import.meta.url));
const OUT = `${root}.look`;
mkdirSync(OUT, { recursive: true });

const fileOf = (name: string, what: string) => `${OUT}/${name.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "start"}-${what}.png`;
async function shoot(page: Page, path: string) {
  await page.screenshot({ path });
  console.log(path.slice(root.length));
}
/** A solid picture comes from a painter of its own (E-1829), without a graphics card after seconds: until then its canvas has the size every canvas starts with. */
const drawn = (page: Page) =>
  page.waitForFunction(() => [...document.querySelectorAll<HTMLCanvasElement>(".dio canvas")].every((c) => !c.offsetWidth || c.width !== 300 || c.height !== 150), null, { timeout: 40_000 });

const places: Place[] = PAGE ? [{ name: PAGE, path: PAGE }] : RUN ? PLACES.filter((p) => p.name.toLowerCase().includes(RUN.toLowerCase())) : [];
for (const place of places)
  test(place.name, async ({ page, context, baseURL, colorScheme }, info) => {
    const on = info.project.name;
    test.skip(!!place.only && (place.only === "phone") !== (on === "phone"), "it does not exist here");
    if (place.cookie) await context.addCookies([{ ...place.cookie, url: baseURL! }]);
    await visit(page, place);
    await page.emulateMedia({ colorScheme });
    if (place.opener) {
      await place.opener(page).click();
      await page.locator(place.scope!).first().waitFor();
    }
    await calm(page);
    await drawn(page);
    await shoot(page, fileOf(place.name, on));
    // Then all of it: the page scrolls in a box of its own, so the window grows with it.
    if (place.opener || on === "light") return;
    const more = await page.evaluate(() => Math.max(0, ...[document.documentElement, ...document.querySelectorAll("main, main *, body > *, #app *")].filter((e) => e === document.documentElement || /auto|scroll/.test(getComputedStyle(e).overflowY)).map((e) => e.scrollHeight - e.clientHeight)));
    if (more < 40) return;
    const { width, height } = page.viewportSize()!;
    await page.setViewportSize({ width, height: Math.min(height + more, 6000) });
    await calm(page);
    await drawn(page);
    await shoot(page, fileOf(place.name, `${on}-whole`));
  });

const COLORS: Record<string, string> = { "31": "var(--red)", "32": "var(--green)", "33": "var(--yellow)", "38;5;69": "#5f87ff" };
/** What a terminal shows of it: the colors and weights our commands use (internal/cli/look.go), nothing that moves. */
function screen(text: string): string {
  let out = "", style = "";
  for (const part of text.replace(/\r\n/g, "\n").replace(/[^\n]*\r/g, "").split(/(\x1b\[[0-9;?]*[A-Za-z])/)) {
    const sgr = /^\x1b\[([0-9;]*)m$/.exec(part);
    if (sgr) style = !sgr[1] || sgr[1] === "0" ? "" : style + (sgr[1] === "1" ? "font-weight:700;" : sgr[1] === "2" ? "opacity:.6;" : `color:${COLORS[sgr[1]] ?? "inherit"};`);
    else if (!part.startsWith("\x1b")) out += `<span style="${style}">${part.replace(/&/g, "&amp;").replace(/</g, "&lt;")}</span>`;
  }
  return out;
}
if (CLI !== undefined)
  test(`eigen ${CLI}`, async ({ page, baseURL }, info) => {
    test.skip(info.project.name === "phone", "a terminal has no phone");
    const light = info.project.name === "light", line = `stty cols ${COLS} rows 50; go run ./cmd/cli ${CLI}`;
    // A terminal of its own, so it prints what a person gets and not what a pipe does.
    const { stdout } = await promisify(execFile)("script", process.platform === "darwin" ? ["-q", "/dev/null", "sh", "-c", line] : ["-qc", line, "/dev/null"], {
      cwd: root, env: { ...process.env, EIGEN_COMPANY: baseURL!, EIGEN_TOKEN: "mock", TERM: "xterm-256color", NO_COLOR: undefined, CI: undefined }, timeout: 80_000,
    }).catch((e: { stdout?: string }) => ({ stdout: e.stdout ?? String(e) })); // a failure is a picture too
    await page.setContent(`<!doctype html><body style="margin:0;width:max-content;padding:24px;${light ? "background:#fff;color:#1d1d1f;--red:#c5221f;--green:#1a7f37;--yellow:#9a6700" : "background:#16161a;color:#e6e6ea;--red:#ff6b61;--green:#4cc38a;--yellow:#e5b454"}">
      <pre style="margin:0;font:14px/1.45 'DejaVu Sans Mono',Menlo,monospace;min-width:${COLS}ch"><b>$ eigen ${CLI}</b>\n${screen(stdout.replace(/exit status \d+\s*$/, ""))}</pre>`);
    await page.setViewportSize(await page.evaluate(() => ({ width: document.body.offsetWidth, height: document.body.offsetHeight })));
    await shoot(page, fileOf(`eigen ${CLI}`, info.project.name));
  });

if (!places.length && CLI === undefined)
  test("nothing to look at", () => {
    throw new Error(RUN ? `no page or window has "${RUN}" in its name. There are: ${PLACES.map((p) => p.name).join(" | ")}` : 'say what: make look RUN=Backups, PAGE=/backups or CLI="apps list"');
  });
