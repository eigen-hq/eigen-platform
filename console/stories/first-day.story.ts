// The first day. These open the cell, in this order; every other test starts
// in the cell they leave: Office is set up, mail goes out through a provider,
// Jonas runs the cell with Anna, Lea and Mira work in it.
import { anna, connectPhone, consoleURL, expect, fresh, isIn, jonas, lea, link, mailsTo, mira, remember, setPassword, startURL } from "./people.ts";
import { story } from "./story.ts";

const inEnglish = "We are a building company with 15 people. We share plans and files, need a calendar, a place for our passwords and signatures on contracts.";
const inGerman = "Wir sind ein Bauunternehmen mit 15 Leuten. Wir teilen Pläne und Dateien, brauchen einen Kalender, einen Platz für unsere Passwörter und Unterschriften auf Verträgen.";

story("A1", async ({ must, browser, skip }) => {
  skip(isIn(anna), "Anna is in this cell already");
  const page = await fresh(browser, anna);
  await page.goto(process.env.WORLD_LINK!);
  await must("Her name and mail address are asked once, then a second factor and a password of her own.", async () => {
    await page.getByLabel("Your name").fill(anna.name);
    await page.getByLabel(/mail address/).fill(anna.mail);
    await page.getByRole("button", { name: "Make my account" }).click();
    await connectPhone(page, anna);
    await setPassword(page, anna);
  });
  await must("Then she is in the setup, and it knows her name.", async () => {
    await expect(page.getByText(/^Hello, Anna/)).toBeVisible();
    expect(page.url()).toBe(`${consoleURL}/setup`);
  });
  await remember(page, anna);
  await must("The link opens nothing a second time: it says so and where to sign in.", async () => {
    const stranger = await (await browser.newContext()).newPage();
    await stranger.goto(process.env.WORLD_LINK!);
    await expect(stranger.getByRole("link", { name: /sign in/i }).or(stranger.getByRole("button", { name: /sign in/i }))).toBeVisible();
    await expect(stranger.getByLabel("Your name")).toBeHidden();
  });
});

story("A2", async ({ must, as, skip }) => {
  const page = await as(anna);
  await page.goto("/setup");
  await page.locator("main h1:not([aria-busy=true])").waitFor();
  const says = page.locator("textarea").first();
  skip(!(await says.isVisible()), "the company has its apps already");
  // The apps of the plan, each with the words that asked for it.
  const plan = async (sentence: string) => {
    await says.fill(sentence);
    await page.getByRole("button", { name: "Show me my cell" }).click();
    await page.getByRole("button", { name: "Set it all up" }).waitFor();
    return page.locator("main").innerText();
  };
  await must("Every app names the words that asked for it.", async () => {
    const said = await plan(inEnglish);
    expect(said).toMatch(/Nextcloud\s+You said “files”, “plans” and “calendar”/);
    expect(said).toMatch(/Vaultwarden\s+You said “passwords”/);
    expect(said).toMatch(/Documenso\s+You said “signatures”/);
  });
  await page.getByRole("button", { name: "Change what I said" }).click();
  await must("The same sentence in German gives the same apps.", async () => {
    const said = await plan(inGerman);
    expect(said).toMatch(/Nextcloud\s+You said “Dateien”, “Pläne” and “Kalender”/);
    expect(said).toMatch(/Vaultwarden\s+You said “Passwörter”/);
    expect(said).toMatch(/Documenso\s+You said “Unterschriften”/);
  });
  await must("One yes sets them up, and what she took out stays out.", async () => {
    await page.getByRole("button", { name: "Leave out Signatures" }).click();
    await page.getByRole("button", { name: "Set it all up" }).click();
    await page.goto("/apps");
    await expect(page.locator("main")).toContainText("Nextcloud");
    await expect(page.locator("main")).toContainText("Vaultwarden");
    await expect(page.locator("main")).not.toContainText("Documenso");
  });
});

story("A6", async ({ must, as, skip }) => {
  skip(isIn(lea), "Lea is in this cell already");
  const page = await as(anna);
  await page.goto("/setup");
  const people = page.getByLabel(/^Names or mail/), server = page.getByLabel("Server"), later = page.getByRole("button", { name: /^Later/ });
  // The AI and the backups can wait; mail goes out through their provider.
  for (;;) {
    await people.or(server).or(later).first().waitFor();
    if (await people.isVisible()) break;
    const step = page.url();
    const own = page.getByRole("button", { name: "Send through another server" });
    if (await own.isVisible()) await own.click();
    if (await server.isVisible()) {
      await server.fill("smtp.provider.example");
      await page.getByLabel("Port", { exact: true }).fill("587");
      await page.getByLabel("Login").fill(anna.mail);
      await page.getByLabel("Password").fill("the mailbox's own");
      await page.getByLabel("Sender").fill(anna.mail);
      await page.getByRole("button", { name: "Check and save" }).click();
    } else await later.click();
    await page.waitForURL((u) => u.href !== step);
  }
  await people.fill(`Jonas Keller <${jonas.mail}>, Lea Hoffmann <${lea.mail}>\nMira Schulz ${mira.mail}\nJonas Keller <${jonas.mail}>`);
  await must("Names and addresses are read right, and nobody twice.", async () => {
    for (const who of [jonas, lea, mira]) {
      await expect(page.getByText(who.name, { exact: true })).toHaveCount(1);
      await expect(page.getByText(who.mail, { exact: true })).toHaveCount(1);
    }
    await expect(page.getByRole("button", { name: "Invite all 3" })).toBeVisible();
  });
  await must("She is told to pick someone who runs the cell with her.", async () => {
    await expect(page.getByText(/^I recommend that one of them runs the cell with you/)).toBeVisible();
    await page.getByRole("button", { name: "Runs the cell too" }).first().click();
  });
  await must("Everyone gets one mail that names Anna and the company, with one link.", async () => {
    await page.getByRole("button", { name: "Invite all 3" }).click();
    for (const who of [jonas, lea, mira]) {
      await expect.poll(async () => (await mailsTo(who)).length).toBe(1);
      const [mail] = await mailsTo(who);
      expect(mail!.text).toContain(anna.name);
      expect(mail!.text).toContain("Mueller Bau");
      expect(mail!.text.match(/https:\/\/\S+/g)).toHaveLength(1);
    }
  });
});
