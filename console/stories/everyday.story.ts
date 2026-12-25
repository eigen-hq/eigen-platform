// Every day. Each story leaves the cell as it found it, or works with an app
// of its own.
import { anna, api, app, expect, jonas, lea, lever, start } from "./people.ts";
import { story } from "./story.ts";

story("A8", async ({ must, as }) => {
  const page = await as(lea, "phone");
  await must("She is signed in without a second login.", async () => {
    await page.goto(start("/"));
    await page.locator(`a[href="${app("passwords")}"]`).click();
    await expect(page.getByText(`Signed in as ${lea.name}`)).toBeVisible();
  });
});

story("B1", async ({ must, as, skip, undo }) => {
  const page = await as(lea);
  await page.goto(start("/"));
  await page.locator(`a[href="${app("office")}"]`).waitFor();
  skip(await page.locator(`a[href="${app("sign")}"]`).isVisible(), "the app is in this cell already: a new world tells it again");
  await page.goto(start("/ask"));
  await page.getByRole("combobox").fill("Verträge online unterschreiben");
  await page.getByRole("option", { name: /^Nach einer App für/ }).click();
  await expect(page.getByText(/^Ist angefragt\./)).toBeVisible();
  const hers = await as(anna);
  await must("Anna finds one question, and one yes installs the app and lets Lea in.", async () => {
    await hers.goto("/");
    await expect(hers.getByRole("heading", { name: "One thing needs you." })).toBeVisible();
    await hers.getByRole("link", { name: "Look at it" }).click();
    await expect(hers.getByRole("button", { name: "Documenso", pressed: true })).toBeVisible();
    await expect(hers.getByRole("button", { name: "Only Lea", pressed: true })).toBeVisible();
    undo(() => lever("heal", "app-documenso"));
    await lever("hold", "app-documenso");
    await hers.getByRole("button", { name: "Install it" }).click();
  });
  await must("Lea sees how far it is, and then the app is on her start page.", async () => {
    await page.goto(start("/"));
    await expect(page.getByText("Documenso wird gerade für dich eingerichtet.")).toBeVisible();
    await lever("heal", "app-documenso");
    const tile = page.locator(`a[href="${app("sign")}"]`);
    await expect(tile).toBeVisible({ timeout: 60_000 });
    await tile.click();
    await expect(page.getByText(`Signed in as ${lea.name}`)).toBeVisible();
  });
});

story("B6", async ({ must, as, undo }) => {
  const page = await as(anna);
  const sheet = page.getByRole("dialog");
  undo(() => api(page, "DELETE", "/v0/groups/bookkeeping"));
  await page.goto("/access");
  await page.getByRole("button", { name: "New group" }).click();
  await sheet.getByRole("textbox", { name: "Name" }).fill("Bookkeeping");
  await sheet.getByRole("button", { name: "Make the group" }).click();
  await sheet.getByRole("button", { name: `Let ${jonas.name} in` }).click();
  await expect(sheet.getByRole("button", { name: `Take ${jonas.name} out` })).toBeVisible();
  const opens = async (group: string | RegExp) => {
    await page.goto("/apps/vaultwarden");
    await page.getByRole("button", { name: /^Change access/ }).click();
    await sheet.getByRole("button", { name: group }).click();
    await sheet.getByRole("button", { name: "Save" }).click();
    await expect(sheet).toBeHidden();
  };
  undo(() => opens("Everyone who works here"));
  await opens(/^Bookkeeping/);
  const hers = await as(lea);
  await must("It is gone from Lea's start page, and the search says it is not open for her.", async () => {
    // The next time she opens it: the change takes a moment.
    await expect(async () => {
      await hers.goto(start("/"));
      await expect(hers.locator(`a[href="${app("office")}"]`)).toBeVisible();
      await expect(hers.locator(`a[href="${app("passwords")}"]`)).toHaveCount(0, { timeout: 500 });
    }).toPass();
    await hers.getByRole("combobox").fill("Passwords");
    await expect(hers.getByRole("option", { name: /^Passwords Gibt es hier, ist aber noch nicht für dich offen/ })).toBeVisible();
  });
  await must("Its address does not open for her.", async () => {
    await hers.goto(app("passwords"));
    await expect(hers.getByRole("heading", { name: "Diese App ist nicht für dich offen." })).toBeVisible();
  });
  await must("Jonas goes on working in it.", async () => {
    const his = await as(jonas);
    await his.goto(app("passwords"));
    await expect(his.getByText(`Signed in as ${jonas.name}`)).toBeVisible();
  });
});
