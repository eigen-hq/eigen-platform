import type { Page } from "@playwright/test";
import { expect, test } from "./helpers";

// The solid pictures are drawn beside the page (E-1829). These tests run
// without a graphics card, where one of them used to hold the page up for seconds.
type Seen = { arrived: number; here: string[] };
const seen = (page: Page) => page.evaluate(() => (window as unknown as { pictures: Seen }).pictures);
async function watched(page: Page): Promise<void> {
  await page.addInitScript(() => {
    const now: Seen = ((window as unknown as { pictures: Seen }).pictures = { arrived: 0, here: [] }), show = ImageBitmapRenderingContext.prototype.transferFromImageBitmap;
    ImageBitmapRenderingContext.prototype.transferFromImageBitmap = function (image) {
      if (image) now.arrived++;
      show.call(this, image);
    };
    for (const of of [HTMLCanvasElement.prototype, OffscreenCanvas.prototype] as { getContext: (kind: string, ...a: unknown[]) => unknown }[]) {
      const get = of.getContext;
      of.getContext = function (kind, ...a) {
        // Who asks for a real graphics card only gets none here, and at once (viz/stamps.ts).
        if (kind.startsWith("webgl") && !(a[0] as WebGLContextAttributes | undefined)?.failIfMajorPerformanceCaveat) now.here.push(kind);
        return get.call(this, kind, ...a);
      };
    }
  });
}

test("no page draws a solid picture itself, and each one arrives", async ({ page }) => {
  test.setTimeout(120_000);
  await watched(page);
  for (const path of ["/apps/nextcloud", "/machines", "/storage", "/databases", "/own", "/deploys", "/map", "/backups"]) {
    await page.goto(path);
    await expect.poll(async () => (await seen(page)).arrived, { message: path, timeout: 20_000 }).toBeGreaterThan(0);
    expect((await seen(page)).here, path).toEqual([]);
    // It fills its box in its own shape: what is written on the parts is laid out for that.
    await expect.poll(() => page.evaluate(() => [...document.querySelectorAll("canvas")].filter((c) => c.clientHeight && c.getContext("bitmaprenderer") && getComputedStyle(c).objectFit !== "fill").map((c) => Math.abs(c.width / c.height / (c.clientWidth / c.clientHeight) - 1)).filter((off) => off > 0.02)), { message: path, timeout: 20_000 }).toEqual([]);
    // Something stands in it, in its colors.
    await expect.poll(() => page.evaluate(() => Math.max(...[...document.querySelectorAll("canvas")].map((c) => {
      if (!c.width || !c.height || !c.getContext("bitmaprenderer")) return 0;
      const x = new OffscreenCanvas(c.width, c.height).getContext("2d")!;
      x.drawImage(c, 0, 0);
      const d = x.getImageData(0, 0, c.width, c.height).data;
      let n = 0;
      for (let i = 0; i < d.length; i += 4) if (d[i + 3]! > 200 && Math.max(d[i]!, d[i + 1]!, d[i + 2]!) - Math.min(d[i]!, d[i + 1]!, d[i + 2]!) > 40) n++;
      return n;
    }))), { message: path }).toBeGreaterThan(100);
  }
});

test("a solid picture in which nothing moves is not drawn again", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await watched(page);
  await page.goto("/own");
  const arrived = async () => (await seen(page)).arrived;
  await expect.poll(arrived).toBeGreaterThan(0);
  await expect(async () => {
    const before = await arrived();
    await page.waitForTimeout(1500);
    expect(await arrived()).toBe(before);
  }).toPass({ timeout: 25_000 });
});

test("an app that is not in a copy says so when one points at it", async ({ page }) => {
  await watched(page);
  await page.goto("/backups");
  await expect.poll(async () => (await seen(page)).arrived, { timeout: 20_000 }).toBeGreaterThan(0);
  const tag = page.locator(".pic .tag");
  await expect(tag).not.toContainText("not in this copy");
  await page.locator(".pic .top.dim").first().scrollIntoViewIfNeeded();
  await expect(async () => {
    const at = (await page.locator(".pic .top.dim").first().boundingBox())!;
    await page.mouse.move(at.x + at.width / 2, at.y + at.height / 2);
    await expect(tag).toContainText("not in this copy", { timeout: 500 });
  }).toPass({ timeout: 10_000 });
});

test("a picture comes although getting ready for the first one broke off", async ({ page }) => {
  await watched(page);
  let broke = 0;
  await page.route("**/viz/parts.ts*", (route) => (broke++ ? route.fallback() : route.abort()));
  await page.goto("/");
  await expect.poll(() => broke, { timeout: 30_000 }).toBeGreaterThan(0);
  const before = (await seen(page)).arrived;
  await page.evaluate(() => { history.pushState({}, "", "/storage"); dispatchEvent(new PopStateEvent("popstate")); });
  await expect.poll(async () => (await seen(page)).arrived, { timeout: 20_000 }).toBeGreaterThan(before);
});
