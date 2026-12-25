// Every page and what opens over it (E-591), on a desktop and a phone.
import { expect, test } from "@playwright/test";
import { calm, Found, look, visit } from "@cell/ui/a11y";
import { PLACES } from "./places";

// CELL_LANG=de looks at the German pages (docs/testing.md); what opens over a page is found by its English name.
const lang = process.env.CELL_LANG ?? "en";

for (const place of PLACES)
  test(place.name, async ({ page }, info) => {
    const phone = info.project.name === "phone";
    test.skip(!!place.only && place.only !== info.project.name, "it does not exist here");
    test.skip(!!place.opener && lang !== "en", "it opens by its English name");
    const found = new Found(place.name);
    await visit(page, place);
    if (place.opener) {
      await place.opener(page).click();
      await page.locator(place.scope!).first().waitFor();
      await calm(page);
    }
    // Two apps of the made-up cell share a title: no list may break on that (E-1246).
    await expect(page.getByText(/^I could not draw this/)).toHaveCount(0);
    // On a phone, and zoomed in on a desktop, the sidebar is a menu: one page shows how the keyboard passes it.
    const tab = !place.opener && !place.html && (!phone || place.path === "/");
    await look(page, found, { scope: place.scope, phone, lang: place.html ? "en" : lang, tab, still: !place.opener && !place.html && !phone });
    await found.save(info);
  });
