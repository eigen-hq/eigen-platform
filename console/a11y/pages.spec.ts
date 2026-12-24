// Every page and what opens over it (E-591), on a desktop and a phone.
import { test } from "@playwright/test";
import { calm, checker, fits, Found, parts, still, visit, walk } from "./checks";
import { PLACES } from "./places";

for (const place of PLACES)
  test(place.name, async ({ page }, info) => {
    const phone = info.project.name === "phone";
    test.skip(!!place.only && place.only !== info.project.name, "it does not exist here");
    const found = new Found(place.name), size = page.viewportSize()!;
    await visit(page, place);
    if (place.opener) {
      await place.opener(page).click();
      await page.locator(place.scope!).first().waitFor();
      await calm(page);
    } else if (!phone && !place.html) await still(page, found);

    // As tall as the page: all of it is on the screen, pictures too, and can be looked at.
    const tall = await page.evaluate(() => Math.min(9000, document.documentElement.scrollHeight));
    if (tall > size.height) await page.setViewportSize({ ...size, height: tall });
    await calm(page);
    await checker(page, found, place.scope, "dark", false);
    await parts(page, found, place.scope, phone);
    await page.emulateMedia({ colorScheme: "light" });
    await calm(page);
    await checker(page, found, place.scope, "light", true);

    if (!phone) {
      await page.setViewportSize({ width: 320, height: 800 });
      await fits(page, found, place.scope, "cut-off-narrow");
      await page.setViewportSize(size);
      // Every size of the console's type hangs on --k (@cell/ui/base.css).
      const was = await page.evaluate(() => {
        const k = document.documentElement.style.getPropertyValue("--k");
        document.documentElement.style.setProperty("--k", String(2 * Number(k)));
        return k;
      });
      if (was) {
        await fits(page, found, place.scope, "cut-off-large");
        await page.evaluate((k) => document.documentElement.style.setProperty("--k", k), was);
      }
    }
    // On a phone, and zoomed in on a desktop, the sidebar is a menu: one page shows how the keyboard passes it.
    if (!place.opener && !place.html && (!phone || place.path === "/")) {
      await page.setViewportSize(size);
      await calm(page);
      await walk(page, found);
    }
    await found.save(info);
  });
