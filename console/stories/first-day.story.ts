// The first day. These open the cell, in this order; every other test starts
// in the cell they leave: Office is set up, mail goes out through a provider,
// Jonas runs the cell with Anna, Lea and Mira work in it.
import { anna, api, app, comeIn, connectPhone, consoleURL, expect, fresh, isIn, jonas, lea, mailsTo, mira, modelHeard, modelSays, remember, setPassword } from "./people.ts";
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
    await page.getByRole("button", { name: "Create my account" }).click();
    await connectPhone(page, anna);
    await setPassword(page, anna);
  });
  await must("Then she is in the setup, and it knows her name.", async () => {
    await expect(page.locator("main").getByText(/^Hello, Anna/)).toBeVisible();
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
    await page.getByRole("button", { name: "All three later" }).waitFor();
    await page.goto("/apps");
    const main = page.locator("main");
    await expect(main).toContainText("Office");
    await expect(main).toContainText("Passwords");
    await expect(main).not.toContainText("Signatures");
  });
});

story("A4", async ({ must, as, skip }) => {
  const page = await as(anna);
  const ai = async () => (await (await api(page, "GET", "/v0/models")).json()) as { configured: boolean; pending?: boolean; providers: { model: string; fast?: string }[] };
  // Pending: it has one, and the gateway is just taking it in, as after a restart.
  const has = await ai();
  skip(has.configured || !!has.pending, "the AI has its key already");
  await modelSays("What is a DNS entry?", { text: "It says where the name of your company leads." });
  await page.goto("/setup");
  await page.getByRole("button", { name: "Ask the agent" }).click();
  const talk = page.getByRole("dialog", { name: "Conversation with the agent" });
  await talk.getByLabel("Message to the agent").fill("What is a DNS entry?");
  await page.keyboard.press("Enter");
  await expect(talk.getByText("I need an AI to answer this.")).toBeVisible();
  await talk.getByRole("button", { name: "Close the conversation" }).click();
  await page.goto("/setup#models");
  await page.getByText("Another provider", { exact: true }).click();
  await page.getByRole("button", { name: "I have the key already" }).click();
  const connect = async (key: string) => {
    await page.getByLabel("Key").fill(key);
    await page.getByRole("button", { name: "Connect" }).click();
  };
  await must("The wrong key is refused, with the reason in plain words, and nothing is saved.", async () => {
    await connect("sk-wrong-one");
    await expect(page.locator("main").getByText("OpenAI does not take this key")).toBeVisible();
    await expect(page.getByRole("link", { name: /^Make a new key at OpenAI/ })).toBeVisible();
    expect((await ai()).providers).toEqual([]);
  });
  await must("A key of an account without credit is refused too, and she reads that credit is missing and where to add it.", async () => {
    await connect("sk-of-an-empty-account");
    await expect(page.locator("main").getByText("Your account at OpenAI has no credit")).toBeVisible();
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
  await must("What she asked the agent before there was an AI waited, and is answered now.", async () => {
    const its = async () => ((await (await api(page, "GET", "/v0/tasks")).json()) as { name: string; input: string; phase: string }[]).find((t) => t.input.includes("What is a DNS entry?"));
    await expect.poll(async () => (await its())?.phase, { timeout: 120_000 }).toBe("Succeeded");
    await page.goto(`/agents/${(await its())!.name}`);
    await expect(page.getByText("It says where the name of your company leads.").first()).toBeVisible();
  });
});

story("A9", async ({ must, as, skip }) => {
  const page = await as(anna);
  const { steps } = (await (await api(page, "GET", "/v0/setup")).json()) as { steps: { id: string; state: string }[] };
  skip(!steps.some((s) => s.id === "backups" && s.state === "open"), "the setup is further along");
  const [off, next] = [page.getByRole("heading", { name: "Where should the copies of your data go?" }), "Which mailbox should I send from?"];
  // She puts one question off and goes home at the next.
  await page.goto("/setup");
  await off.waitFor();
  await page.getByRole("button", { name: "Next question" }).click();
  await page.getByRole("heading", { name: next }).waitFor();
  await page.goto("/");
  await must("The console offers the next open step, one at a time.", async () => {
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(next);
  });
  await must("What she put off with Later stays put off.", async () => {
    await expect(page.locator("main").getByText("One thing only you have.")).toBeVisible();
  });
});

story("A5", async ({ must, as, skip }) => {
  const page = await as(anna);
  const place = (await (await api(page, "GET", "/v0/backup-target")).json()) as { configured: boolean };
  skip(place.configured, "the backups have a place already");
  await page.goto("/setup#backups");
  await must("She reads which place to take, what it costs and where its two keys are.", async () => {
    await expect(page.getByText("I recommend cloud storage at Hetzner")).toBeVisible();
    await expect(page.getByRole("link", { name: "Open Hetzner" })).toBeVisible();
    // What to press there, and the names on its page, wait until she is there.
    await expect(page.getByText("S3 Credentials")).toBeHidden();
    await page.getByRole("button", { name: "I have the keys already" }).click();
    await expect(page.getByText("S3 Credentials")).toBeVisible();
    await expect(page.getByLabel(/^The (upper|lower) one/)).toHaveCount(2);
  });
  await page.getByRole("button", { name: "I have room elsewhere" }).click();
  await page.getByText("Another service", { exact: true }).click();
  await page.getByLabel("Endpoint").fill("https://s3.provider.example");
  const use = async (secret: string) => {
    await page.getByLabel("Access key").fill("mueller-bau");
    await page.getByLabel("Secret key").fill(secret);
    await page.getByRole("button", { name: "Use this place" }).click();
    await expect(page.locator("main").getByText("I am trying that place …")).toBeVisible();
  };
  await must("A wrong password is named as the cause.", async () => {
    await use("a-wrong-key");
    await expect(page.locator("main").getByText(/It does not accept the access key or password/)).toBeVisible({ timeout: 60_000 });
  });
  await must("With the right one the cell makes its folder there, checks it and says when the first backup comes.", async () => {
    await page.getByRole("button", { name: "Try another place" }).click();
    await use("the-right-key");
    await expect(page.locator("main").getByText(/^That place works\. The first copy goes there right away/)).toBeVisible({ timeout: 60_000 });
    const { bucket } = (await (await api(page, "GET", "/v0/backup-target")).json()) as { bucket?: string };
    expect(bucket).toMatch(/^mueller-bau-cell-example-backups-[a-z0-9]{6}$/);
  });
  await must("The emergency sheet is offered.", async () => {
    await page.goto("/backups");
    await expect(page.getByText("You have no emergency sheet yet.")).toBeVisible();
    const sheet = page.waitForEvent("download");
    await page.getByRole("button", { name: "Download it" }).click();
    expect((await sheet).suggestedFilename()).toBeTruthy();
  });
});

story("A6", async ({ must, as, skip }) => {
  skip(isIn(lea), "Lea is in this cell already");
  const page = await as(anna);
  await page.goto("/setup");
  // The backups can wait; mail goes out through their provider.
  const people = page.getByLabel(/^Names or mail/), later = page.getByRole("button", { name: /^(Later|Next question)$/ });
  const server = page.getByLabel("Server"), other = page.getByText("Send through another server");
  const on = page.getByRole("button", { name: "Continue", exact: true }); // where a slow cell let the page wait for its answer
  for (;;) {
    await people.or(later).or(on).first().waitFor();
    if (await people.isVisible()) break;
    const step = new URL(page.url()).hash;
    if (await on.isVisible()) await on.click();
    else if (step === "#mail") {
      await server.or(other).first().waitFor();
      if (await other.isVisible()) await other.click();
      await server.fill("smtp.provider.example");
      await page.getByLabel("Port", { exact: true }).fill("587");
      await page.getByLabel("Login").fill(anna.mail);
      await page.getByLabel("Password", { exact: true }).fill("the mailbox's own");
      await page.getByLabel("Sender").fill(anna.mail);
      await page.getByRole("button", { name: "Check and save" }).click();
    } else await later.click();
    await expect.poll(async () => new URL(page.url()).hash !== step || (await people.or(on).first().isVisible())).toBe(true);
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
  await page.getByRole("button", { name: "Continue" }).click();
  await page.getByRole("button", { name: "Open my cell" }).click();
  // The first apps wait for the mail server, which starts with them.
  await expect(page.getByRole("heading", { name: /running\.$/ })).toBeVisible({ timeout: 180_000 });
});

story("A7", async ({ must, browser, skip }) => {
  skip(isIn(lea), "Lea is in this cell already");
  const page = await fresh(browser, lea, "phone");
  await must("She sets a password of her own and scans nothing: the code would be on the phone she holds.", async () => {
    await comeIn(page, lea);
  });
  await must("Then she is on her start page, in German, with the apps she may open.", async () => {
    await expect(page.getByRole("heading", { name: "Willkommen bei Mueller Bau." })).toBeVisible();
    await expect(page.locator("main").getByText("2 Apps stehen für dich bereit.")).toBeVisible();
    for (const name of ["office", "passwords"]) await expect(page.locator(`a[href="${app(name)}"]`)).toBeVisible();
  });
  await must("She sees no console, and no word from it.", async () => {
    expect(await page.locator("body").innerText()).not.toMatch(/console|konsole/i);
    await expect(page.locator(`a[href^="${consoleURL}"]`)).toHaveCount(0);
  });
  await remember(page, lea);
});
