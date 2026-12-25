// The first day. These open the cell, in this order; every other test starts
// in the cell they leave: Office is set up, mail goes out through a provider,
// Jonas runs the cell with Anna, Lea and Mira work in it.
import { anna, api, app, comeIn, connectPhone, consoleURL, expect, fresh, isIn, jonas, lea, mailsTo, mira, modelHeard, remember, setPassword } from "./people.ts";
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
  skip(isIn(lea), "the company has its apps already");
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
    expect(said).toMatch(/Eigen Office\s+You said “files”, “plans” and “calendar”/);
    expect(said).toMatch(/Vaultwarden\s+You said “passwords”/);
    expect(said).toMatch(/Documenso\s+You said “signatures”/);
  });
  await page.getByRole("button", { name: "Change what I said" }).click();
  await must("The same sentence in German gives the same apps.", async () => {
    const said = await plan(inGerman);
    expect(said).toMatch(/Eigen Office\s+You said “Dateien”, “Pläne” and “Kalender”/);
    expect(said).toMatch(/Vaultwarden\s+You said “Passwörter”/);
    expect(said).toMatch(/Documenso\s+You said “Unterschriften”/);
  });
  await must("One yes sets them up, and what she took out stays out.", async () => {
    await page.getByRole("button", { name: "Leave out Signatures" }).click();
    await page.getByRole("button", { name: "Set it all up" }).click();
    await page.getByRole("button", { name: /^Later/ }).waitFor();
    await page.goto("/apps");
    const main = page.locator("main");
    await expect(main).toContainText("Office");
    await expect(main).toContainText("Passwords");
    await expect(main).not.toContainText("Signatures");
  });
});

story("A4", async ({ must, as, skip }) => {
  const page = await as(anna);
  const ai = async () => (await (await api(page, "GET", "/v0/models")).json()) as { configured: boolean; providers: { model: string; fast?: string }[] };
  skip((await ai()).configured, "the AI has its key already");
  await page.goto("/setup#models");
  await page.getByText("Another provider", { exact: true }).click();
  const connect = async (key: string) => {
    await page.getByLabel("Key").fill(key);
    await page.getByRole("button", { name: "Connect" }).click();
  };
  await must("The wrong key is refused, with the reason in plain words, and nothing is saved.", async () => {
    await connect("sk-wrong-one");
    await expect(page.getByText("OpenAI does not take this key")).toBeVisible();
    await expect(page.getByRole("link", { name: /^Make a new key at OpenAI/ })).toBeVisible();
    expect((await ai()).providers).toEqual([]);
  });
  await must("A key of an account without credit is refused too, and she reads that credit is missing and where to add it.", async () => {
    await connect("sk-of-an-empty-account");
    await expect(page.getByText("Your account at OpenAI has no credit")).toBeVisible();
    await expect(page.getByRole("link", { name: /^Add credit at OpenAI/ })).toHaveAttribute("href", /^https:\/\/platform\.openai\.com\//);
    expect((await ai()).providers).toEqual([]);
  });
  await must("The right one is tried with a real question.", async () => {
    const before = (await modelHeard()).length;
    await connect("sk-the-right-one");
    await expect.poll(async () => (await ai()).providers.length).toBe(1);
    const [its] = (await ai()).providers;
    const asked = (await modelHeard()).slice(before).filter((q) => q.Last.startsWith("Are you there?")).map((q) => q.Model);
    expect(asked.sort()).toEqual([its!.model, its!.fast].filter(Boolean).sort());
  });
  await must("It gets a spending limit by itself.", async () => {
    await expect(page.locator("main").getByText(/^Thank you\. I can think now.* I spend at most \$50 a month\.$/)).toBeVisible();
  });
});

story("A6", async ({ must, as, skip }) => {
  skip(isIn(lea), "Lea is in this cell already");
  const page = await as(anna);
  await page.goto("/setup");
  // The backups can wait; mail goes out through their provider.
  const people = page.getByLabel(/^Names or mail/), later = page.getByRole("button", { name: /^Later/ });
  const server = page.getByLabel("Server"), other = page.getByText("Send through another server");
  for (;;) {
    await people.or(later).first().waitFor();
    if (await people.isVisible()) break;
    const step = new URL(page.url()).hash;
    if (step === "#mail") {
      await server.or(other).first().waitFor();
      if (await other.isVisible()) await other.click();
      await server.fill("smtp.provider.example");
      await page.getByLabel("Port", { exact: true }).fill("587");
      await page.getByLabel("Login").fill(anna.mail);
      await page.getByLabel("Password", { exact: true }).fill("the mailbox's own");
      await page.getByLabel("Sender").fill(anna.mail);
      await page.getByRole("button", { name: "Check and save" }).click();
    } else await later.click();
    await expect.poll(async () => new URL(page.url()).hash !== step || (await people.isVisible())).toBe(true);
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
  await must("Everyone gets one mail, in German, that says who invites them and to which company.", async () => {
    await page.getByRole("button", { name: "Invite all 3" }).click();
    for (const who of [jonas, lea, mira]) {
      await expect.poll(async () => (await mailsTo(who)).map((m) => m.text)).toEqual([expect.stringMatching(/^Anna Weber hat dich eingeladen\. .*Mueller Bau/)]);
    }
  });
  // Everything is asked: the setup ends, and her cell begins.
  await page.getByRole("button", { name: "Go on" }).click();
  await page.getByRole("button", { name: "Open my cell" }).click();
  // The first apps wait for the mail server, which starts with them.
  await expect(page.getByRole("heading", { name: /running\.$/ })).toBeVisible({ timeout: 60_000 });
});

story("A7", async ({ must, browser, skip }) => {
  skip(isIn(lea), "Lea is in this cell already");
  const page = await fresh(browser, lea, "phone");
  await must("She sets a password of her own and scans nothing: the code would be on the phone she holds.", async () => {
    await comeIn(page, lea);
  });
  await must("Then she is on her start page, in German, with the apps she may open.", async () => {
    await expect(page.getByRole("heading", { name: "Willkommen bei Mueller Bau." })).toBeVisible();
    await expect(page.getByText("2 Apps stehen für dich bereit.")).toBeVisible();
    for (const name of ["office", "passwords"]) await expect(page.locator(`a[href="${app(name)}"]`)).toBeVisible();
  });
  await must("She sees no console, and no word from it.", async () => {
    expect(await page.locator("body").innerText()).not.toMatch(/console|konsole/i);
    await expect(page.locator(`a[href^="${consoleURL}"]`)).toHaveCount(0);
  });
  await remember(page, lea);
});
