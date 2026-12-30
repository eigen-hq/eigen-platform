// The weeks and months after. Who and what comes and goes here is a story's own.
import { execFileSync } from "node:child_process";
import { existsSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { setTimeout as wait } from "node:timers/promises";
import { connectAssistant } from "./assistant.ts";
import { entry, kubectl } from "./keeps/entry.ts";
import { slide } from "./keys.ts";
import { addApp, anna, api, app, asBefore, ask, comeIn, consoleURL, enters, expect, fallsOver, fill, forget, fresh, host, jonas, lea, letIn, lever, machine, mailsTo, modelSays, mondayMorning, newcomer, newRelease, oldSide, phaseOf, remember, removeApp, shutOut, signIn, start, startURL, through, tom, tonightsUpdates } from "./people.ts";
import { story } from "./story.ts";

story("A3", async ({ must, as, undo }) => {
  const page = await as(anna);
  // Her next wish on a machine with room for the small one of its two apps.
  const wish = "Now we want to see who visits our website, and to design our own flyers.";
  const [small, large] = [{ name: "umami", does: "Visitor analytics" }, { name: "penpot", does: "Design" }];
  type Room = { size: { memory: number }; free: { memory: number }; wishes: { name: string; memory: number; fits: string }[] };
  const room = () => ask<Room>(page, "POST", "/v0/room", { apps: [{ catalog: small.name }, { catalog: large.name }] });
  const before = await room();
  undo(async () => {
    await machine();
    await Promise.all([small, large].map(({ name }) => removeApp(page, name)));
  });
  // Kubernetes and the system keep a gigabyte for themselves. No more than the
  // small one needs is left: reading aloud and dictating make way for an app,
  // and what stops meanwhile must not be enough for the large one.
  await machine({ memory: before.size.memory + 2 ** 30 - before.free.memory + before.wishes[0]!.memory });
  await expect.poll(async () => (await room()).wishes.map((w) => w.fits), { timeout: 60_000 }).toEqual(["yes", "no"]);
  const main = page.locator("main");
  await must("It says so before anything starts, and names a way: add a machine, or leave one out.", async () => {
    await page.goto("/setup#apps");
    await page.locator("textarea").first().fill(wish);
    await page.getByRole("button", { name: "Show me my cell" }).click();
    // Beside it waits what the cell would bring along, such as dictating.
    await expect(main).toContainText(new RegExp(`${large.does}[^.]* ha(s|ve) no room yet\\.`));
    await expect(main.getByRole("button", { name: "Add a machine" })).toBeVisible();
    for (const { does } of [small, large]) await expect(main.getByRole("button", { name: `Leave out ${does}` })).toBeVisible();
  });
  await must("What fits is set up all the same.", async () => {
    await page.getByRole("button", { name: "Set up what fits" }).click();
    await expect.poll(() => phaseOf(page, small.name), { timeout: 60_000 }).toBe("Ready");
    expect(await phaseOf(page, large.name)).toBeUndefined();
  });
  await must("What waits starts by itself once there is room.", async () => {
    await machine();
    await expect.poll(() => phaseOf(page, large.name), { timeout: 90_000 }).toBe("Ready");
  });
});

story("C1", async ({ must, as, browser, undo }) => {
  const hers = await as(anna);
  undo(() => api(hers, "DELETE", "/v0/users/lea/mailbox"));
  undo(() => api(hers, "DELETE", "/v0/shared-mailboxes/tom"));
  undo(() => api(hers, "DELETE", "/v0/users/tom?now=true&mailbox=true"));
  newcomer(tom);
  await ask(hers, "POST", "/v0/users", { username: tom.id, name: tom.name, email: tom.mail });
  for (const what of ["tom/invite", "tom/mailbox", "lea/mailbox"]) await ask(hers, "POST", `/v0/users/${what}`, {});
  const his = await fresh(browser, tom);
  await comeIn(his, tom);
  await his.goto(app("passwords"));
  await expect(his.getByText(`Signed in as ${tom.name}`)).toBeVisible();
  const assistant = await connectAssistant(his, tom);
  expect((await assistant.call("whoami")).said).toContain(tom.id);

  // Anna says it once.
  await hers.goto("/team");
  await hers.getByRole("button", { name: tom.name }).first().click();
  const sheet = hers.getByRole("dialog");
  await sheet.getByRole("button", { name: "Tom is leaving" }).click();
  await must("Before that, Anna reads what stays closed once he is gone, and what he has to share first.", async () => {
    await expect(sheet).toContainText("Only Tom can unlock it. Nobody opens it once Tom is gone, not even an admin.");
    await expect(sheet).toContainText("What the company needs from it, Tom shares there by that day.");
  });
  // The end of the month stands there already, as "tomorrow" on the day before. She presses it all the same: who does loses nothing.
  await sheet.getByRole("button", { name: /18:00$/, pressed: true }).click();
  await must("Who reads his mail on is chosen already, where only one colleague can.", async () => {
    await expect(sheet.getByRole("button", { name: "Lea reads it on" })).toHaveAttribute("aria-pressed", "true");
  });
  await sheet.getByRole("button", { name: "Set the date" }).click();
  await sheet.getByRole("button", { name: "Tom stays" }).waitFor();
  // And the day comes.
  await ask(hers, "PUT", "/v0/users/tom/leave", { at: new Date(Date.now() + 2000), mailbox: "shared", reader: lea.id });

  await must("On that day his account, his apps and his assistant close by themselves.", async () => {
    await shutOut(his, tom, "passwords");
    await expect(assistant.call("whoami")).rejects.toThrow("account-closed");
  });
  await must("His mailbox goes to the colleague Anna chose.", async () => {
    // His account closes first, his mailbox follows (carryOutLeave), and a try that fails comes again after a minute.
    await expect(async () => {
      const { shared } = await ask<{ shared: { name: string; people: { username: string }[] }[] }>(hers, "GET", "/v0/mailboxes");
      expect(shared.find((box) => box.name === tom.id)?.people.map((p) => p.username)).toEqual([lea.id]);
    }).toPass({ timeout: 90_000 });
  });
  await must("It can be undone for 20 days.", async () => {
    await hers.goto("/team");
    await hers.getByRole("button", { name: tom.name }).first().click();
    await expect(sheet.getByText("20 days")).toBeVisible();
    await sheet.getByRole("button", { name: "Restore" }).click();
    await sheet.getByRole("button", { name: "Tom is leaving" }).waitFor();
    await his.goto(app("passwords"));
    await signIn(his, tom);
    await expect(his.getByText(`Signed in as ${tom.name}`)).toBeVisible();
  });
});

story("C2", async ({ must, as }) => {
  const page = await as(anna);
  // What Office keeps, as it lies in its volume.
  const volumes = `${process.env.WORLD_FILES}/app-office`;
  const files = `${volumes}/${readdirSync(volumes).find((v) => existsSync(`${volumes}/${v}/Angebote`))}`;
  const [offers, notes] = [`${files}/Angebote/2026`, `${files}/Notizen.txt`];
  const offer = readFileSync(`${offers}/Haus Huber.txt`, "utf8");
  const night = async () => {
    const { backups } = await ask<{ backups: { name: string }[] }>(page, "POST", "/v0/backups", { apps: ["office"] });
    const done = async () => (await ask<{ name: string; phase: string }[]>(page, "GET", "/v0/backups")).find((b) => b.name === backups[0]!.name)?.phase;
    await expect.poll(done, { timeout: 60_000 }).toBe("Completed");
  };
  await night();
  // Somebody tidies up too much, and everyone works on.
  rmSync(offers, { recursive: true });
  await night();
  writeFileSync(notes, "Kran ab Dienstag\n");

  await must("Anna finds the night before it went and brings back that one folder.", async () => {
    await page.goto("/backups#back");
    const back = page.locator("#back");
    await back.getByRole("button", { name: /^A file or folder/ }).click();
    await back.getByRole("button", { name: "Eigen Office" }).click();
    await back.getByRole("button", { name: "Restore 2026" }).click({ timeout: 60_000 });
    await expect(back.getByText("2026 is back.")).toBeVisible({ timeout: 60_000 });
    expect(readFileSync(`${offers}/Haus Huber.txt`, "utf8")).toBe(offer);
    expect(readdirSync(offers)).toHaveLength(2);
  });
  await must("Nothing else changes, and the app runs on.", async () => {
    expect(readFileSync(notes, "utf8")).toBe("Kran ab Dienstag\n");
    expect(readdirSync(`${files}/Angebote`)).toEqual(["2026"]);
    expect(await phaseOf(page, "office")).toBe("Ready");
  });
});

story("C3", async ({ must, as, undo }) => {
  const page = await as(anna);
  const vault = "app-vaultwarden";
  undo(async () => {
    await Promise.all([machine(), fill(vault, 0), host()]);
    await api(page, "DELETE", "/v0/leftovers/paperless");
  });
  await must("It gives an app more room by itself.", async () => {
    await fill(vault, 90);
    // The operator looks every five minutes, and when it starts.
    await lever("break", "cell-system", "cell-operator");
    await lever("heal", "cell-system", "cell-operator");
    const grown = async () => (await ask<{ app: string; phase: string; approval: { by: string } }[]>(page, "GET", "/v0/changes")).find((c) => c.approval.by === "policy:room")?.phase;
    await expect.poll(grown, { timeout: 60_000 }).toBe("Succeeded");
    await page.goto("/changes");
    const more = page.getByRole("group", { name: "Give Vaultwarden more room" }).first();
    await expect(more).toBeVisible();
    await expect(more.getByRole("button", { name: "Undo" })).toHaveCount(0);
  });

  // The machine fills up, and an app that went has left what it kept.
  await addApp(page, "paperless");
  await removeApp(page, "paperless", { stays: true });
  await fill("app-paperless", 0);
  await host({ planName: "Bauer Hosting", planURL: "https://plan.provider.example", machinePrice: "39", machineCurrency: "EUR", machineDisk: "160Gi" });
  const { disk } = await ask<{ disk: { used: number } }>(page, "GET", "/v0/capacity");
  await machine({ disk: disk.used + 9 * 2 ** 30 });
  await must("The cell warns early and says what takes the room and what can go.", async () => {
    const soon = /full in about \d+ days/;
    await expect(async () => {
      await page.goto("/");
      await expect(page.getByRole("heading", { name: /^The storage is full in about \d+ days$/ })).toBeVisible();
    }).toPass({ timeout: 60_000 });
    await page.getByRole("button", { name: "See what helps" }).click();
    await expect(page.getByRole("heading", { name: "Storage is running short." })).toBeVisible();
    await expect(page.getByText(soon).first()).toBeVisible();
    await expect(page.getByRole("button", { name: /^Eigen Office [\d.]+ GB/ })).toBeVisible();
    await expect(page.getByText(/^Frees \d+ MB: what paperless left\.$/)).toBeVisible();
  });
  await must("It offers the next machine, with its price.", async () => {
    await expect(page.getByText("€39.00 a month")).toBeVisible();
    await expect(page.getByRole("heading", { name: "I recommend another machine" }).or(page.getByText("I recommend another machine", { exact: true }))).toBeVisible();
    await expect(page.getByRole("link", { name: "Open your plan" })).toHaveAttribute("href", "https://plan.provider.example");
  });
  await must("Where what a removed app left is enough, it recommends that, and one press frees the room.", async () => {
    const disk = async () => (await ask<{ disk: { used: number; growth: number } }>(page, "GET", "/v0/capacity")).disk, used = async () => (await disk()).used;
    const was = await used();
    await fill("app-paperless", 90);
    await expect.poll(used, { timeout: 60_000 }).toBeGreaterThan(was + 4 * 2 ** 30);
    // Full within two weeks, and longer than that without what Paperless left.
    const now = await disk();
    await machine({ disk: now.used + 12 * now.growth });
    await expect(async () => {
      await page.goto("/");
      await expect(page.getByText(/^Paperless left [\d.]+ GB behind when removed\. Once you delete that, the room lasts about \d+ weeks\.$/)).toBeVisible();
    }).toPass({ timeout: 90_000 });
    await page.getByRole("button", { name: "Free the room" }).click();
    await page.getByRole("button", { name: /^Delete [\d.]+ GB$/ }).click();
    await expect(page.getByText(/^[\d.]+ GB are free again\. The backup of Paperless stays\.$/).first()).toBeVisible({ timeout: 120_000 });
    await expect(page.getByRole("heading", { name: /^The room lasts about \d+ weeks\.$/ })).toBeVisible();
  });
});

story("C5", async ({ must, as, undo }) => {
  const page = await as(anna), vault = "vaultwarden";
  const round = "your round through the cell", advice = "Let only people who are signed in to the cell open Vaultwarden", other = "Let me try out this week whether every app comes back from its backup";
  const letters = async (who = anna) => (await mailsTo(who)).filter((m) => /^(I looked after your IT|Ich habe nach deiner IT gesehen)/.test(m.subject));
  const reach = async () => (await ask<{ reach: string }>(page, "GET", `/v0/apps/${vault}`)).reach;
  const had = { anna: (await letters()).length, jonas: (await letters(jonas)).length };
  undo(async () => (await reach()) === "anyone" || through(page, await ask(page, "PUT", `/v0/apps/${vault}/reach`, { reach: "anyone" })));
  await modelSays(advice, { calls: [{ tool: "setReach", input: { name: vault, reach: "signedIn", askedFor: advice } }] }, { text: "Done: whoever is not signed in to the cell does not even see its sign-in page any more." });
  await modelSays(round, { calls: [{ tool: "listAllBackups", input: {} }] }, {
    calls: [{ tool: "answer", input: {
      summary: "Everything runs. There are two things I would change this week.",
      findings: [{ claim: "Every app was backed up last night.", status: "confirmed", steps: [2] }],
      options: [
        { title: advice, why: "Nobody from outside uses it, so nobody from outside has to find it. Without it, anyone can try passwords there.", recommended: true },
        { title: other, why: "A backup nobody has ever brought back is a hope." },
      ],
    } }],
  });
  await mondayMorning(page);
  await must("It says what was looked after, with at most a few recommendations, each with one button.", async () => {
    await expect.poll(async () => (await letters()).length, { timeout: 30_000 }).toBe(had.anna + 1);
    const letter = (await letters()).at(-1)!;
    expect(letter.subject).toBe("I looked after your IT and recommend 2 things");
    for (const says of ["Everything runs.", "Every app was backed up last night.", advice, other]) expect(letter.text).toContain(says);
    // It goes to those who run the cell, and to nobody else.
    expect([(await letters(jonas)).length, (await letters(lea)).length]).toEqual([had.jonas + 1, 0]);

    await page.goto(/https:\/\/console\.\S+\/agents\/\S+/.exec(letter.text)![0]);
    const main = page.locator("main"), what = (title: string) => main.locator(".tk-o", { hasText: title });
    await expect(main).toContainText("Every app was backed up last night.");
    for (const title of [advice, other]) await expect(what(title).getByRole("button")).toHaveCount(1);
    await what(advice).getByRole("button", { name: "Go with this" }).click();
    await expect.poll(reach, { timeout: 60_000 }).toBe("signedIn");
    await expect(main).toContainText("does not even see its sign-in page any more");
    // A yes to one does not turn down the other.
    await expect(what(other).getByRole("button", { name: "Go with this" })).toBeEnabled();
  });
  await must("When all is well, the letter is one sentence.", async () => {
    const well = "All is well: every app runs, and every one has a backup from last night.";
    await modelSays(round, { calls: [{ tool: "answer", input: { summary: well } }] });
    await mondayMorning(page);
    await expect.poll(async () => (await letters()).length, { timeout: 30_000 }).toBe(had.anna + 2);
    const letter = (await letters()).at(-1)!;
    expect(letter.subject).toBe("I looked after your IT: all is well");
    expect(letter.text).toContain(well);
    expect(letter.text).not.toMatch(/What I (found|recommend)/);
  });
});

story("C6", async ({ must, as, browser, undo, long }) => {
  long(); // Microsoft takes half a minute to know the cell, and everything comes over twice.
  const page = await as(anna), main = page.locator("main"), files = "nextcloud", domain = "nordlicht.example";
  const button = (name: string | RegExp) => main.getByRole("button", { name });
  // Ben works at Microsoft 365 until Anna switches, and knows nothing of it.
  const ben = { id: "ben.koch", name: "Ben Koch", mail: `ben.koch@${domain}`, home: start(""), language: "de-DE" };
  type Move = { stage: string; records: { type: string; name: string; value: string; when: string }[] };
  const move = async () => (await ask<{ move?: Move }>(page, "GET", "/v0/switchover")).move;
  const entersWhatCounts = async (when: "now" | "day") => {
    for (const e of (await move())!.records) if (e.when === when) await enters(e);
  };
  newcomer(ben);
  undo(() => removeApp(page, files));
  undo(asBefore);
  undo(async () => {
    const { ownServer } = await ask<{ ownServer: { cellDomain: string } }>(page, "GET", "/v0/mail");
    await ask(page, "PUT", "/v0/mail/domain", { domain: ownServer.cellDomain });
    const { shared } = await ask<{ shared: { name: string; address: string }[] }>(page, "GET", "/v0/mailboxes");
    for (const { name, address } of shared) if (address.endsWith(`@${domain}`)) await api(page, "DELETE", `/v0/shared-mailboxes/${name}`);
    const people = await ask<{ username: string; email?: string }[]>(page, "GET", "/v0/users");
    for (const { username, email } of people) if (email?.endsWith(`@${domain}`)) await api(page, "DELETE", `/v0/users/${username}?now=true&mailbox=true`);
  });
  undo(async () => {
    const at = (await move())?.stage;
    if (at === "trail") await ask(page, "POST", "/v0/switchover/finish");
    else if (at && at !== "done") await ask(page, "DELETE", "/v0/switchover");
    // One that is over stays on its page until somebody puts it away.
    await ask(page, "DELETE", "/v0/switchover");
  });

  await page.goto("/move");
  await main.locator("button", { hasText: "Microsoft 365" }).click();
  await expect(main).toContainText("Enter this code at Microsoft");
  await letIn();
  await button("Set up Nextcloud").click({ timeout: 60_000 });
  await button("Start copying").click();
  // The one entry it needs before the switch says that the domain is theirs.
  await button("Get it ready now").click({ timeout: 60_000 });
  await entersWhatCounts("now");

  await must("The switch is one press, and it can wait.", async () => {
    await expect(button("Switch now")).toBeVisible({ timeout: 120_000 });
    await expect(main).toContainText("You can also wait: everything stays up to date.");
    await expect(main).not.toContainText("Nextcloud is on its way");
    expect((await mailsTo(ben)).length).toBe(0);
    await button("Switch now").click();
    await button("Yes, switch now").click();
    await expect(main).toContainText("Now send your mail here", { timeout: 90_000 });
  });
  await must("Mail, calendars, contacts and files come over, and the old side is only read.", async () => {
    const his = await fresh(browser, ben);
    await comeIn(his, ben);
    await his.goto(app("cloud"));
    await expect(his.getByText(`Signed in as ${ben.name}`)).toContainText(
      "Files: /Vertrieb/Preise/Preisliste.txt, /Vertrieb/Vorlage.txt, /ben.koch/OneDrive/Liste.csv. Appointments: Termin mit Müller & Söhne. Contacts: Eva Lund, Jürgen Müller",
    );
    await expect(main).toContainText(/Ben Koch.{0,60}12 mails, 1 file/);
    const { mailboxes } = await ask<{ mailboxes: { address: string; used: number }[] }>(page, "GET", "/v0/mailboxes");
    expect(mailboxes.find((m) => m.address === ben.mail)?.used).toBeGreaterThan(1000);

    // From now on new mail comes here, and the move is over: nothing of it stays at the old place.
    await entersWhatCounts("day");
    await button("Finish the move").click({ timeout: 90_000 });
    await button("Yes, finish it").click();
    await expect(main).toContainText("You can end the contract with Microsoft 365");
    const { writes, apps } = await oldSide();
    expect(writes.filter((w) => !/ graph\.microsoft\.com\/v1\.0\/(applications|servicePrincipals)\b/.test(w))).toEqual([]);
    expect(apps ?? []).toEqual([]);
  });
});

story("C7", async ({ must, as, undo }) => {
  const page = await as(anna), name = "umami", vault = "vaultwarden";
  // While nobody can open the passwords, another app comes in the version before and gets the newest one, as in the night.
  const outages = async () => {
    const { actions } = await ask<{ actions: { action: string; targets: string[]; endedAt?: string }[] }>(page, "GET", "/v0/actions?broke=true&limit=50");
    return actions.filter((a) => a.action === "noticeOutage" && a.targets.includes(`app/${vault}`));
  };
  const had = (await outages()).length;
  const back = () => lever("heal", `app-${vault}`, vault);
  undo(back);
  await fallsOver(page, vault);

  const before = "3.5.0", now = entry(name).spec.version;
  undo(() => removeApp(page, name));
  kubectl(["create", "-f", "-"], JSON.stringify(entry(name, before)));
  const runs = (version: string) =>
    expect.poll(async () => Object.values(await ask<{ version: string; phase: string }>(page, "GET", `/v0/apps/${name}`).then((a) => [a.version, a.phase])).join(" "), { timeout: 60_000 }).toBe(`${version} Ready`);
  await runs(before);
  await tonightsUpdates();
  await runs(now);

  await expect.poll(async () => (await outages()).length, { timeout: 90_000 }).toBe(had + 1);
  await back();
  await expect.poll(async () => (await outages())[0]!.endedAt, { timeout: 60_000 }).toBeTruthy();

  await must("One download holds who may do what, the backups, the updates and the incidents.", async () => {
    await page.goto("/evidence");
    const saved = page.waitForEvent("download");
    await page.getByRole("button", { name: "Download the proof" }).click();
    const zip = await (await saved).path();
    const file = (name: string) => execFileSync("unzip", ["-p", zip, `*/${name}`], { encoding: "utf8" });
    // Each line of a table by the names of its columns.
    const table = (name: string) => {
      const [head, ...rows] = file(`${name}.csv`).trim().split("\n").map((line) => [...line.matchAll(/(?:^|,)(?:"((?:[^"]|"")*)"|([^,]*))/g)].map((m) => m[1] ?? m[2]!));
      return rows.map((row) => Object.fromEntries(row.map((value, i) => [head![i]!, value])));
    };
    const holds = (name: string, ...lines: Record<string, unknown>[]) => expect(table(name), name).toEqual(expect.arrayContaining(lines.map((line) => expect.objectContaining(line))));
    const time = expect.stringMatching(/^2\d{3}-/);
    holds("people", { username: anna.id, admin: "yes", "second factor": "yes", "last sign-in": time }, { username: lea.id, admin: "no" });
    holds("app-access", { app: name, "opens for": "cell-admins" }, { app: vault, "opens for": "everyone who works here" });
    holds("backups", { app: name, outcome: "succeeded", ended: time });
    holds("backup-state", { app: name, "state now": "ok", "last copy": time });
    holds("updates-applied", { app: name, "from version": before, "to version": now, "decided by": "policy:updates", outcome: "Succeeded" });
    const down = table("incidents").filter((i) => i.where === `app/${vault}` && i.kind === "outage");
    expect(down).toEqual(Array(had + 1).fill(expect.objectContaining({ began: time, over: time })));
    // The same to read and to print, in the language of the company.
    const paper = await page.context().newPage();
    await paper.setContent(file("summary.html"));
    for (const part of ["Zugriffe und Rechte", "Backups und Wiederherstellungstests", "Updates", "Vorfälle"]) await expect(paper.getByRole("heading", { name: part, exact: true }).first()).toBeVisible();
  });
});

story("C9", async ({ must, as, undo }) => {
  const page = await as(anna), hers = await as(lea);
  type Budget = { monthly: number; spent: { all: number } };
  const budget = () => ask<Budget>(page, "GET", "/v0/models/budget");
  const told = async () => (await mailsTo(anna)).filter((m) => m.subject === "An AI budget is used up").length;
  const { monthly, spent } = await budget();
  undo(() => ask(page, "PUT", "/v0/models/budget", { monthly }));
  // Anna's last question of the month costs more than what is left.
  await ask(page, "PUT", "/v0/models/budget", { monthly: Math.floor(spent.all) + 1 });
  const [dear, later] = ["Compare all the offers for scaffolding we ever got", "Wie viele Urlaubstage darf ich ins nächste Jahr mitnehmen?"];
  await modelSays(dear, { text: "The one from March was the best.", tokens: 100_000 });
  await modelSays(later, { text: "Fünf Tage, und nur bis Ende März." });
  const before = await told();
  await page.goto("/team");
  await page.getByRole("textbox", { name: "Message to the agent" }).fill(dear);
  await page.getByRole("button", { name: "Send", exact: true }).click();
  await expect(page.getByText("The one from March was the best.").first()).toBeVisible({ timeout: 30_000 });

  await hers.goto(start("/"));
  await hers.getByRole("combobox").pressSequentially(later);
  await hers.getByRole("option", { name: /Fragen$/ }).click();
  const main = page.locator("main"), task = () => ask<{ name: string; input: string; phase: string; waits?: { reason: string } }[]>(page, "GET", "/v0/tasks").then((all) => all.find((t) => t.input === later));
  await must("The agents pause and say so, and everything else goes on.", async () => {
    await expect.poll(async () => (await task())?.waits?.reason, { timeout: 60_000 }).toBe("budget");
    await expect(hers.locator("main").getByText(/^Das KI-Budget für diesen Monat ist aufgebraucht\..* Wird es erhöht, antworte ich dir sofort, sonst am 1\. \S+\.$/)).toBeVisible();
    await page.goto("/ai");
    await expect(main).toContainText("The AI budget is used up.");
    await expect(main).toContainText("Your apps keep running.");
    await hers.goto(app("passwords"));
    await expect(hers.getByText(`Signed in as ${lea.name}`)).toBeVisible();
  });
  await must("Anna hears of it once, with the budget that would last, and one press raises it.", async () => {
    await expect.poll(told).toBe(before + 1);
    await page.goto("/");
    const card = page.getByRole("group", { name: "The AI budget for this month is used up" });
    await expect(card).toContainText(`${lea.name} waits for an answer`);
    await card.getByRole("button", { name: /^Raise it to \d+ USD a month$/ }).click();
    await expect(main).toContainText("Done. The agents go on where they were.");
    expect((await budget()).monthly).toBeGreaterThan(spent.all + 2);
  });
  await must("Lea's question was not lost: she gets her answer without asking again.", async () => {
    // Her answer is there before she looks: one that came in between "is it hers" and the press below was put away with it.
    await expect.poll(async () => (await task())?.phase, { timeout: 60_000 }).toBe("Succeeded");
    await hers.goto(start("/"));
    // The page tells one thing at a time: what else is new, such as an app, stands before it until she puts it away.
    const done = hers.getByRole("button", { name: `Fertig: ${later}` }), away = hers.getByRole("button", { name: "Ausblenden" });
    await expect(async () => {
      // Each has the same button to put it away, her answer too: only what stands there and is not her answer goes.
      await expect(away).toBeVisible({ timeout: 1000 });
      if (await done.isHidden()) await away.click({ timeout: 1000 });
      await expect(done).toBeVisible({ timeout: 1000 });
    }).toPass({ timeout: 60_000 });
    await done.click();
    await expect(hers.locator("main").getByText("Fünf Tage, und nur bis Ende März.")).toBeVisible();
  });
});

story("C10", async ({ must, as, browser, undo }) => {
  const hers = await as(anna);
  undo(async () => {
    const { devices } = await ask<{ devices: { id: string }[] }>(hers, "GET", "/v0/devices");
    for (const { id } of devices) {
      await api(hers, "DELETE", `/v0/devices/${id}/lost`);
      await ask(hers, "DELETE", `/v0/devices/${id}`);
    }
    await ask(hers, "PUT", "/v0/devices/switch", { enabled: false });
  });
  await ask(hers, "PUT", "/v0/devices/switch", { enabled: true });
  // Lea's laptop belongs to the cell. It says how it is every now and then, and does what it hears.
  const laptop = await as(lea);
  const { command } = await ask<{ command: string }>(laptop, "POST", "/v0/me/devices/codes");
  const { key } = await ask<{ key: string }>(laptop, "POST", "/v0/devices/join", { code: /CELL_DEVICE_CODE=(\S+)/.exec(command)![1], host: "leas-laptop" });
  const online = async (locked = false) => {
    const answer = await laptop.request.post(consoleURL + "/v0/devices/report", {
      headers: { "Device-Key": key, "Device-System": "linux-amd64" },
      data: { name: "Leas ThinkPad", os: "Ubuntu", version: "26.04", encrypted: true, restart: false, updated: new Date(), size: 1000, free: 500, done: { locked } },
    });
    return ((await answer.json()) as { lock?: string }).lock;
  };
  expect(await online()).toBeFalsy();
  await laptop.goto(app("passwords"));
  await expect(laptop.getByText(`Signed in as ${lea.name}`)).toBeVisible();

  const phone = await fresh(browser, lea, "phone");
  await must("She locks it from there, and the apps are closed to it at once.", async () => {
    await phone.goto(start("/computer"));
    // She slides the lock to its other end.
    const lock = phone.getByRole("button", { name: "Leas ThinkPad sperren" });
    await forget(lea); // it signs her out everywhere
    await slide(lock);
    await expect(phone.getByRole("heading", { name: "Dein Computer ist zu." })).toBeVisible();
    await laptop.goto(app("passwords"));
    await expect(laptop.locator("#username")).toBeVisible();
  });
  await must("The lock reaches the laptop when it is online.", async () => {
    expect(await online()).toBeTruthy();
    await online(true);
    await phone.getByRole("button", { name: "Neu anmelden" }).click();
    await signIn(phone, lea);
    await phone.getByRole("button", { name: /^Leas ThinkPad.*Gesperrt/ }).click();
    await remember(phone, lea);
    await expect(phone.getByText("Er hat es gehört und ist zu.")).toBeVisible();
  });
});

story("C12", async ({ must, as, undo }) => {
  const page = await as(anna), sheet = page.getByRole("dialog");
  undo(() => api(page, "DELETE", "/v0/groups/night-shift"));
  await page.goto("/access");
  await page.getByRole("group", { name: "Who can use which app" }).getByRole("button", { name: "New group" }).click();
  await sheet.getByRole("textbox", { name: "Name" }).fill("Night shift");
  const form = () => kubectl(["-n", "cell-system", "get", "configmap", "cell-format", "-o", "jsonpath={.data.format}"]), today = form();
  // Somebody asks for each of them ten times a second until the release is in.
  let done = false;
  const missed: string[] = [];
  const release = newRelease().finally(() => (done = true));
  const asked = Promise.all([`${consoleURL}/`, `${consoleURL}/v0/login`, `${startURL}/`].map(async (url) => {
    for (; !done; await wait(100)) {
      const at = new Date().toISOString(), got = await page.request.get(url, { timeout: 5000 }).then((a) => a.status(), (e: Error) => e.message.split("\n")[0]);
      if (got !== 200) missed.push(`${at} ${url}: ${got}`);
    }
  }));
  await must("What she changes just then goes through by itself, and a line says why it takes a moment.", async () => {
    await expect.poll(form).not.toBe(today);
    await sheet.getByRole("button", { name: "Create the group" }).click();
    await expect(page.getByRole("status").filter({ hasText: "The platform updates itself right now." })).toBeVisible();
    await expect(sheet.getByRole("button", { name: `Let ${lea.name} in` })).toBeVisible({ timeout: 60_000 });
  });
  await must("The console and everyone's start page answer the whole time.", async () => {
    await Promise.all([release, asked]);
    expect(missed).toEqual([]);
  });
});
