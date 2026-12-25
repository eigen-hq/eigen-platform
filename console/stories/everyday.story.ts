// Every day. Each story leaves the cell as it found it, or works with an app
// of its own.
import { anna, api, app, comeIn, expect, jonas, lea, lever, linksTo, losePhone, modelSays, remember, setPassword, signIn, start } from "./people.ts";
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
  undo(async () => {
    const { items } = (await (await api(page, "GET", "/v0/me/requests")).json()) as { items: { id: string }[] };
    for (const { id } of items) await api(page, "POST", `/v0/me/requests/${id}/withdraw`);
  });
  // She says what for, and the agent looks and asks in her name.
  const wish = "Verträge online unterschreiben", said = "Ich habe Anna gefragt, ob du Documenso bekommst.";
  await modelSays(
    wish,
    { calls: [{ tool: "callOperation", input: { operation: "findSoftware", query: { for: wish } } }] },
    { calls: [{ tool: "callOperation", input: { operation: "createMyRequest", askedFor: wish, body: { kind: "app", catalog: "documenso", what: wish } } }] },
    { text: said },
  );
  await page.getByRole("button", { name: /^Neue App/ }).click();
  await page.getByRole("combobox").pressSequentially(wish);
  await page.getByRole("option", { name: /Fragen$/ }).click();
  await expect(page.getByText(said).first()).toBeVisible();
  const hers = await as(anna);
  await must("Anna finds one question, and one yes installs the app and lets Lea in.", async () => {
    await hers.goto("/");
    await expect(hers.getByText(`Asked by ${lea.name}`)).toHaveCount(1);
    await hers.getByRole("link", { name: "Look at it" }).click();
    await expect(hers.getByRole("button", { name: "Documenso", pressed: true })).toBeVisible();
    await expect(hers.getByRole("button", { name: "Only Lea", pressed: true })).toBeVisible();
    undo(() => lever("heal", "app-documenso"));
    await lever("hold", "app-documenso");
    await hers.getByRole("button", { name: "Install it" }).click();
  });
  await must("Lea sees how far it is, and then the app is on her start page.", async () => {
    await page.goto(start("/"));
    await expect(page.getByText("Unterschriften (Documenso) wird gerade für dich eingerichtet.")).toBeVisible();
    await lever("heal", "app-documenso");
    const tile = page.locator(`a[href="${app("sign")}"]`);
    await expect(tile).toBeVisible({ timeout: 60_000 });
    await tile.click();
    await expect(page.getByText(`Signed in as ${lea.name}`)).toBeVisible();
  });
});

story("B3", async ({ must, as, browser }) => {
  await as(jonas); // who has a phone to lose
  const elsewhere = async () => (await browser.newContext({ locale: "de-DE" })).newPage();
  const had = { lea: (await linksTo(lea)).length, jonas: (await linksTo(jonas)).length };
  const hers = await elsewhere();
  await must("Lea helps herself from the sign-in page.", async () => {
    await hers.goto(start("/"));
    await hers.getByRole("link", { name: "Passwort vergessen?" }).click();
    await hers.getByLabel("Benutzername oder Mailadresse").fill(lea.mail);
    await hers.getByRole("button", { name: "Link schicken" }).click();
    await expect(hers.getByText("Sieh in deine Mails.")).toBeVisible();
    await expect.poll(async () => (await linksTo(lea)).length).toBe(had.lea + 1);
    await hers.goto((await linksTo(lea)).at(-1)!);
    await setPassword(hers, lea);
    await hers.getByRole("link", { name: "Weiter" }).click();
    await signIn(hers, lea);
    await expect(hers.getByRole("heading", { name: /Lea/ })).toBeVisible();
    await remember(hers, lea);
  });
  const his = await elsewhere();
  await must("Anna gives Jonas a new start from his sheet.", async () => {
    const page = await as(anna);
    await page.goto("/team");
    await page.getByRole("button", { name: jonas.name }).first().click();
    const sheet = page.getByRole("dialog");
    await sheet.getByRole("button", { name: "Lost it" }).click();
    await sheet.getByRole("button", { name: "Remove it" }).click();
    await expect(sheet.getByText(/^1 device removed\. The link is on its way to /)).toBeVisible();
    losePhone(jonas);
    await comeIn(his, jonas);
    await remember(his, jonas);
  });
  await must("Each gets one link, and it works once.", async () => {
    for (const who of [lea, jonas] as const) {
      const links = await linksTo(who);
      expect(links.length).toBe(had[who.id as "lea" | "jonas"] + 1);
      const page = await elsewhere();
      await page.goto(links.at(-1)!);
      await expect(page.getByText(/^Dieser Link geht nicht mehr/)).toBeVisible();
    }
  });
});

story("B4", async ({ must, as, undo }) => {
  const back = () => lever("heal", "app-vaultwarden", "vaultwarden");
  undo(back);
  await lever("break", "app-vaultwarden", "vaultwarden");
  await must("Anna reads what happened, not a log.", async () => {
    const page = await as(anna);
    for (const at of ["/", "/apps/vaultwarden"]) {
      await page.goto(at);
      await expect(page.getByRole("heading", { name: "Vaultwarden does not answer." })).toBeVisible();
    }
  });
  // What kept it from starting is over; nobody does anything about the app.
  await back();
  await must("The cell starts it again by itself.", async () => {
    const page = await as(lea);
    await expect(async () => {
      await page.goto(app("passwords"));
      await expect(page.getByText(`Signed in as ${lea.name}`)).toBeVisible({ timeout: 1000 });
    }).toPass({ timeout: 60_000 });
  });
});

story("B6", async ({ must, as, undo }) => {
  const page = await as(anna);
  const sheet = page.getByRole("dialog");
  undo(() => api(page, "DELETE", "/v0/groups/office"));
  const change = async (pick: () => Promise<unknown>) => {
    await page.goto("/apps/vaultwarden");
    await page.getByRole("button", { name: /^Change access/ }).click();
    await pick();
    await sheet.getByRole("button", { name: "Save" }).click();
    await expect(sheet).toBeHidden();
  };
  undo(() => change(() => sheet.getByRole("button", { name: "Everyone who works here" }).click()));
  await change(() => sheet.getByRole("combobox", { name: "Add a person" }).selectOption(jonas.name));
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
  const his = await as(jonas);
  const works = async () => {
    await his.goto(app("passwords"));
    await expect(his.getByText(`Signed in as ${jonas.name}`)).toBeVisible();
  };
  await must("Jonas goes on working in it.", works);
  await must("Later the office gets it too, as a group, and Jonas keeps it.", async () => {
    await page.goto("/access");
    await page.getByRole("button", { name: "New group" }).click();
    await sheet.getByRole("textbox", { name: "Name" }).fill("Office");
    await sheet.getByRole("button", { name: "Make the group" }).click();
    await sheet.getByRole("button", { name: `Let ${lea.name} in` }).click();
    await expect(sheet.getByRole("button", { name: `Take ${lea.name} out` })).toBeVisible();
    await change(() => sheet.getByRole("button", { name: /^Office/ }).click());
    await expect(async () => {
      await hers.goto(start("/"));
      await expect(hers.locator(`a[href="${app("passwords")}"]`)).toBeVisible({ timeout: 500 });
    }).toPass();
    await works();
  });
});
