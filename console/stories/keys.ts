// The stories told without a mouse and without looking (make stories KEYS=1,
// and D4). How is the shared parts' (byKeys in @cell/ui/a11y), as for every
// surface; here is only what this console has beside a click.
import { mouse } from "@cell/ui/a11y";
import type { Locator } from "@playwright/test";

/** Slides a lock to its other end. Without a mouse it is pressed, and pressed again. */
export async function slide(lock: Locator) {
  const page = lock.page();
  if (mouse.away) {
    await lock.click();
    await page.locator(":focus").click();
    return;
  }
  await lock.hover();
  await page.mouse.down();
  await page.mouse.move(page.viewportSize()!.width, (await lock.boundingBox())!.y, { steps: 5 });
  await page.mouse.up();
}
