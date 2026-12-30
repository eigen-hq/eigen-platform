import { expect, test } from "./helpers";

test("the name of an area stands whole before its tabs, or not at all", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 700 });
  await page.goto("/evidence");
  const name = page.locator(".tnav .crumb b");
  await expect(name).toBeVisible();
  for (const width of [1280, 1180, 1120, 1040, 1440]) {
    await page.setViewportSize({ width, height: 700 });
    await expect.poll(() => name.evaluate((b) => b.scrollWidth - b.clientWidth), { message: `cut off at ${width}` }).toBe(0);
  }
  await expect(name).toBeVisible();
});
