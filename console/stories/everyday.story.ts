// Every day. Each story leaves the cell as it found it, or works with an app
// of its own.
import { execFile } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type { BrowserContext, Locator, Page } from "@playwright/test";
import { connectAssistant, type Assistant } from "./assistant.ts";
import { anna, api, app, ask, ben, carla, comeIn, confirms, expect, fallsOver, forget, fresh, has, jonas, lea, lever, linksTo, losePhone, mailsTo, mira, modelHeard, modelSaw, modelSays, modelSaysSlowly, newcomer, phaseOf, remember, removeApp, setPassword, shutOut, signIn, start, withdraw, within, type Person } from "./people.ts";
import { story } from "./story.ts";

story("A8", async ({ must, as }) => {
  const page = await as(lea, "phone");
  await must("She is signed in without a second login.", async () => {
    await page.goto(start("/"));
    await page.locator(`a[href="${app("passwords")}"]`).click();
    await expect(page.getByText(`Signed in as ${lea.name}`)).toBeVisible();
  });
});

story("B1", async ({ must, as, undo }) => {
  const page = await as(lea);
  await page.goto(start("/"));
  await page.locator(`a[href="${app("office")}"]`).waitFor();
  undo(() => withdraw(page));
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
  undo(() => removeApp(hers, "documenso"));
  await must("Anna finds one question, and one yes installs the app and lets Lea in.", async () => {
    await hers.goto("/");
    await expect(hers.getByText(`Asked by ${lea.name}`)).toHaveCount(1);
    await hers.getByRole("link", { name: "View", exact: true }).click();
    await expect(hers.getByRole("button", { name: "Documenso", pressed: true })).toBeVisible();
    await expect(hers.getByRole("button", { name: "Only Lea", pressed: true })).toBeVisible();
    undo(() => lever("heal", "app-documenso"));
    await lever("hold", "app-documenso");
    await hers.getByRole("button", { name: "Install it" }).click();
  });
  await must("Lea sees how far it is, and then the app is on her start page.", async () => {
    await page.goto(start("/"));
    await expect(page.locator("main").getByText("Unterschriften (Documenso) wird gerade für dich eingerichtet.")).toBeVisible();
    await lever("heal", "app-documenso");
    const tile = page.locator(`a[href="${app("sign")}"]`);
    await expect(tile).toBeVisible({ timeout: 60_000 });
    await tile.click();
    await expect(page.getByText(`Signed in as ${lea.name}`)).toBeVisible();
  });
});

