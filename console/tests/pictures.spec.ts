import { expect, test } from "./helpers";

// Each picture drawn again costs a computer without a graphics card half a second, and the page hangs.
test("a solid picture in which nothing moves is not drawn again", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.addInitScript(() => {
    const of = window as unknown as { solid: number }, draw = CanvasRenderingContext2D.prototype.drawImage as (...a: unknown[]) => void;
    of.solid = 0;
    CanvasRenderingContext2D.prototype.drawImage = function (this: CanvasRenderingContext2D, ...a: unknown[]) {
      if (a.length === 9) of.solid++; // cut out of the one stage they all stand on
      draw.apply(this, a);
    };
  });
  await page.goto("/own");
  const drawn = () => page.evaluate(() => (window as unknown as { solid: number }).solid);
  await expect.poll(drawn).toBeGreaterThan(0);
  await expect(async () => {
    const before = await drawn();
    await page.waitForTimeout(1500);
    expect(await drawn()).toBe(before);
  }).toPass({ timeout: 25_000 });
});
