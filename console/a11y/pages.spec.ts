// Every page and what opens over it (E-591), on a desktop and a phone.
import { expect, test } from "@playwright/test";
import { calm, Found, look, visit } from "@cell/ui/a11y";
import { LANG, PLACES } from "./places";
import { wordsOf } from "./words";

for (const place of PLACES)
  test(place.name, async ({ page, context, baseURL }, info) => {
    const phone = info.project.name === "phone";
    test.skip(!!place.only && place.only !== info.project.name, "it does not exist here");
    const found = new Found(place.name);
    if (place.cookie) await context.addCookies([{ ...place.cookie, url: baseURL! }]);
    await visit(page, place);
    if (place.opener) {
      await place.opener(page).click();
      await page.locator(place.scope!).first().waitFor();
      await calm(page);
    }
    // Two apps of the made-up cell share a title: no list may break on that (E-1246).
    await expect(page.getByText(/^(I could not draw this|(Diesen Teil|Diese Seite) kann ich nicht zeigen)/)).toHaveCount(0);
    await info.attach("words", { body: JSON.stringify((await wordsOf(page, place, phone)) ?? null) });
    // On a phone, and zoomed in on a desktop, the places are a bar at the bottom: one page shows how the keyboard passes it.
    const tab = !place.opener && !place.html && (!phone || place.path === "/");
    await look(page, found, { scope: place.scope, phone, lang: place.html ? "en" : LANG, tab, still: !place.opener && !place.html && !phone });
    await found.save(info);
  });