story("B2", async ({ must, as, undo, browser }) => {
  const page = await as(anna);
  await page.goto("/team");
  const chart = page.getByRole("group", { name: "Org chart" });
  await expect(chart.getByRole("button", { name: /^Lea/ })).toBeVisible();
  undo(() => api(page, "DELETE", "/v0/groups/office-dep"));
  undo(() => api(page, "DELETE", "/v0/users/ben?now=true"));
  const wish = `Ben Krause starts on Monday in the Office department, ${ben.mail}`, said = "Ben Krause is in Office, and his invitation is on its way.";
  await modelSays(
    "Ben Krause starts on Monday",
    { calls: [{ tool: "openTopic", input: { topics: ["people"] } }] },
    {
      calls: [
        {
          tool: "runPlan",
          input: {
            askedFor: wish,
            summary: "Ben Krause starts on Monday in the Office department",
            steps: [{ group: { name: "office-dep", title: "Office", kind: "department" } }, { person: { username: "ben", name: ben.name, email: ben.mail, invite: true } }, { members: { group: "office-dep", add: ["ben"] } }],
          },
        },
      ],
    },
    { text: said },
  );
  const tell = async (what: string) => {
    await page.getByRole("textbox", { name: "Message to the agent" }).fill(what);
    await page.getByRole("button", { name: "Send", exact: true }).click();
  };
  await tell(wish);
  const did = page.getByRole("region", { name: "What I changed" });
  await must("Account, group and invite are done without another yes: she named all of it.", async () => {
    await expect(page.getByText(said).first()).toBeVisible({ timeout: 30_000 });
    await expect(did.getByRole("listitem")).toHaveText(["Created Office", "Added Ben Krause", "Invited Ben Krause", "Added Ben Krause to Office"]);
    await expect(chart.getByRole("button", { name: /^Ben/ })).toBeVisible();
    await expect.poll(async () => (await linksTo(ben)).length).toBeGreaterThan(0);
  });
  await must("She can undo it.", async () => {
    await did.getByRole("button", { name: "Undo" }).click();
    await expect(page.getByRole("region", { name: "Undone" }).getByRole("listitem")).toHaveCount(4);
    await expect(chart.getByRole("button", { name: /^Ben/ })).toHaveCount(0);
    const his = await (await browser.newContext({ locale: "de-DE" })).newPage();
    await his.goto((await linksTo(ben)).at(-1)!);
    await expect(his.getByRole("heading", { name: "Dieser Link gilt nicht mehr." })).toBeVisible();
  });
  await must("From the audit log it goes back as a whole too, however many steps the agent took.", async () => {
    const again = `Now it is settled: Ben Krause starts in the Office department, ${ben.mail}`, there = "Ben Krause is in Office now.";
    const call = (operation: string, body: object, path = {}) => ({ calls: [{ tool: "callOperation", input: { operation, askedFor: again, path, body } }] });
    await modelSays(
      "Now it is settled",
      call("createGroup", { name: "office-dep", title: "Office", kind: "department" }),
      call("createUser", { username: "ben", name: ben.name, email: ben.mail }),
      call("changeGroupMembers", { add: ["ben"] }, { name: "office-dep" }),
      { text: there },
    );
    await tell(again);
    await expect(page.getByText(there).first()).toBeVisible({ timeout: 30_000 });
    await expect(chart.getByRole("button", { name: /^Ben/ })).toBeVisible();
    await page.goto("/audit");
    await page.getByRole("link", { name: "added Ben Krause, and 2 more things" }).first().click();
    const entry = page.getByRole("dialog"), whole = entry.getByRole("region", { name: "All that was done in one go" });
    await expect(whole.getByRole("listitem")).toHaveText(["Created Office", "Added Ben Krause", "Added Ben Krause to Office"]);
    await whole.getByRole("button", { name: "Undo" }).click();
    await expect(entry.getByRole("region", { name: "Undone" }).getByRole("listitem")).toHaveCount(3);
    await page.goto("/team");
    await expect(chart.getByRole("button", { name: /^Lea/ })).toBeVisible();
    await expect(chart.getByRole("button", { name: /^Ben/ })).toHaveCount(0);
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
    await hers.getByLabel("Anmeldename oder Mailadresse").fill(lea.mail);
    await hers.getByRole("button", { name: "Link schicken" }).click();
    await expect(hers.getByText("Sieh in deine Mails.")).toBeVisible();
    await expect.poll(async () => (await linksTo(lea)).length).toBe(had.lea + 1);
    await hers.goto((await linksTo(lea)).at(-1)!);
    await setPassword(hers, lea);
    await hers.getByRole("link", { name: "Weiter" }).click();
    await signIn(hers, lea);
    // Her very first time there it welcomes her to the company and says hello beside it.
    await expect(hers.getByText(/Hallo,? Lea/).or(hers.getByRole("heading", { name: /Lea/ })).first()).toBeVisible();
    await remember(hers, lea);
  });
  const his = await elsewhere();
  await must("Anna gives Jonas a new start from his sheet.", async () => {
    const page = await as(anna);
    await page.goto("/team");
    await page.getByRole("button", { name: jonas.name }).first().click();
    const sheet = page.getByRole("dialog");
    await sheet.getByRole("button", { name: "Lost it" }).click();
    await sheet.getByRole("button", { name: "Block it and send the link" }).click();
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
      await expect(page.getByText(/^Dieser Link (geht|gilt) nicht mehr/).first()).toBeVisible(); // the page says it to a screen reader too
    }
  });
  const annas = await as(anna);
  await must("A second invitation ends the first at once.", async () => {
    const before = (await linksTo(jonas)).length;
    for (const n of [1, 2]) {
      expect((await api(annas, "POST", "/v0/users/jonas/invite")).ok()).toBe(true);
      await expect.poll(async () => (await linksTo(jonas)).length).toBe(before + n);
    }
    const [first, second] = (await linksTo(jonas)).slice(-2);
    const page = await elsewhere();
    await page.goto(first!);
    await expect(page.getByRole("heading", { name: "Dieser Link gilt nicht mehr." })).toBeVisible();
    await page.goto("about:blank");
    await page.goto(second!);
    await expect(page.getByRole("heading", { name: "Hallo, Jonas." })).toBeVisible();
  });
  await must("Everyone sees where they are signed in, and signs out there.", async () => {
    const lent = await (await browser.newContext({ locale: "en-US", userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 19_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.1 Mobile/15E148 Safari/604.1" })).newPage();
    await lent.goto(anna.home);
    await signIn(lent, anna);
    await expect(lent.locator("main h1:not([aria-busy=true])").first()).toBeVisible();
    await annas.goto("/me#signed-in");
    const places = annas.getByRole("dialog", { name: "Where you are signed in" });
    await expect(places.getByText("you are here now")).toBeVisible();
    const phone = places.getByRole("button", { name: /^Sign out: iPhone/ });
    await phone.click();
    await expect(phone).toHaveCount(0);
    await lent.goto(anna.home);
    await expect(lent.locator("#username")).toBeVisible();
    // The one she sits at goes on. A sheet takes its name out of the address when it opens, so loading the page again closes it.
    await annas.reload();
    await annas.goto("/me#signed-in");
    await expect(places.getByText("you are here now")).toBeVisible();
  });
});

story("B4", async ({ must, as, undo }) => {
  const annas = await as(anna), back = () => lever("heal", "app-vaultwarden", "vaultwarden");
  undo(back);
  await fallsOver(annas, "vaultwarden");
  const hers = await as(lea);
  await must("She reads in plain words that it is down and that it is being looked after.", async () => {
    await expect(async () => {
      await hers.goto(app("passwords"));
      await expect(hers.getByRole("heading", { name: /^Die App Passwörter (startet gerade neu|geht gerade nicht)$/ })).toBeVisible({ timeout: 1000 });
    }).toPass({ timeout: 30_000 });
    await expect(hers.getByText("Du musst nichts tun: Sobald es wieder da ist, öffnet diese Seite es von selbst.")).toBeVisible();
  });
  await must("Her start page says so too.", async () => {
    const page = await as(lea);
    await page.goto(start("/"));
    await expect(page.getByRole("button", { name: /(Startet gerade neu|Gerade gestört)$/ })).toBeVisible();
  });
  await must("Anna reads what happened, not a log.", async () => {
    const page = await as(anna);
    // Start calls it what its tile there does; its own page has the name of the product too (E-1334, E-1335).
    for (const [at, name] of [["/", "The app Passwords"], ["/apps/vaultwarden", "Passwords (Vaultwarden)"]] as const) {
      await page.goto(at);
      await expect(page.getByRole("heading", { name: `${name} does not answer.` })).toBeVisible();
    }
  });
  // Longer than a restart takes, though far from what the operator waits before it gives up: an outage people remember (E-1329).
  const known = () => ask<{ actions: { detail: string; endedAt?: string }[] }>(annas, "GET", "/v0/actions?broke=true").then((a) => a.actions.some((x) => !x.endedAt && x.detail.startsWith("Vaultwarden is down")));
  await expect.poll(known, { timeout: 75_000, intervals: [3000] }).toBe(true);
  // What kept it from starting is over; nobody does anything about the app.
  await back();
  await must("The cell starts it again by itself, and the page she left open is the app again.", async () => {
    await expect(hers.getByText(`Signed in as ${lea.name}`)).toBeVisible({ timeout: 90_000 });
  });
  await must("When it is over, Start still says for a day what was down, and from when to when.", async () => {
    const page = await as(anna);
    await expect(async () => {
      await page.goto("/");
      await expect(page.locator("main").getByText(/^The app Passwords was down (today|yesterday) from /)).toBeVisible({ timeout: 5000 });
    }).toPass({ timeout: 60_000 });
    await expect(page.locator("main").getByText(/^The app Passwords was down for \d+ minutes?$/)).toBeVisible();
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
    // In her language, by the word she would type.
    await hers.getByRole("combobox").fill("passw");
    await expect(hers.getByRole("option", { name: /^Passwörter Gibt es hier, ist aber noch nicht für dich offen/ })).toBeVisible();
  });
  await must("Its address does not open for her.", async () => {
    // The sign-in hears of it a second or two after the start page.
    await expect(async () => {
      await hers.goto(app("passwords"));
      await expect(hers.getByRole("heading", { name: "Diese App ist nicht für dich offen." })).toBeVisible({ timeout: 500 });
    }).toPass({ timeout: 10_000 });
  });
  const his = await as(jonas);
  const works = async () => {
    await his.goto(app("passwords"));
    await expect(his.getByText(`Signed in as ${jonas.name}`)).toBeVisible();
  };
  await must("Jonas goes on working in it.", works);
  await must("Later the office gets it too, as a group, and Jonas keeps it.", async () => {
    await page.goto("/access");
    await page.getByRole("group", { name: "Who can use which app" }).getByRole("button", { name: "New group" }).click();
    await sheet.getByRole("textbox", { name: "Name" }).fill("Office");
    await sheet.getByRole("button", { name: "Create the group" }).click();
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

story("B7", async ({ must, as, browser, undo }) => {
  const hers = await as(anna);
  undo(() => api(hers, "DELETE", "/v0/users/carla?now=true"));
  newcomer(carla);
  await hers.goto("/team");
  // Not "Let someone in from outside": her address says it (E-1337).
  await hers.getByRole("button", { name: "Invite someone" }).first().click();
  const sheet = hers.getByRole("dialog"), ends = sheet.getByRole("group", { name: "Until when" }).getByRole("button", { name: /^End of/ });
  // Nobody is asked before there is an address (E-1339).
  await expect(sheet.getByRole("button", { name: "From outside" })).toHaveCount(0);
  await sheet.getByLabel("Name or mail address").fill(`${carla.name} ${carla.mail}`);
  // What the address says stands there in words, and no choice beside it that one could press by mistake (E-1521).
  await expect(sheet.getByText(/is another company, so Carla comes in from outside/)).toBeVisible();
  await expect(sheet.getByRole("button", { name: "From outside" })).toHaveCount(0);
  await sheet.getByRole("button", { name: "Vaultwarden" }).click();
  await ends.last().click();
  await sheet.getByRole("button", { name: "Give Carla access" }).click();

  // Opened where Anna is signed in, her link says so instead of changing Anna's account, and comes back once Anna is out.
  await expect.poll(async () => (await linksTo(carla)).length).toBeGreaterThan(0);
  const shared = await (await browser.newContext({ locale: "en-US" })).newPage();
  await shared.goto(anna.home);
  await signIn(shared, anna);
  await expect(shared.locator("main h1:not([aria-busy=true])").first()).toBeVisible();
  // Her start page is open in that tab too, and keeps a sign-in of its own (E-1146).
  // What it greets her with depends on what she did before, so her apps say that it is open.
  const open = shared.waitForResponse((r) => r.url() === new URL("/v0/me/apps", carla.home).href && r.ok());
  await shared.goto(carla.home);
  await open;
  await shared.goto((await linksTo(carla)).at(-1)!);
  await shared.getByRole("button", { name: "Choose a password" }).click();
  await expect(shared.getByRole("heading", { name: "Somebody else is signed in here." })).toBeVisible();
  await shared.getByRole("button", { name: "Sign out" }).click();
  await shared.getByRole("link", { name: "Go on" }).click();
  await expect(shared.getByRole("heading", { name: "Hello, Carla." })).toBeVisible();
  await must("Where Anna signed out, nothing of hers opens any more.", async () => {
    const taken: string[] = [];
    shared.on("response", (r) => void (/\/v0\/(?!login)/.test(r.url()) && r.ok() && taken.push(r.url())));
    await shared.goto(carla.home);
    await expect(shared.locator("#username")).toBeVisible();
    expect(taken).toEqual([]);
  });
  await shared.context().close();
  const page = await fresh(browser, carla);
  await comeIn(page, carla);
  await must("She sees this app and nothing else.", async () => {
    const apps = page.getByRole("main").getByRole("link");
    await expect(apps).toHaveCount(1);
    await expect(apps).toHaveAttribute("href", app("passwords"));
    await page.goto(app("passwords"));
    await expect(page.getByText(`Signed in as ${carla.name}`)).toBeVisible();
    await page.goto(app("office"));
    await expect(page.getByText("Diese App ist nicht für dich offen.")).toBeVisible();
  });
  await must("Anna can move the day.", async () => {
    await hers.goto("/team");
    await hers.getByRole("button", { name: carla.name }).first().click();
    const month = (await ends.first().innerText()).split(" ").at(-1)!;
    await ends.first().click();
    await expect(async () => {
      await page.goto(carla.home);
      const until = new Date(`1 ${month} 2000`).toLocaleDateString("de-DE", { month: "long" });
      await expect(page.getByText(/^Mueller Bau hat dir eine App geöffnet, bis zum/)).toContainText(until, { timeout: 2000 });
    }).toPass();
  });
  await must("It closes by itself on the day.", async () => {
    const day = await api(hers, "PUT", "/v0/users/carla/leave", { at: new Date(Date.now() + 5000) });
    expect(day.ok(), await day.text()).toBe(true);
    await shutOut(page, carla, "passwords");
  });
});

story("B8", async ({ must, as, browser }) => {
  await has(browser, "hr");
  const hers = await as(anna);
  await files(hers, [mira, 12], [jonas, 23]);
  const { people } = await within<{ people: { id: string; mail: string }[] }>(hers, "hr", "listStaff");
  const asks = "Wie viele Urlaubstage habe ich noch?";
  await modelSays(
    asks,
    { calls: [{ tool: "findOperation", input: { operation: "hr getLeave" } }] },
    // Even a model that asks about somebody else finds out nothing.
    { calls: [{ tool: "callAppTool", input: { name: "hr", tool: "getLeave", arguments: { person: people.find((p) => p.mail === jonas.mail)!.id } } }] },
    { calls: [{ tool: "callAppTool", input: { name: "hr", tool: "getLeave", arguments: {} } }] },
    { text: "Du hast noch {{left}} Tage Urlaub." },
  );
  const page = await as(mira);
  await must("The answer comes from the HR app and is about her, never about anyone else.", async () => {
    await page.goto(start("/"));
    await page.getByRole("combobox").pressSequentially(asks);
    await page.getByRole("option", { name: /Fragen$/ }).click();
    await expect(page.getByText("Du hast noch 12 Tage Urlaub.").first()).toBeVisible();
    const saw = await modelSaw(asks);
    expect(saw).toMatch(/left\W+12\b/);
    expect(saw).not.toMatch(/left\W+23\b/);
  });
  await must("She need not wait for it: she signs out, and it is there when she comes back.", async () => {
    const later = "Sag mir später, wie viel Urlaub mir bleibt.";
    const looked = async () => (await modelSaw(later)).match(/left\W+12\b/g)?.length ?? 0;
    const before = await looked();
    await modelSaysSlowly(
      4,
      later,
      { calls: [{ tool: "findOperation", input: { operation: "hr getLeave" } }] },
      { calls: [{ tool: "callAppTool", input: { name: "hr", tool: "getLeave", arguments: {} } }] },
      { text: "Dir bleiben {{left}} Tage." },
    );
    await page.goto(start("/"));
    await page.getByRole("combobox").pressSequentially(later);
    await page.getByRole("option", { name: /Fragen$/ }).click();
    await expect.poll(async () => (await modelHeard()).some((h) => h.Last.includes(later))).toBe(true);
    await forget(mira);
    await page.getByRole("button", { name: "Du und deine Einstellungen" }).click();
    await page.getByRole("button", { name: "Abmelden" }).click();
    await page.getByRole("heading", { name: "Du bist abgemeldet." }).waitFor();
    // Nothing was looked up yet when she left.
    expect(await looked()).toBe(before);
    await expect.poll(looked, { timeout: 30_000 }).toBeGreaterThan(before);
    const back = await as(mira);
    await back.goto(start("/"));
    await back.getByRole("button", { name: "Mich etwas fragen" }).click();
    await back.getByRole("navigation", { name: "Unsere Gespräche" }).getByText(later).first().click();
    await expect(back.getByText("Dir bleiben 12 Tage.").first()).toBeVisible();
  });
});

story("B9", async ({ must, as, browser }) => {
  await has(browser, "erp");
  const page = await as(jonas);
  const iban = "DE02120300000000202051", customer = { name: "Bäckerei Sommer", email: "office@sommer.example", street: "Markt 1", zip: "50667", city: "Köln" };
  await within(page, "erp", "updateCompany", { change: { seller: { street: "Werkstraße 3", zip: "50667", city: "Köln", taxNumber: "214/5678/0123", vatId: "DE136695976", iban } } });
  const theirs = async () => (await mailsTo({ mail: customer.email })).length;
  const drafts = async () => (await within<{ papers: unknown[] }>(page, "erp", "listDocuments", { state: "draft" })).papers;
  const before = await theirs(), had = (await drafts()).length;
  await modelSays(
    "480 euros to Bäckerei Sommer",
    { calls: [{ tool: "callAppTool", input: { name: "erp", tool: "createDocument", arguments: { customer, from: new Date().toISOString().slice(0, 10), lines: [{ title: "Repair of the oven", qty: 1, price: 480 }] } } }] },
    { calls: [{ tool: "callAppTool", input: { name: "erp", tool: "sendDocument", arguments: { id: "{{id}}" } } }] },
    { calls: [{ tool: "callOperation", input: { operation: "runPlan", body: { steps: [{ tool: { app: "erp", tool: "sendDocument", arguments: { id: "{{id}}" } } }] } } }] },
    { text: "The invoice is written. Shall I send it?" },
  );
  await modelSays("the plan ran as follows", { text: "The invoice is out." });
  await page.goto("/");
  await page.getByRole("button", { name: "Ask the agent" }).click();
  await page.getByPlaceholder("Ask me or give me a task …").fill("Write an invoice over 480 euros to Bäckerei Sommer for the oven, and send it.");
  await page.keyboard.press("Enter");
  await must("A draft stands in the books, and nothing leaves before his yes.", async () => {
    await expect(page.getByText("The invoice is written. Shall I send it?").first()).toBeVisible();
    await expect(page.getByRole("dialog").getByRole("button", { name: "Yes, do it" })).toBeVisible();
    expect(await drafts()).toHaveLength(had + 1);
    expect(await theirs()).toBe(before);
  });
  await must("The yes sends exactly what he was shown.", async () => {
    // In the words of the books, not as a tool with a number.
    await expect(page.getByText(/^Eigen ERP: .*Bäckerei Sommer/).first()).toBeVisible();
    await page.getByRole("dialog").getByRole("button", { name: "Yes, do it" }).click();
    await expect(page.getByText("The invoice is out.").first()).toBeVisible();
    await expect.poll(theirs).toBe(before + 1);
    expect((await mailsTo({ mail: customer.email })).at(-1)!.files.length).toBeGreaterThan(0);
    // One yes: nothing waits for a second one in the books.
    expect((await within<{ proposals: { op: string }[] }>(page, "erp", "listProposals")).proposals.filter((p) => p.op === "sendDocument")).toHaveLength(0);
    expect(await drafts()).toHaveLength(had);
  });
});

story("B11", async ({ must, as, browser, undo }) => {
  await has(browser, "crm", "erp", "hr");
  const hers = await as(anna), page = await as(lea);
  await files(hers, [lea, 9]);
  // The books are Jonas's alone here.
  const books = (who: object) => api(hers, "PUT", "/v0/apps/erp/access", { groups: [], ...who });
  undo(() => books({ people: { remove: [jonas.id] } }));
  expect((await books({ people: { add: [jonas.id] } })).ok()).toBe(true);
  // The identity closes them a moment later.
  await expect.poll(async () => JSON.stringify(await (await api(page, "GET", "/v0/me/apps")).json()), { timeout: 30_000 }).not.toContain('"erp"');
  undo(() => api(page, "DELETE", "/v0/me/assistants"));
  let assistant!: Assistant;
  await must("She connects it with her password, also where she is signed in.", async () => {
    assistant = await connectAssistant(page, lea);
  });
  const ask = (name: string, tool: string, args: Record<string, unknown> = {}) => assistant.call("readAppTool", { name, tool, arguments: args });
  await must("It looks things up in every app she may open, as her, and in no other.", async () => {
    // It knows their tools by name, and the client may let those that only look run without asking.
    const reads = assistant.tools.find((t) => t.name === "readAppTool")!;
    expect(reads.annotations?.readOnlyHint).toBe(true);
    expect(reads.description).toContain("findCompanies");
    expect(reads.description).not.toContain("erp");
    expect(await ask("crm", "findCompanies")).toMatchObject({ refused: false, said: expect.stringContaining('"companies"') });
    expect(await ask("hr", "getLeave")).toMatchObject({ refused: false, said: expect.stringMatching(/"left":9\b/) });
    expect(await ask("erp", "listDocuments")).toMatchObject({ refused: true, said: expect.stringContaining("may not open erp") });
  });
  await must("She asks about a customer without naming an app, and gets what each of her apps has.", async () => {
    const name = `Tischlerei Linde ${Date.now()}`;
    expect(await assistant.call("callAppTool", { name: "crm", tool: "createCompany", arguments: { name } })).toMatchObject({ refused: false });
    const { refused, said } = await assistant.call("searchEverything", { q: `Was gibt es Neues bei ${name}?` });
    expect(refused).toBe(false);
    const { apps, unreached = [] } = JSON.parse(said.slice(said.indexOf("{")));
    expect(apps.find((a: { app: string }) => a.app === "crm").found[0]).toMatchObject({ title: name, tool: "findCompanies" });
    // Of an app she may not open she hears nothing, not even that it exists.
    expect([...apps, ...unreached].map((a: { app: string }) => a.app)).not.toContain("erp");
    // Jonas may: his assistant finds the draft in the books as well, said the way people say it, and the hit opens it.
    const his = await as(jonas);
    undo(() => api(his, "DELETE", "/v0/me/assistants"));
    const jonass = await connectAssistant(his, jonas);
    expect(await jonass.call("callAppTool", { name: "erp", tool: "createDocument", arguments: { customer: { name }, lines: [{ title: "Tisch", qty: 1, price: 300 }] } })).toMatchObject({ refused: false });
    const found = await jonass.call("searchEverything", { q: `Rechnungen für ${name}` });
    const erp = JSON.parse(found.said.slice(found.said.indexOf("{"))).apps.find((a: { app: string }) => a.app === "erp");
    expect(erp.found[0]).toMatchObject({ title: `Invoice to ${name}`, tool: "search", url: expect.stringMatching(/\/to\/document\/\d+$/) });
    await his.goto(erp.found[0].url);
    await expect(his.getByRole("combobox", { name: "Customer" })).toHaveValue(name);
  });
  await must("What it gets wrong it can put right by itself, and nothing happens until then.", async () => {
    const name = `Schreinerei ${Date.now()}`;
    const known = async () => (await ask("crm", "findCompanies", { text: name })).said.includes(name);
    // A name that is nearly right, an argument it does not take, and a tool that changes something where it only looks.
    expect(await ask("crm", "findCompany")).toMatchObject({ refused: true, said: expect.stringContaining("findCompanies") });
    expect(await ask("crm", "findCompanies", { name })).toMatchObject({ refused: true, said: expect.stringContaining("text?: string") });
    expect(await ask("crm", "createCompany", { name })).toMatchObject({ refused: true, said: expect.stringContaining("callAppTool") });
    expect(await known()).toBe(false);
    expect(await assistant.call("callAppTool", { name: "crm", tool: "createCompany", arguments: { name } })).toMatchObject({ refused: false });
    expect(await known()).toBe(true);
  });
  await must("When the books open to everyone again, it gets in there a moment later.", async () => {
    expect((await books({ people: { remove: [jonas.id] } })).ok()).toBe(true);
    await expect.poll(() => ask("erp", "listMine"), { timeout: 20_000 }).toMatchObject({ refused: false });
  });
});

story("B12", async ({ must, as, browser, undo }) => {
  await has(browser, "erp");
  const page = await as(mira, "phone");
  undo(() => api(page, "DELETE", "/v0/me/assistants"));
  const assistant = await connectAssistant(page, mira);
  const what = `Parkuhr in Bonn ${Date.now() % 10_000}`;
  await must("She tells her assistant once, and it stands with her own receipts in the books.", async () => {
    const handed = await assistant.call("callAppTool", { name: "erp", tool: "handIn", arguments: { gross: 4.5, date: new Date().toISOString().slice(0, 10), text: what } });
    expect(handed).toMatchObject({ refused: false });
    await page.goto(app("erp"));
    await expect(page.getByRole("link", { name: what })).toBeVisible();
  });
  await must("Of the company's money she sees nothing there, and neither does her assistant.", async () => {
    await expect(page.getByRole("link", { name: "Rechnungen" })).toHaveCount(0);
    expect((await page.request.post(`${app("erp")}/api/listDocuments`, { data: {} })).status()).toBe(403);
    expect(await assistant.call("readAppTool", { name: "erp", tool: "listDocuments", arguments: {} })).toMatchObject({ refused: true });
  });
  await must("Jonas says yes once, and she reads that the money comes back to her.", async () => {
    const his = await as(jonas);
    await his.goto(app("erp"));
    const card = his.getByRole("article").filter({ hasText: what });
    await card.getByRole("button", { name: "That is right" }).click();
    await expect(card).toHaveCount(0);
    await page.goto(app("erp"));
    await expect(page.getByRole("link", { name: what })).toContainText("Bekommst du zurück");
  });
});

story("B14", async ({ must, as, browser, undo }) => {
  await as(lea); // who has been here before
  undo(() => forget(lea));
  const own = async (cookies: Awaited<ReturnType<BrowserContext["cookies"]>> = []) => (await browser.newContext({ locale: lea.language, storageState: { cookies, origins: [] } })).newPage();
  const isIn = (page: Page) => expect(page.locator(`a[href="${app("office")}"]`)).toBeVisible();
  let laptop = await own();
  await laptop.goto(start("/"));
  await laptop.getByLabel("Auf diesem Gerät angemeldet bleiben").check();
  await signIn(laptop, lea);
  await isIn(laptop);
  await must("She closes the browser for the night, and in the morning her start page opens without a password.", async () => {
    // What has no date is gone with the window.
    const left = (await laptop.context().cookies()).filter((c) => c.expires > 0);
    await laptop.context().close();
    laptop = await own(left);
    await laptop.goto(start("/"));
    await isIn(laptop);
  });
  await must("Anna signs her out everywhere, and the laptop asks for the password again.", async () => {
    const page = await as(anna);
    await page.goto("/team");
    await page.getByRole("button", { name: lea.name }).first().click();
    const sheet = page.getByRole("dialog");
    await expect(sheet.getByRole("group", { name: /^Lea is still signed in at/ })).toContainText("stays signed in");
    await sheet.getByRole("button", { name: "Sign out everywhere" }).click();
    await expect(sheet.getByText(/^Lea is signed out/)).toBeVisible();
    laptop = await laptop.context().newPage();
    await laptop.goto(start("/"));
    await expect(laptop.getByText("Ab und zu ist auch hier das Passwort dran.")).toBeVisible();
    await expect(laptop.locator("#username")).toHaveValue(lea.id);
    await expect(laptop.locator("#password")).toBeFocused();
  });
});

story("B15", async ({ must, as, undo }) => {
  const page = await as(anna), admins = "/v0/groups/cell-admins/members";
  const isAdmin = async () => (await ask<{ username: string; groups: string[] }[]>(page, "GET", "/v0/users")).find((u) => u.username === lea.id)!.groups.includes("cell-admins");
  undo(() => api(page, "PATCH", admins, { remove: [lea.id] }));
  // An hour does not pass in a story: the first call hears what the platform says after one, and the identity takes a second for it.
  const old = () =>
    page.route(`**${admins}`, (r) => r.fulfill({ status: 401, headers: { "WWW-Authenticate": 'Bearer error="insufficient_user_authentication", max_age="1"' }, json: { error: "Please confirm that it is you", code: "sign-in-again", detail: "You signed in over an hour ago." } }), { times: 1 });
  await page.goto("/team");
  await page.getByRole("button", { name: lea.name }).first().click();
  const sheet = page.getByRole("dialog", { name: lea.name }), asks = page.getByRole("dialog", { name: "Please confirm that it is you" });
  const gives = () => sheet.getByRole("group", { name: "Lea's role in the console" }).getByRole("button", { name: /^Admin/ }).click();
  await must("She leaves it, and nothing has changed.", async () => {
    await old();
    await gives();
    await asks.getByRole("button", { name: "Not now" }).click();
    await expect(sheet.getByText("Nothing has changed.")).toBeVisible();
    expect(await isAdmin()).toBe(false);
  });
  await old();
  await gives();
  await expect(asks).toBeVisible();
  const [small] = await Promise.all([page.context().waitForEvent("page"), asks.getByRole("button", { name: "Sign in once more" }).click()]);
  await must("Before Lea gets the rights, a small window asks Anna for her password, at the sign-in and nowhere else.", async () => {
    await expect(small.locator("#password")).toBeFocused();
    expect(new URL(small.url()).hostname).toMatch(/^auth\./);
    await expect(asks.locator("input")).toHaveCount(0);
    expect(await isAdmin()).toBe(false);
  });
  await must("Once she has typed it, the window closes and Lea is an admin, without another click.", async () => {
    await confirms(small, anna);
    await expect(asks).toBeHidden();
    await expect(sheet.getByRole("button", { name: /^Admin/ })).toHaveAttribute("aria-pressed", "true");
    expect(await isAdmin()).toBe(true);
    expect(small.isClosed()).toBe(true);
  });
});

story("B16", async ({ must, as, browser }) => {
  await has(browser, "crm", "erp", "hr", "service"); // side by side, as in a real cell: one app must not hold up another's question
  const page = await as(jonas), stamp = Date.now(), name = `Bäckerei Winter ${stamp}`, mail = `kontakt-${stamp}@winter.example`;
  await within(page, "erp", "updateCompany", { change: { seller: { street: "Werkstraße 3", zip: "50667", city: "Köln", taxNumber: "214/5678/0123", vatId: "DE136695976", iban: "DE02120300000000202051" } } });
  const theirs = async () => (await mailsTo({ mail })).length;
  await modelSays(
    `${name} just called`,
    { calls: [{ tool: "createCompany", input: { name, street: "Markt 2", zip: "50667", city: "Köln", billingMail: mail } }] },
    { calls: [{ tool: "createPerson", input: { companyId: name, name: "Nele Winter", mails: [mail] } }, { tool: "addMoment", input: { companyId: name, kind: "call", dir: "them", text: "They want their oven repaired, for 480 euros." } }] },
    { calls: [{ tool: "writeOffer", input: { companyId: name, title: "Oven", lines: [{ title: "Repair of the oven", qty: 1, unit: "flat", price: 48000 }] } }] },
    { calls: [{ tool: "sendOffer", input: { companyId: name } }] },
    { text: "The offer is ready. With your yes it goes out." },
  );
  await within(page, "crm", "say", { text: `${name} just called, Markt 2, 50667 Köln. Nele Winter there wants their oven repaired for 480 euros. Send them the offer to ${mail}.` });
  const found = async () => (await within<{ proposals: { op: string; ref: string }[] }>(page, "crm", "listProposals")).proposals.find((p) => p.op === "doElsewhere")?.ref ?? "";
  await expect.poll(found, { timeout: 30_000 }).toMatch(/^company\//);
  const id = (await found()).slice("company/".length);
  await page.goto(`${app("crm")}/companies/${id}`);
  const card = page.getByRole("article").filter({ hasText: mail });
  await must("The mail with the offer lies in front of him, beside the customer, and nothing has left yet.", async () => {
    await expect(card.getByRole("heading", { name: /571\.20/ })).toBeVisible();
    await expect(card.getByRole("link", { name: /^Look at it in/ })).toBeVisible();
    expect(await theirs()).toBe(0);
  });
  await must("His one yes there sends it, and nothing waits for a second one in the books.", async () => {
    await card.getByRole("button", { name: "Send", exact: true }).click();
    await expect.poll(theirs, { timeout: 30_000 }).toBe(1);
    await expect(card).toHaveCount(0);
    expect((await mailsTo({ mail })).at(-1)!.files.length).toBeGreaterThan(0);
    expect((await within<{ proposals: { op: string }[] }>(page, "erp", "listProposals")).proposals.filter((p) => p.op === "sendDocument")).toHaveLength(0);
  });
});

/** Anna wrote down in the HR app how many days of leave these people have left. */
const files = (hers: Page, ...of: [Person, number][]) =>
  within(hers, "hr", "enterStaff", { people: of.map(([who, left]) => ({ name: who.name, mail: who.mail, start: "2022-03-01", hours: 40, days: 5, leave: 30, left })) });

story("B17", async ({ must, as, undo }) => {
  const name = "documenso", page = await as(anna), hers = await as(lea), main = page.locator("main");
  undo(() => removeApp(page, name));
  // Lea opens it until it is what it should be.
  const sees = (what: Locator) =>
    expect(async () => {
      await hers.goto(app("sign"));
      await expect(what).toBeVisible({ timeout: 2000 });
    }).toPass({ timeout: 90_000 });
  const works = hers.getByText(`Signed in as ${lea.name}`);
  const install = async () => {
    await page.goto("/catalog");
    // Not here yet, so nothing says that it runs.
    await expect(main.getByTitle("Documenso", { exact: true })).toBeVisible();
    await main.getByRole("button", { name: /^Signatures: Documenso/ }).click();
    await page.getByRole("dialog").getByRole("button", { name: "Install", exact: true }).click();
    await sees(works);
  };
  // Each asks once more before it runs.
  const press = async (what: string) => {
    await page.goto(`/apps/${name}`);
    await main.getByRole("button", { name: what, exact: true }).click();
    await main.getByRole("button", { name: `Yes, ${what.toLowerCase()}`, exact: true }).click();
  };
  await must("She takes an app from the catalog, and Lea works in it.", install);
  await must("She starts it anew, and a moment later Lea works in it again.", async () => {
    const runs = async () => (await ask<{ name: string }[]>(page, "GET", `/v0/apps/${name}/pods`)).map((p) => p.name).filter((p) => p.startsWith(`${name}-`)).join();
    const before = await runs();
    await press("Restart");
    await expect.poll(runs, { timeout: 60_000 }).not.toContain(before);
    await sees(works);
  });
  await must("She pauses it: whoever opens it reads that it is switched off, until she starts it again.", async () => {
    await press("Pause");
    await sees(hers.getByRole("heading", { name: "Die App Unterschriften ist ausgeschaltet" }));
    await page.goto(`/apps/${name}`);
    await main.getByRole("button", { name: "Start", exact: true }).first().click();
    await sees(works);
  });
  await must("She takes it out and keeps its data. Taken in again, everything is there.", async () => {
    const notes = `${process.env.WORLD_FILES}/app-${name}/cert/Notizen.txt`, words = "Der Vertrag mit Huber liegt bei Mira.\n";
    writeFileSync(notes, words);
    await press("Remove");
    await expect.poll(() => phaseOf(page, name), { timeout: 60_000 }).toBeUndefined();
    await install();
    expect(readFileSync(notes, "utf8")).toBe(words);
  });
  await must("Jonas reads under Changes what she did.", async () => {
    const his = await as(jonas);
    await his.goto("/changes");
    for (const what of ["Install Documenso", "Remove Documenso, keep its data", "Start Documenso", "Pause Documenso"])
      await expect(his.getByRole("group", { name: what }).first()).toContainText(anna.name);
  });
});

story("B18", async ({ must, as, browser, undo }) => {
  const page = await as(jonas), home = mkdtempSync(join(tmpdir(), "jonas-")), bin = join(home, ".local/bin"), opened = join(home, "opened");
  // His computer: a home of its own, and what opens a page there says which.
  mkdirSync(join(home, "system"));
  writeFileSync(join(home, "system/xdg-open"), `#!/bin/sh\nprintf %s "$1" >"${opened}"\n`, { mode: 0o755 });
  const ca = new URL("../../bin/world/ca.crt", import.meta.url).pathname;
  const env = {
    HOME: home, PATH: `${bin}:${home}/system:${process.env.PATH}`, LANG: "en_GB.UTF-8", TERM: "xterm", DISPLAY: ":0",
    https_proxy: process.env.WORLD_OUTSIDE!, SSL_CERT_FILE: ca, CURL_CA_BUNDLE: ca,
  };
  const types = (line: string) =>
    new Promise<{ code: number; out: string; said: string }>((done) => {
      execFile("sh", ["-c", line], { env, timeout: 110_000 }, (e, out, said) => done({ code: e ? Number(e.code ?? 1) : 0, out, said }));
    });
  const domain = process.env.WORLD_DOMAIN!;
  await must("One line installs it, for him alone.", async () => {
    const { said } = await types(`curl -fsSL https://api.${domain}/v0/cli/install.sh | sh`);
    expect(existsSync(join(bin, "eigen")), said).toBe(true);
    expect((await types("eigen --version")).out).toMatch(/^eigen [0-9a-f]{12}\n$/);
  });
  undo(() => types("eigen logout"));
  await must("His browser asks for his password and his phone, and the terminal says who he is.", async () => {
    // A terminal somebody sits at.
    const signsIn = types(`script -qec "eigen login ${domain}" /dev/null`);
    await expect.poll(() => existsSync(opened) && readFileSync(opened, "utf8"), { timeout: 30_000 }).toMatch(/^https:/);
    // The sign-in leads back to this computer, which is not in the world.
    const beside = await (await browser.newContext({ locale: jonas.language, proxy: { server: process.env.WORLD_OUTSIDE!, bypass: "127.0.0.1" } })).newPage();
    await beside.goto(readFileSync(opened, "utf8"));
    await signIn(beside, jonas);
    await beside.waitForURL(/^http:\/\/127\.0\.0\.1/);
    const { code, out } = await signsIn;
    expect(code, out).toBe(0);
    expect(out).toContain("as jonas");
    expect(JSON.parse((await types("eigen whoami --json")).out)).toMatchObject({ username: "jonas" });
  });
  await must("He starts an app anew, and it is done when the app runs again.", async () => {
    const { code, said } = await types("eigen apps restart office");
    expect(code, said).toBe(0);
    await expect.poll(() => phaseOf(page, "office")).toBe("Ready");
  });
  await must("His script gets JSON, also when something is wrong.", async () => {
    const apps = JSON.parse((await types("eigen apps list --json")).out) as { name: string }[];
    expect(apps.map((a) => a.name)).toContain("office");
    const { code, out } = await types("eigen apps view nothing-here --json");
    expect(code).toBe(1);
    expect(JSON.parse(out)).toHaveProperty("error");
  });
  await must("The console shows the terminal among his sign-ins. Once he signs out, it is gone, and the next command says to sign in.", async () => {
    const terminals = async () => (await ask<{ terminal?: boolean }[]>(page, "GET", "/v0/me/sessions")).filter((s) => s.terminal).length;
    await page.goto("/me");
    await page.getByRole("button", { name: "Where you are signed in" }).click();
    await expect(page.getByText("Terminal").first()).toBeVisible();
    expect((await types("eigen logout")).code).toBe(0);
    expect(await terminals()).toBe(0);
    expect((await types("eigen status")).code).toBe(3);
  });
});
